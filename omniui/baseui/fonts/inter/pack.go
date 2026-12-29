//go:build ignore

// Run with go generate ./omniui/baseui after updating the original fonts.
package main

import (
	"bytes"
	"compress/gzip"
	"log"
	"os"
	"path/filepath"
)

func main() {
	const root = "fonts/inter"
	out := filepath.Join(root, "packed")
	if err := os.MkdirAll(out, 0755); err != nil {
		log.Fatal(err)
	}
	for _, name := range []string{"Medium", "SemiBold", "Italic", "BoldItalic"} {
		file := "Inter-" + name + ".ttf"
		src, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			log.Fatal(err)
		}
		var compressed bytes.Buffer
		gz, err := gzip.NewWriterLevel(&compressed, gzip.BestCompression)
		if err != nil {
			log.Fatal(err)
		}
		if _, err := gz.Write(src); err != nil {
			log.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, file+".gz"), compressed.Bytes(), 0644); err != nil {
			log.Fatal(err)
		}
	}
}
