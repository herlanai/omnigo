package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/automation"
)

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "ui.sock")
	s, err := ui.NewSurface(200, 140, ui.NewTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	count := 0
	if err := s.Mount(ui.Column("root", ui.Button("ok", "OK", func() { count++ }))); err != nil {
		t.Fatal(err)
	}
	var inspector automation.Inspector
	detach, err := inspector.Attach("demo", s, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer detach()
	q := automation.NewDispatchQueue(1)
	defer q.Close()
	server, err := automation.ListenWithDispatch(t.Context(), sock, q.Submit, inspector.Handle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { server.Close(); server.Wait() }()
	request := func(wantErr bool, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		var output bytes.Buffer
		done := make(chan error, 1)
		go func() {
			done <- run(ctx, append([]string{"-socket", sock}, args...), &output, io.Discard)
		}()
		for {
			select {
			case <-q.Wake():
				q.Drain(1)
			case err := <-done:
				if (err != nil) != wantErr {
					t.Fatalf("%v: %v", args, err)
				}
				return output.Bytes()
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	if !bytes.Contains(request(false, "windows"), []byte("demo")) {
		t.Fatal("missing window")
	}
	request(false, "-window", "demo", "press", "ok")
	if count != 1 {
		t.Fatal(count)
	}
	var item ui.Accessibility
	if err := json.Unmarshal(request(false, "inspect", "ok"), &item); err != nil || item.Label != "OK" {
		t.Fatal(err, item)
	}
	request(true, "-window", "gone", "press", "ok")
	request(true, "press", "missing")
	request(true, "value", "missing")
	request(true, "pointer", "null")
	request(false, "key", `{"Key":"Tab"}`)
	file := filepath.Join(dir, "new.png")
	request(false, "-out", file, "capture")
	request(true, "-out", file, "capture")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 200 || config.Height != 140 {
		t.Fatal(config, err)
	}
}
