// Command appicon rasterizes Studio's vector mark and writes a macOS ICNS file.
// PNG-backed ICNS entries cover standard and Retina sizes without external tools.
package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/herlanai/omnigo/internal/appicon"
)

func main() {
	source := flag.String("source", "examples/studio/assets/app-icon.svg", "vector source")
	output := flag.String("out", "build/studio/AppIcon.icns", "ICNS destination")
	preview := flag.String("preview", "", "optional 1024px PNG destination")
	flag.Parse()
	data, err := os.ReadFile(*source)
	if err != nil {
		log.Fatal(err)
	}
	icns, png, err := appicon.Render(data)
	if err != nil {
		log.Fatal(err)
	}
	if *preview != "" {
		write(*preview, png)
	}
	write(*output, icns)
}
func write(path string, data []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		log.Fatal(err)
	}
}
