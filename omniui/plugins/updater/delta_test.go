package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func deltaFixture(t *testing.T, old, next []byte) (string, string, DeltaRelease) {
	t.Helper()
	dir := t.TempDir()
	base, source, patch := filepath.Join(dir, "old"), filepath.Join(dir, "new"), filepath.Join(dir, "delta")
	for p, body := range map[string][]byte{base: old, source: next} {
		if err := os.WriteFile(p, body, 0755); err != nil {
			t.Fatal(err)
		}
	}
	r, err := CreateDelta(t.Context(), base, source, patch)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = CreateDelta(t.Context(), base, source, patch); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	r.URL = "https://example.com/full"
	r.Version = "2.0"
	return base, patch, r
}

func TestDeltaRoundTripAndRecovery(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	old := bytes.Repeat([]byte("aBcD"), 32768)
	for _, n := range []int{3, len(old), len(old) + 1, 2*len(old) + 1} {
		next := append(bytes.Clone(old), bytes.Repeat([]byte{123}, len(old)+1)...)[:n]
		next[n/2] ^= 129
		base, patch, r := deltaFixture(t, old, next)
		if n == len(old) && r.Delta.Size >= int64(n) {
			t.Fatal("sparse edit patch should shrink")
		}
		manifest, _ := json.Marshal(r)
		sig := ed25519.Sign(key, manifest)
		source, err := ApplyDeltaVerified(t.Context(), base, patch, t.TempDir(), manifest, sig, pub)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(source); err != nil || !bytes.Equal(got, next) {
			t.Fatal("wrong reconstruction", n, err)
		}
		tx, err := InstallVerified(t.Context(), base, source, manifest, sig, pub)
		if err != nil {
			t.Fatal(err)
		}
		if err = tx.Close(); err != nil {
			t.Fatal(err)
		}
		tx, err = RecoverInstallation(t.Context(), base, pub)
		if err != nil {
			t.Fatal(err)
		}
		if err = tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(base); err != nil || !bytes.Equal(got, old) {
			t.Fatal("lost original", err)
		}
	}
}

func TestDeltaRejected(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	base, patch, r := deltaFixture(t, []byte("old"), []byte("new"))
	dir := t.TempDir()
	for _, mode := range []string{"base", "signature", "size", "expanded", "target", "patch", "cancel", "format", "corrupt"} {
		t.Run(mode, func(t *testing.T) {
			meta := r
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch mode {
			case "base":
				meta.Delta.BaseSHA256 = strings.Repeat("0", 64)
			case "size":
				meta.Delta.Size++
			case "expanded":
				meta.Size--
			case "target":
				meta.SHA256 = strings.Repeat("0", 64)
			case "patch":
				meta.Delta.SHA256 = strings.Repeat("0", 64)
			case "cancel":
				cancel()
			case "format":
				meta.Delta.Format = "future"
			case "corrupt":
				buf, err := os.ReadFile(patch)
				if err != nil {
					t.Fatal(err)
				}
				buf[len(buf)/2] ^= 1
				if err = os.WriteFile(patch, buf, 0600); err != nil {
					t.Fatal(err)
				}
			}
			manifest, _ := json.Marshal(meta)
			sig := ed25519.Sign(key, manifest)
			if mode == "signature" {
				sig[0] ^= 1
			}
			if path, err := ApplyDeltaVerified(ctx, base, patch, dir, manifest, sig, pub); err == nil || path != "" {
				t.Fatal("accepted", path, err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
				t.Fatal(entries, err)
			}
		})
	}
}

func TestFileRestartRestoresAfterSpawnFailure(t *testing.T) {
	target, source, m, s, k := installFixture(t)
	tx, err := InstallVerified(t.Context(), target, source, m, s, k)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if p, err := tx.RestartAndConfirm(ctx); err == nil {
		p.Kill()
		t.Fatal("launched invalid executable")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "old" {
		t.Fatal("restore failed", err)
	}
}
