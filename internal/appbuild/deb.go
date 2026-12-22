package appbuild

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"debug/elf"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// debMember streams a member directly into the ar file and backfills its
// length. Peak memory stays independent of executable size.
func debMember(out *os.File, name string, write func(io.Writer) error) error {
	start, err := out.Seek(60, io.SeekCurrent)
	if err != nil {
		return err
	}
	if err = write(out); err != nil {
		return err
	}
	end, err := out.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	size := end - start
	if size < 0 || size > 9999999999 || len(name) > 16 {
		return errors.New("invalid Debian archive member")
	}
	header := fmt.Sprintf("%-16s%-12d%-6d%-6d%-8s%-10d\x60\n", name, 0, 0, 0, "100644", size)
	if _, err = out.WriteAt([]byte(header), start-60); err != nil {
		return err
	}
	if size%2 != 0 {
		_, err = out.WriteString("\n")
	}
	return err
}

type debEntry struct {
	name   string
	source string
	text   string
	mode   int64
}

func (e debEntry) add(ctx context.Context, w *tar.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var reader io.Reader = strings.NewReader(e.text)
	n := int64(len(e.text))
	if e.source != "" {
		info, err := os.Lstat(e.source)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular file: %s", e.source)
		}
		file, err := os.Open(e.source)
		if err != nil {
			return err
		}
		defer file.Close()
		reader = file
		n = info.Size()
	}
	if err := w.WriteHeader(&tar.Header{Name: "./" + e.name, Mode: e.mode, Size: n, Format: tar.FormatGNU}); err != nil {
		return err
	}
	for n > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		size := min(n, 1<<20)
		if _, err := io.CopyN(w, reader, size); err != nil {
			return err
		}
		n -= size
	}
	return nil
}

func writeDeb(ctx context.Context, path, control string, files []debEntry) (result error) {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, out.Close()) }()
	if _, err = out.WriteString("!<arch>\n"); err != nil {
		return err
	}
	if err = debMember(out, "debian-binary", func(w io.Writer) error { _, e := io.WriteString(w, "2.0\n"); return e }); err != nil {
		return err
	}
	member := func(name string, entries []debEntry) error {
		return debMember(out, name, func(w io.Writer) error {
			gz := gzip.NewWriter(w)
			tarball := tar.NewWriter(gz)
			seen := map[string]bool{}
			for _, e := range entries {
				if !fs.ValidPath(e.name) || seen[e.name] {
					return fmt.Errorf("invalid or duplicate package path %q", e.name)
				}
				seen[e.name] = true
				if err := e.add(ctx, tarball); err != nil {
					return err
				}
			}
			return errors.Join(tarball.Close(), gz.Close())
		})
	}
	if err = member("control.tar.gz", []debEntry{{name: "control", text: control, mode: 0644}}); err != nil {
		return err
	}
	return member("data.tar.gz", files)
}

func packageDeb(ctx context.Context, dir, release, binary string, c Config) error {
	exe, err := elf.Open(binary)
	if err != nil {
		return err
	}
	exe.Close()
	machine := map[string]elf.Machine{"arm64": elf.EM_AARCH64, "amd64": elf.EM_X86_64}[c.GOARCH]
	if exe.Class != elf.ELFCLASS64 || exe.Machine != machine || (exe.Type != elf.ET_EXEC && exe.Type != elf.ET_DYN) {
		return errors.New("ELF executable architecture mismatch")
	}
	b := c.Bundle
	id := strings.ToLower(b.ID)
	deps := "libx11-6"
	if c.WebView {
		deps = "libgtk-4-1, libwebkitgtk-6.0-4"
	}
	control := fmt.Sprintf("Package: %s\nVersion: %s\nArchitecture: %s\nMaintainer: %s\nDepends: %s\nDescription: %s\n", id, b.Version, c.GOARCH, id, deps, b.Name)
	desktop := "[Desktop Entry]\nType=Application\nName=" + b.Name + "\nExec=/usr/bin/" + id + "\nTerminal=false\n"
	files := []debEntry{{name: "usr/bin/" + id, source: binary, mode: 0755}}
	if b.LinuxIcon != "" {
		path := resolve(dir, b.LinuxIcon)
		icon, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = png.DecodeConfig(icon)
		icon.Close()
		if err != nil {
			return fmt.Errorf("bundle.linuxIcon must be PNG: %w", err)
		}
		desktop += "Icon=" + id + "\n"
		files = append(files, debEntry{name: "usr/share/pixmaps/" + id + ".png", source: path, mode: 0644})
	}
	files = append(files, debEntry{name: "usr/share/applications/" + id + ".desktop", text: desktop, mode: 0644})
	for _, name := range b.Licenses {
		files = append(files, debEntry{name: "usr/share/doc/" + id + "/licenses/" + filepath.Base(name), source: resolve(dir, name), mode: 0644})
	}
	return writeDeb(ctx, filepath.Join(release, id+"_"+b.Version+"_"+c.GOARCH+".deb"), control, files)
}
