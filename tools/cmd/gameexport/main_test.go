package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRejectBrokenExport(t *testing.T) {
	d := t.TempDir()
	out := filepath.Join(d, "out")
	cfg := filepath.Join(d, "export.json")
	if err := os.WriteFile(cfg, []byte(`{"Name":"Game","Game":"example.com/app","Width":700,"Height":480,"Scene":"bad.json"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "bad.json"), []byte(`{"Version":1,"Nodes":[{"ID":"hero","Resource":"missing"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := export(t.Context(), cfg, "", out, false); err == nil {
		t.Fatal("accepted missing scene resource")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("published invalid game")
	}
}
