package appbuild

import (
	"context"
	"crypto/sha256"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type devFile struct {
	info fs.FileInfo
	sum  [sha256.Size]byte
}

type devWatch struct {
	files     map[string]devFile
	scratch   map[string]devFile
	bytesRead int64
}

// scan publishes a new map only after a complete scan. Alternate between
// two maps to avoid reallocating their storage during idle polling.
func (w *devWatch) scan(ctx context.Context, roots []string) (bool, error) {
	next := w.scratch
	if next == nil {
		next = make(map[string]devFile, len(w.files))
	} else {
		clear(next)
	}
	var buf []byte
	changed := false
	w.bytesRead = 0
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if e := ctx.Err(); e != nil {
				return e
			}
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
					return filepath.SkipDir
				}
				return nil
			}
			if _, ok := next[path]; ok || !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			old, found := w.files[path]
			if found && old.info.Size() == info.Size() && old.info.ModTime().Equal(info.ModTime()) &&
				os.SameFile(old.info, info) && sameChangeTime(old.info, info) {
				next[path] = old
				return nil
			}
			if buf == nil {
				buf = make([]byte, 32<<10)
			}
			file, n, err := hashDevFile(ctx, path, buf)
			w.bytesRead += n
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			next[path] = file
			changed = changed || !found || old.sum != file.sum
			return nil
		})
		if err != nil {
			return false, err
		}
	}
	changed = changed || len(next) != len(w.files)
	w.files, w.scratch = next, w.files
	return changed, nil
}

func hashDevFile(ctx context.Context, path string, buf []byte) (devFile, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return devFile{}, 0, err
	}
	defer f.Close()
	// Capture the opened file's identity before reading. On Windows an
	// unopened path's FileInfo can defer its file ID lookup until SameFile.
	info, err := f.Stat()
	if err != nil {
		return devFile{}, 0, err
	}
	h := sha256.New()
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return devFile{}, total, err
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		total += int64(n)
		if err == io.EOF {
			break
		}
		if err != nil {
			return devFile{}, total, err
		}
	}
	file := devFile{info: info}
	h.Sum(file.sum[:0])
	return file, total, nil
}
