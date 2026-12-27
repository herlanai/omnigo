package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestExportModes(t *testing.T) {
	for _, o := range []options{
		{config: "p", check: true}, {config: "p", play: true, scene: "s"},
		{config: "p", play: true, watch: true},
		{config: "p", review: "r", out: "dir"}, {config: "p", out: "dir"},
	} {
		if !o.valid() {
			t.Errorf("rejected %+v", o)
		}
	}
	for _, o := range []options{
		{check: true}, {config: "p"}, {config: "p", review: "r"},
		{config: "p", watch: true, out: "dir"}, {config: "p", check: true, watch: true},
		{config: "p", check: true, play: true}, {config: "p", check: true, out: "dir"},
		{config: "p", play: true, review: "r"}, {config: "p", play: true, out: "dir"},
	} {
		if o.valid() {
			t.Errorf("accepted %+v", o)
		}
	}
}

func TestPlayerSource(t *testing.T) {
	p := project{Game: "example.com/game", Name: "雨 \"100%\"\n", Width: 731, Height: 517}
	for _, release := range []bool{true, false} {
		src := string(p.source(release))
		tree, err := parser.ParseFile(token.NewFileSet(), "main.go", src, 0)
		if err != nil || tree.Name.Name != "main" || tree.Scope.Lookup("main") == nil {
			t.Fatalf("invalid generated main: %v\n%s", err, src)
		}
		for _, required := range []string{strconv.Quote(p.Name), strconv.Quote(p.Game), "731", "517", "app.Validate", "app.NewPlayer", "omnigo.Run"} {
			if !strings.Contains(src, required) {
				t.Errorf("release=%t missing %q", release, required)
			}
		}
		for _, v := range []string{"//go:embed scene.json", "//go:embed icon.png", "--validate"} {
			if strings.Contains(src, v) != release {
				t.Errorf("release=%t unexpected inclusion/exclusion of %q", release, v)
			}
		}
		for _, v := range []string{"gamereview.Run", "os.ReadFile", "review.json", "watchScene"} {
			if strings.Contains(src, v) == release {
				t.Errorf("release=%t unexpected inclusion/exclusion of %q", release, v)
			}
		}
	}
}

func TestPublishReview(t *testing.T) {
	for _, mode := range []string{"ok", "error", "cancel", "conflict"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "review")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			fail := errors.New("playback failed")
			err := publishReview(ctx, out, func(tmp string) error {
				if _, err := os.Stat(out); !os.IsNotExist(err) {
					t.Fatalf("destination visible before completion: %v", err)
				}
				if err := os.WriteFile(filepath.Join(tmp, "review.json"), []byte("done"), 0600); err != nil {
					t.Fatal(err)
				}
				switch mode {
				case "error":
					return fail
				case "cancel":
					cancel()
				case "conflict":
					return os.WriteFile(out, []byte("reserved"), 0600)
				}
				return nil
			})
			switch mode {
			case "ok":
				got, e := os.ReadFile(filepath.Join(out, "review.json"))
				if err != nil || e != nil || string(got) != "done" {
					t.Fatal(err, e, string(got))
				}
			case "conflict":
				got, e := os.ReadFile(out)
				if err == nil || e != nil || string(got) != "reserved" {
					t.Fatal("replaced competing destination", err, e)
				}
			default:
				entries, e := os.ReadDir(dir)
				want := map[string]error{"error": fail, "cancel": context.Canceled}[mode]
				if !errors.Is(err, want) || e != nil || len(entries) != 0 {
					t.Fatal(err, e, entries)
				}
			}
		})
	}
}

func TestBuildReport(t *testing.T) {
	dir := t.TempDir()
	r := buildReport{Name: "My Game", Target: "darwin/arm64", Nodes: 3, SceneSHA256: digest([]byte("scene"))}
	want := r
	for _, path := range []string{"My Game.app/Contents/MacOS/app", "My Game-darwin-arm64.dmg"} {
		if err := r.write(dir); err == nil {
			t.Fatal("accepted missing", path)
		}
		dst := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			t.Fatal(err)
		}
		data := []byte("signed " + path)
		if err := os.WriteFile(dst, data, 0600); err != nil {
			t.Fatal(err)
		}
		want.Artifacts = append(want.Artifacts, artifact{path, int64(len(data)), fmt.Sprintf("%x", sha256.Sum256(data))})
	}
	if err := r.write(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "build.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got buildReport
	if err := json.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(err, string(data))
	}
}

func TestIconCache(t *testing.T) {
	dir := t.TempDir()
	src := []byte(`<svg viewBox="0 0 8 8"><rect width="8" height="8" fill="#ff0000"/></svg>`)
	load := func(svg []byte, hit bool) iconPair {
		t.Helper()
		icon, cached, err := loadIcon(dir, svg)
		if err != nil || cached != hit || icon.Source != digest(svg) || icon.IconHash != digest(icon.ICNS) || icon.PreviewHash != digest(icon.PNG) {
			t.Fatalf("cached=%t want %t, error=%v", cached, hit, err)
		}
		return icon
	}
	first := load(src, false)
	corrupt := load(src, true)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	corrupt.PNG[0] ^= 1
	raw, err := json.Marshal(corrupt)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, entries[0].Name()), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if got := load(src, false); !reflect.DeepEqual(got, first) {
		t.Fatal("failed to repair bad cache entry")
	}
	load(src, true)
	other := load(bytes.Replace(src, []byte("#ff0000"), []byte("#0000ff"), 1), false)
	if first.IconHash == other.IconHash || first.PreviewHash == other.PreviewHash {
		t.Fatal("changed SVG yielded stale icon")
	}
	load(src, true)
}
