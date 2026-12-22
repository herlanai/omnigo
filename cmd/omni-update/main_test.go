package main

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/herlanai/omnigo/omniui/plugins/updater"
)

func TestFileDeltaAndRecovery(t *testing.T) {
	dir := t.TempDir()
	base, source, patch := filepath.Join(dir, "app"), filepath.Join(dir, "replacement"), filepath.Join(dir, "delta")
	keyPath, releasePath, sigPath := filepath.Join(dir, "key"), filepath.Join(dir, "release.json"), filepath.Join(dir, "release.sig")
	write := func(path string, body []byte) {
		t.Helper()
		if err := os.WriteFile(path, body, 0755); err != nil {
			t.Fatal(err)
		}
	}
	write(base, []byte("old"))
	write(source, []byte("invalid executable"))
	r, err := updater.CreateDelta(t.Context(), base, source, patch)
	if err != nil {
		t.Fatal(err)
	}
	r.Version = "1.0.0"
	r.URL = "https://example.com/app"
	pub, key, _ := ed25519.GenerateKey(nil)
	m, _ := json.Marshal(r)
	s := ed25519.Sign(key, m)
	write(releasePath, m)
	write(sigPath, s)
	write(keyPath, pub)
	opts := []string{"--file", "--target", base, "--public-key", keyPath}
	if err := run(append(opts, "--delta", patch, "--manifest", releasePath, "--signature", sigPath)); err == nil {
		t.Fatal("invalid replacement executed")
	}
	assertRestored := func() {
		t.Helper()
		if body, err := os.ReadFile(base); err != nil || string(body) != "old" {
			t.Fatal("failed to restore", err)
		}
		if _, err := os.Lstat(base + ".omnigo-update"); !os.IsNotExist(err) {
			t.Fatal("transaction left behind", err)
		}
	}
	assertRestored()
	if _, err := os.Stat(base + ".omnigo-update.lock"); err != nil {
		t.Fatal("failed before entering installation transaction", err)
	}
	tx, err := updater.InstallVerified(t.Context(), base, source, m, s, pub)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Close(); err != nil {
		t.Fatal(err)
	}
	if err = run(append(opts, "--recover", "--rollback")); err != nil {
		t.Fatal(err)
	}
	assertRestored()
}
