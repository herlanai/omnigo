// This file is also compiled into the development launcher. Keep all file
// access off the UI thread and transfer one complete snapshot at a time.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"time"

	"github.com/herlanai/omnigo/omniui/plugins/game"
)

type sceneWatch struct {
	path      string
	last      [32]byte
	info      os.FileInfo
	lastError string
}

func (w *sceneWatch) read() ([]byte, error) {
	info, err := os.Stat(w.path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 8<<20 {
		return nil, errors.New("expected a regular scene file up to 8 MiB")
	}
	if w.info != nil && os.SameFile(w.info, info) && w.info.ModTime() == info.ModTime() && w.info.Size() == info.Size() {
		return nil, nil
	}
	f, err := os.Open(w.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 8<<20+1))
	if err != nil {
		return nil, err
	}
	w.info = info
	key := sha256.Sum256(data)
	if w.last == key {
		return nil, nil
	}
	w.last = key
	if _, err := game.DecodeScene[json.RawMessage](data); err != nil {
		return nil, err
	}
	return data, nil
}

func (w *sceneWatch) next(ctx context.Context, ticks <-chan time.Time) ([]byte, error) {
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case _, ok := <-ticks:
			if !ok {
				return nil, io.EOF
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		data, err := w.read()
		if err != nil {
			if w.lastError == err.Error() {
				continue
			}
			w.lastError = err.Error()
			return nil, err
		}
		w.lastError = ""
		if data != nil {
			return data, nil
		}
	}
}

func watchScene(ctx context.Context, path string, initial []byte, runTask func(func() func()), replace func([]byte) error) {
	w := &sceneWatch{path: path, last: sha256.Sum256(initial)}
	log.Println("Watching scene", path)
	var schedule func()
	schedule = func() {
		runTask(func() func() {
			ticker := time.NewTicker(300 * time.Millisecond)
			defer ticker.Stop()
			data, err := w.next(ctx, ticker.C)
			if ctx.Err() != nil {
				return nil
			}
			return func() {
				if ctx.Err() != nil {
					return
				}
				if err == nil {
					err = replace(data)
				}
				if err != nil {
					log.Printf("Scene unchanged: %v", err)
				} else {
					log.Println("Reloaded scene", path)
				}
				schedule()
			}
		})
	}
	schedule()
}
