// Command mochi opens Avatar Lab or writes reproducible preview frames.
package main

import (
	_ "embed"
	"flag"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/herlanai/omnigo"
	"github.com/herlanai/omnigo/examples/mochi/playground"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

//go:embed assets/app-icon.png
var icon []byte

func main() {
	out := flag.String("png", "", "export the light and dark views to this directory")
	flag.Parse()
	if *out != "" {
		if err := os.MkdirAll(*out, 0755); err != nil {
			log.Fatal(err)
		}
		for name, dark := range map[string]bool{"dark": true, "light": false} {
			if err := preview(filepath.Join(*out, name+".png"), dark); err != nil {
				log.Fatal(err)
			}
		}
		return
	}
	err := omnigo.Run(omnigo.Options{Icon: icon, GoWindow: func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
		lab := playground.New(env.Dark)
		return omnigo.ContentWindowOptions{Title: "Avatar Lab", Width: playground.Width, Height: playground.Height, MinWidth: playground.MinWidth, MinHeight: playground.MinHeight, DragRegion: "heading", View: lab.View, BeforeRender: lab.BeforeRender}, nil
	}})
	if err != nil {
		log.Fatal(err)
	}
}

func preview(path string, dark bool) error {
	lab := playground.New(dark)
	s, err := ui.NewSurface(playground.Width, playground.Height, lab.Theme())
	if err != nil {
		return err
	}
	defer s.Close()
	if err = s.Mount(lab.View()); err != nil {
		return err
	}
	if err = s.Advance(0); err != nil {
		return err
	}
	if err = s.Advance(540 * time.Millisecond); err != nil {
		return err
	}
	img, err := s.RenderScaled(2, nil)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err = png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
