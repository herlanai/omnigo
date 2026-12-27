package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWatchEdits(t *testing.T) {
	const initial = `{"Version":1,"Nodes":[{"ID":"a","Resource":"item"}],"Resources":{"item":1}}`
	w := &sceneWatch{path: filepath.Join(t.TempDir(), "scene.json"), last: sha256.Sum256([]byte(initial))}
	replace := func(scene string) {
		t.Helper()
		if err := os.WriteFile(w.path+".new", []byte(scene), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(w.path+".new", w.path); err != nil {
			t.Fatal(err)
		}
	}
	tick := func() ([]byte, error) {
		t.Helper()
		events := make(chan time.Time, 1)
		events <- time.Unix(0, 0)
		close(events)
		return w.next(t.Context(), events)
	}
	quiet := func() {
		t.Helper()
		if data, err := tick(); !errors.Is(err, io.EOF) || data != nil {
			t.Fatal(string(data), err)
		}
	}
	if _, err := tick(); !os.IsNotExist(err) {
		t.Fatal("expected missing file", err)
	}
	quiet()
	replace(initial)
	quiet()
	replace("{")
	if data, err := tick(); err == nil || errors.Is(err, io.EOF) || data != nil {
		t.Fatalf("partial write %q: %v", data, err)
	}
	quiet()
	edited := strings.Replace(initial, `"a"`, `"b"`, 1)
	replace(edited)
	if data, err := tick(); err != nil || string(data) != edited {
		t.Fatal(string(data), err)
	}
	replace(edited)
	quiet()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := w.next(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
