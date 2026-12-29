package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/herlanai/omnigo/internal/scaffold"
)

func TestGenerateCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "services.ts")
	calls := 0
	run := func(pkg, out string) error {
		calls++
		if pkg != "./cmd/app" || filepath.Dir(filepath.Dir(out)) != filepath.Dir(path) {
			t.Errorf("%s %s", pkg, out)
		}
		return os.WriteFile(out, []byte("export type Services = {};"), 0600)
	}
	if err := generateWith([]string{"-package", "./cmd/app", "-out", path}, io.Discard, run); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"-out", path, "extra"}, {"-package", "-bad", "-out", path}} {
		if err := generateWith(args, io.Discard, run); err == nil {
			t.Fatal("invalid args accepted", args)
		}
	}
	if calls != 1 {
		t.Fatal("invalid args executed application")
	}
}

func TestGenerateDoesNotAcceptStaleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "services.ts")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	err := generateWith([]string{"-out", path}, io.Discard, func(string, string) error { return nil })
	if err == nil {
		t.Fatal("stale output accepted")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "old" {
		t.Fatal("old file changed")
	}
}

func TestGenerateBrowserProject(t *testing.T) {
	framework, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(t.TempDir(), "browser")
	if err := scaffold.Create(project, "example.com/browser", framework); err != nil {
		t.Fatal(err)
	}
	// Run the real host in its own module with only Go on PATH and no built SPA.
	t.Chdir(project)
	t.Setenv("GOWORK", "off")
	t.Setenv("CGO_ENABLED", "0")
	t.Setenv("GOPROXY", "off")
	t.Setenv("PATH", filepath.Join(runtime.GOROOT(), "bin"))
	const out = "ui/src/lib/generated.ts"
	seed, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	run := func() {
		t.Helper()
		var output bytes.Buffer
		if err := generate([]string{"-package", "./app", "-out", out}, &output); err != nil {
			t.Fatalf("generate: %v\n%s", err, output.String())
		}
	}
	run()
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(seed, got) || !bytes.Contains(got, []byte(`"app.greet"`)) {
		t.Fatalf("browser contract out of sync\nseed:\n%s\ngenerated:\n%s", seed, got)
	}
	stamp := time.Unix(1_000_000_000, 0)
	if err := os.Chtimes(out, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	run()
	if info, err := os.Stat(out); err != nil || !info.ModTime().Equal(stamp) {
		t.Fatalf("identical contract rewritten or missing: %v", err)
	}
}
