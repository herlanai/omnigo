package document

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func absolute(path string) (string, error) {
	if path == "" {
		return "", ErrPathRequired
	}
	return filepath.Abs(path)
}

func readFile(path string) (string, fs.FileInfo, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	if !before.Mode().IsRegular() {
		return "", nil, ErrNotRegular
	}
	f, err := os.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", nil, err
	}
	if !os.SameFile(before, info) {
		return "", nil, ErrConflict
	}
	var data strings.Builder
	data.Grow(int(min(info.Size(), 64<<20)))
	if _, err = io.Copy(&data, f); err != nil {
		return "", nil, err
	}
	// An atomic rename can leave the open descriptor pointing to the
	// previous file. Recheck the name before accepting the contents.
	after, err := os.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	if !os.SameFile(after, info) || after.Size() != int64(data.Len()) || info.Size() != after.Size() || !after.ModTime().Equal(info.ModTime()) {
		return "", nil, ErrConflict
	}
	return data.String(), after, nil
}

// Publish the fully written sibling file with one filesystem operation.
// A nil check result means the destination must still be absent. Hard
// linking prevents a competing creator from being silently overwritten.
func publish(path, text string, check func() (fs.FileInfo, error), private bool) (fs.FileInfo, error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".omnigo-document-*")
	if err != nil {
		return nil, err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	defer f.Close()
	if _, err = f.WriteString(text); err != nil {
		return nil, err
	}
	if err = f.Sync(); err != nil {
		return nil, err
	}
	before, err := check()
	if err != nil {
		return nil, err
	}
	if before != nil && !private {
		if before.Mode().Perm()&0222 == 0 {
			return nil, fs.ErrPermission
		}
		if err = f.Chmod(before.Mode().Perm()); err != nil {
			return nil, err
		}
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	if before == nil {
		err = os.Link(tmp, path)
	} else {
		err = os.Rename(tmp, path)
	}
	return info, err
}
