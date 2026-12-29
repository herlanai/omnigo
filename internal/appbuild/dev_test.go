package appbuild

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeDevSource(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func devConfig(name string) string {
	return fmt.Sprintf(`{"dev":{"watch":[%q],"args":[%q]},"package":"./app","output":"build/%s","goos":%q,"goarch":%q}`, name, name, name, runtime.GOOS, runtime.GOARCH)
}

func TestDevReloadSwitchesBuildArgsAndRootsTogether(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "omnigo.json")
	a := filepath.Join(dir, "A", "source.go")
	b := filepath.Join(dir, "B", "page.tsx")
	writeDevSource(t, a, "package main")
	writeDevSource(t, b, "page")
	writeDevSource(t, config, devConfig("A"))
	var log bytes.Buffer
	var starts []string
	builds, preparations, stops := 0, 0, 0
	fail := false
	s := devSession{config: config, output: &log}
	defer s.stop()
	s.run = func(_ context.Context, _ string, argv, _ []string, _ io.Writer) error {
		if slices.Equal(argv, []string{"frontend", "build"}) {
			preparations++
			return nil
		}
		builds++
		if fail {
			return errors.New("compile")
		}
		return os.WriteFile(argv[4], []byte("binary"), 0700)
	}
	s.launch = func(_ context.Context, wd, binary string, args []string, _ io.Writer) (devChild, error) {
		if wd != dir || len(args) != 1 || binary != filepath.Join(dir, "build", args[0]) || len(starts) != stops {
			t.Fatalf("launch %q %q %v after %d stops", wd, binary, args, stops)
		}
		starts = append(starts, args[0])
		return devChild{stop: func() { stops++ }}, nil
	}
	poll := func(want ...string) {
		t.Helper()
		if err := s.poll(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(starts, want) || stops != len(want)-1 {
			t.Fatalf("started %v, stopped %d, want %v\n%s", starts, stops, want, log.String())
		}
	}
	poll("A")
	for _, invalid := range []string{
		"{", `{}`, devConfig(""),
		strings.Replace(devConfig("A"), `"args":["A"]`, `"args":["a\u0000b"]`, 1),
		strings.Replace(devConfig("A"), `"watch":["A"]`, `"watch":[]`, 1),
	} {
		writeDevSource(t, config, invalid)
		poll("A")
	}
	if builds != 1 || log.Len() == 0 {
		t.Fatalf("invalid config triggered build or was silent: %d %s", builds, log.String())
	}
	configB := strings.Replace(devConfig("B"), `"package":`, `"before":[["frontend","build"]],"package":`, 1)
	writeDevSource(t, config, configB)
	fail = true
	poll("A")
	if builds != 2 {
		t.Fatal("did not try new config")
	}
	writeDevSource(t, a, "old roots still watched")
	poll("A")
	if builds != 3 {
		t.Fatal("lost active roots after failed build")
	}
	fail = false
	writeDevSource(t, b, "fixed in new root")
	poll("A", "B")
	writeDevSource(t, a, "removed root")
	poll("A", "B")
	writeDevSource(t, b, "new root")
	poll("A", "B", "B")
	poll("A", "B", "B")
	if preparations != 4 {
		t.Fatalf("expected frontend build for each B build attempt, got %d", preparations)
	}
	s.stop()
	if stops != 3 {
		t.Fatalf("stopped %d children", stops)
	}
}

func TestDevChangesDuringBuildAndInitialFailure(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "omnigo.json")
	writeDevSource(t, config, devConfig("A"))
	s := devSession{config: config, output: io.Discard}
	builds, starts := 0, 0
	s.run = func(_ context.Context, _ string, argv, _ []string, _ io.Writer) error {
		builds++
		switch builds {
		case 1:
			return errors.New("initial compile failure")
		case 2:
			writeDevSource(t, config, devConfig("B"))
		case 3:
			writeDevSource(t, filepath.Join(dir, "B", "page.tsx"), "during new build")
		}
		return os.WriteFile(argv[4], []byte("binary"), 0700)
	}
	s.launch = func(_ context.Context, _, _ string, args []string, _ io.Writer) (devChild, error) {
		if want := []string{"A", "B", "B"}[starts]; args[0] != want {
			t.Fatalf("got %q, want %q", args[0], want)
		}
		starts++
		return devChild{}, nil
	}
	for i := 0; i < 4; i++ {
		if i == 1 {
			writeDevSource(t, filepath.Join(dir, "A", "new.go"), "fixed")
		}
		if err := s.poll(t.Context()); err != nil || starts != i {
			t.Fatalf("poll %d: %d starts, %v", i, starts, err)
		}
	}
}

func TestDevCancellationDuringBuildNeverStartsApplication(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := devSession{config: filepath.Join(t.TempDir(), "omnigo.json"), output: io.Discard}
	writeDevSource(t, s.config, devConfig("A"))
	s.run = func(context.Context, string, []string, []string, io.Writer) error {
		cancel()
		return nil
	}
	s.launch = func(context.Context, string, string, []string, io.Writer) (devChild, error) {
		t.Fatal("started after cancellation")
		return devChild{}, nil
	}
	if err := s.poll(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestDevWatchReadsOnlyChangedSources(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source")
	writeDevSource(t, path, "old")
	writeDevSource(t, filepath.Join(dir, "other"), "unchanged")
	writeDevSource(t, filepath.Join(dir, "node_modules", "ignored"), "ignored")
	writeDevSource(t, filepath.Join(dir, ".hidden", "ignored"), "ignored")
	stamp := time.Unix(1_000_000_000, 0)
	var watch devWatch
	scan := func(want bool, bytes int64) {
		t.Helper()
		changed, err := watch.scan(t.Context(), []string{dir, path})
		if err != nil || changed != want || watch.bytesRead != bytes {
			t.Fatalf("changed=%v read=%d err=%v, want %v %d", changed, watch.bytesRead, err, want, bytes)
		}
	}
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	scan(true, 12)
	scan(false, 0)
	for _, data := range []string{"old", "new"} {
		writeDevSource(t, path+".tmp", data)
		if err := os.Chtimes(path+".tmp", stamp, stamp); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			t.Fatal(err)
		}
		scan(data != "old", 3)
	}
	writeDevSource(t, path, "foo")
	scan(true, 3)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	scan(true, 0)
	scan(false, 0)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := watch.scan(ctx, []string{dir}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func BenchmarkDevWatchIdle(b *testing.B) {
	root := b.TempDir()
	data := make([]byte, 64<<10)
	for i := 0; i < 256; i++ {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("file-%03d.txt", i)), data, 0600); err != nil {
			b.Fatal(err)
		}
	}
	paths := []string{root}
	var watch devWatch
	if _, err := watch.scan(b.Context(), paths); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	var total int64
	for b.Loop() {
		if changed, err := watch.scan(b.Context(), paths); err != nil || changed {
			b.Fatalf("changed=%v err=%v", changed, err)
		}
		total += watch.bytesRead
	}
	b.ReportMetric(float64(total)/float64(b.N), "read-B/op")
}
