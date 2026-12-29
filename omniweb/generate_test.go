package omniweb

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateTypeScriptIfRequested(t *testing.T) {
	t.Setenv("OMNIGO_GENERATE", "")
	if requested, err := GenerateTypeScriptIfRequested(nil, nil, nil); requested || err != nil {
		t.Fatalf("normal startup: requested=%v err=%v", requested, err)
	}

	path := filepath.Join(t.TempDir(), "ui", "generated.ts")
	t.Setenv("OMNIGO_GENERATE", path)
	if requested, err := GenerateTypeScriptIfRequested(NewRouter(1, 1024), NewEvents(), NewStreams(1)); !requested || err != nil {
		t.Fatalf("generation: requested=%v err=%v", requested, err)
	}
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Services", "Events", "Streams"} {
		if !bytes.Contains(source, []byte("export type "+name)) {
			t.Errorf("missing %s in %s", name, source)
		}
	}
	if requested, err := GenerateTypeScriptIfRequested(nil, nil, nil); !requested || err == nil {
		t.Fatalf("invalid router: requested=%v err=%v", requested, err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(source, got) {
		t.Fatalf("failed generation changed previous output: %v\n%s", err, got)
	}
}
