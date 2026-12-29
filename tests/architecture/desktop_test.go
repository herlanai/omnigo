package architecture_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopGoOnlyDependencies(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-tags", "omnigo_goonly", "-deps", "./examples/desktop-counter")
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOPROXY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("listing compact desktop dependencies: %v\n%s", err, out)
	}
	for dep := range strings.FieldsSeq(string(out)) {
		switch dep {
		case "net/http", "crypto/tls", "github.com/herlanai/omnigo/omniweb":
			t.Errorf("Go-only counter pulled in %s", dep)
		}
	}
}

// Exercise the public API outside the repository. Compare both render paths
// on this host so the check does not depend on platform-specific font rasters.
func TestExternalDesktopProfiles(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mod := fmt.Sprintf(`module example.org/desktop
go 1.26.6
require github.com/herlanai/omnigo v0.0.0
replace github.com/herlanai/omnigo => %q
`, filepath.ToSlash(root))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0600); err != nil {
		t.Fatal(err)
	}
	for src, dst := range map[string]string{"../../go.sum": "go.sum", "testdata/desktop.go": "main.go"} {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, dst), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(tags string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "go", "run", "-mod=mod", "-tags="+tags, ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOPROXY=off")
		var logs bytes.Buffer
		cmd.Stderr = &logs
		out, err := cmd.Output()
		if err != nil || len(bytes.Fields(out)) != 4 {
			t.Fatalf("external desktop %q: %v\n%s\n%s", tags, err, out, &logs)
		}
		return out
	}
	standard := run("")
	if compact := run("omnigo_goonly"); !bytes.Equal(standard, compact) {
		t.Fatalf("desktop render changed between profiles:\n%s\n%s", standard, compact)
	}
}
