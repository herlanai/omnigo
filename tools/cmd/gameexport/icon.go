package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/herlanai/omnigo/internal/appicon"
)

func digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

type iconPair struct {
	ICNS, PNG                     []byte
	Source, IconHash, PreviewHash string
}

// Only data goes in the local cache. Bump the version if rasterization
// changes. Missing, truncated or stale entries fall back to a fresh render.
func loadIcon(dir string, svg []byte) (iconPair, bool, error) {
	key := digest(svg)
	path := filepath.Join(dir, "icon-v1-"+key+".json")
	var icon iconPair
	if raw, err := readLimited(path, 16<<20); err == nil && json.Unmarshal(raw, &icon) == nil &&
		icon.Source == key && len(icon.ICNS) > 0 && len(icon.PNG) > 0 &&
		icon.IconHash == digest(icon.ICNS) && icon.PreviewHash == digest(icon.PNG) {
		return icon, true, nil
	}
	icns, png, err := appicon.Render(svg)
	if err != nil {
		return iconPair{}, false, err
	}
	icon = iconPair{ICNS: icns, PNG: png, Source: key, IconHash: digest(icns), PreviewHash: digest(png)}
	// A read-only or full cache must not block an otherwise valid build.
	if os.MkdirAll(dir, 0755) == nil {
		if tmp, err := os.CreateTemp(dir, ".icon-*"); err == nil {
			defer os.Remove(tmp.Name())
			err = json.NewEncoder(tmp).Encode(icon)
			if closeErr := tmp.Close(); err == nil && closeErr == nil {
				_ = os.Rename(tmp.Name(), path)
			}
		}
	}
	return icon, false, nil
}
