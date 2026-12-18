// Command motion renders the example film without a desktop session.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/herlanai/omnigo/examples/motion/film"
	"github.com/herlanai/omnigo/omniui/baseui/gpu"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/export"
)

func main() {
	path := flag.String("out", "build/motion/film.mp4", "MP4, MOV, WebM, GIF, PNG, JPEG, WAV, MP3, AAC or M4A path")
	at := flag.Int("frame", 30, "zero-based still frame")
	scale := flag.Int("scale", 1, "output pixels per point (1 to 8)")
	samples := flag.Int("samples", 1, "shutter samples per frame")
	accelerate := flag.Bool("gpu", false, "use a GPU for offscreen drawing")
	style := flag.String("music", "", "arpeggio, ballad or dance")
	seed := flag.Uint64("seed", 1, "arrangement variation")
	font := flag.String("sf2", film.SoundFont(), "optional SoundFont for the arrangement")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c, err := film.New(ctx)
	if err != nil {
		log.Fatal(err)
	}
	c.Scale = *scale
	c.Width *= c.Scale
	c.Height *= c.Scale
	if *style != "" || *font != "" {
		styles := map[string]audio.Style{"": audio.Arpeggio, "arpeggio": audio.Arpeggio, "ballad": audio.Ballad, "dance": audio.Dance}
		choice, ok := styles[*style]
		if !ok {
			log.Fatal("unknown music style")
		}
		c.Sound, err = film.Score(ctx, choice, *seed, *font, [4]float64{1, 1, 1, 1})
		if err != nil {
			log.Fatal(err)
		}
	}
	if *accelerate {
		device, err := gpu.Open()
		if err != nil {
			log.Fatal(err)
		}
		defer device.Close()
		c.Backend = device
	}
	o := export.Options{Samples: *samples, Progress: func(done, total int) {
		if done%30 == 0 {
			fmt.Printf("%d/%d\n", done, total)
		}
	}}
	switch strings.ToLower(filepath.Ext(*path)) {
	case ".wav", ".mp3", ".aac", ".m4a":
		err = export.Audio(ctx, c.Sound, *path, o)
	case ".png", ".jpg", ".jpeg":
		err = export.Image(ctx, c, *at, *path, o)
	case ".gif":
		err = export.GIF(ctx, c, *path, o)
	default:
		err = export.Video(ctx, c, *path, o)
	}
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(*path)
}
