package appbuild

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDevPrivateImage(t *testing.T) {
	const marker = "OMNIGO_TEST_DEV_IMAGE"
	if source := os.Getenv(marker); source != "" {
		self, err := os.Executable()
		if err != nil || self == source || !strings.HasPrefix(filepath.Base(self), ".omni-dev-") {
			os.Exit(5)
		}
		// Replacing the configured output while the private sibling runs must
		// succeed. Both paths are in the parent's temporary test directory.
		if err := os.WriteFile(source, []byte("new build"), 0600); err != nil {
			os.Exit(6)
		}
		fmt.Fprintln(os.Stdout, "replaced")
		os.Exit(0)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "test app.exe")
	if err := copyRegular(program, source, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(marker, source)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	var log bytes.Buffer
	child, err := launchDev(ctx, dir, source, []string{"-test.run=^TestDevPrivateImage$"}, &log)
	if err != nil {
		t.Fatal(err)
	}
	defer child.stop()
	select {
	case err = <-child.done:
		if err != nil || strings.TrimSpace(log.String()) != "replaced" {
			t.Fatal(err, log.String())
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	child.stop()
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(source) {
		t.Fatal(entries, err)
	}
}
