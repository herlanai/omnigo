package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/herlanai/omnigo/omniui/plugins/updater"
)

func TestDeltaCLI(t *testing.T) {
	root := t.TempDir()
	base, next, patch := filepath.Join(root, "old"), filepath.Join(root, "new"), filepath.Join(root, "patch")
	for _, p := range []string{base, next} {
		if err := os.WriteFile(p, []byte(p), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := runTo([]string{"delta", "--base", base, "--next", next, "--out", patch, "--version", "2.0", "--url", "https://example.com/download"}, &out); err != nil {
		t.Fatal(err)
	}
	var m updater.DeltaRelease
	if err := json.Unmarshal(out.Bytes(), &m); err != nil || m.Version != "2.0" || m.Delta.Size == 0 || m.Size != int64(len(next)) {
		t.Fatal(out.String(), err)
	}
}
