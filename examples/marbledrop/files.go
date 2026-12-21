package marbledrop

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/herlanai/omnigo/omniwindow"
	"github.com/herlanai/omnigo/omniwindow/host"
)

func (b *Board) replace(data []byte) error {
	next, err := New(data, true)
	if err != nil {
		return err
	}
	*b = *next
	b.editor.Draw, b.editor.Hit = b.draw, b.hit
	return nil
}

// Only commit complete documents. A rejected import leaves the editor and
// undo history intact, and a failed save preserves the previous file.
func (b *Board) read(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if err != nil {
		return err
	}
	return b.replace(raw)
}
func (b *Board) write(path string) error {
	data, err := b.level.Encode()
	if err != nil {
		return err
	}
	if err = Validate(data); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".marble-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (b *Board) dialog(save bool) {
	opts := omniwindow.FileDialogOptions{Title: "打开关卡", Filters: []omniwindow.FileFilter{{Name: "场景", Extensions: []string{"json"}}}}
	dialog, action := host.OpenDialogModal, b.read
	if save {
		opts.Title = "保存关卡"
		opts.CreateDirectories = true
		dialog, action = host.SaveDialogModal, b.write
	}
	result, err := dialog(opts)
	if err == nil {
		if result.Canceled || len(result.Paths) == 0 {
			return
		}
		err = action(result.Paths[0])
	}
	if err != nil {
		b.message = err.Error()
		return
	}
	b.message = result.Paths[0]
}
