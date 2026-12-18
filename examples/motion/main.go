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
	"github.com/herlanai/omnigo/omniui/plugins/motion/media"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

func main() {
	path := flag.String("out", "build/motion/film.mp4", "MP4, MOV, WebM, GIF, PNG, JPEG, WAV, MP3, AAC or M4A path")
	at := flag.Int("frame", 30, "zero-based still frame")
	scale := flag.Int("scale", 1, "output pixels per point (1 to 8)")
	samples := flag.Int("samples", 1, "shutter samples per frame")
	accelerate := flag.Bool("gpu", false, "use a GPU for offscreen drawing")
	style := flag.String("music", "", "arpeggio, ballad, dance, lofi, cinematic, funk or jazz")
	seed := flag.Uint64("seed", 1, "arrangement variation")
	font := flag.String("sf2", film.SoundFont(), "optional SoundFont for the arrangement")
	workers := flag.Int("workers", 1, "parallel CPU workers, 1..16")
	bars := flag.Int("bars", 4, "score bars for audio, MIDI or visualizer")
	tempo := flag.Float64("bpm", 120, "tempo for audio, MIDI or visualizer")
	format := flag.String("visualizer", "", "audio-driven video: wide, portrait, square, W:H or WIDTHxHEIGHT")
	input := flag.String("audio", "", "local audio for the visualizer (requires FFmpeg)")
	size := flag.String("size", "", "output W:H (1080 short edge) or exact WIDTHxHEIGHT")
	list := flag.Bool("list-sizes", false, "list common publishing sizes and exit")
	flag.Parse()
	if *list {
		for _, s := range timeline.VideoPresets() {
			fmt.Printf("%-8s %s\n", s.Label(), s)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c, err := film.New(ctx)
	if err != nil {
		log.Fatal(err)
	}

	ext := strings.ToLower(filepath.Ext(*path))
	midi := ext == ".mid" || ext == ".midi"
	audioOnly := ext == ".wav" || ext == ".mp3" || ext == ".aac" || ext == ".m4a"
	custom := *bars != 4 || *tempo != 120
	if *input != "" && (*format == "" || midi || audioOnly || *style != "" || *bars != 4) {
		log.Fatal("-audio requires -visualizer and replaces the generated score")
	}
	if custom && !midi && !audioOnly && *format == "" {
		log.Fatal("the example video uses four bars at 120 bpm")
	}
	if *input != "" {
		c.Sound, err = media.LoadAudio(ctx, *input, media.Options{})
		if err != nil {
			log.Fatal(err)
		}
		*style = "recording"
	} else if *style != "" || *font != "" || midi || custom {
		styles := map[string]audio.Style{"": audio.Arpeggio, "arpeggio": audio.Arpeggio, "ballad": audio.Ballad, "dance": audio.Dance, "lofi": audio.LoFi, "cinematic": audio.Cinematic, "funk": audio.Funk, "jazz": audio.Jazz}
		choice, ok := styles[*style]
		if !ok {
			log.Fatal("unknown music style")
		}
		if midi {
			score, programs, e := film.Arrangement(choice, *seed, *bars, *tempo)
			if e != nil {
				log.Fatal(e)
			}
			if e = audio.MIDI(ctx, score, programs, *path); e != nil {
				log.Fatal(e)
			}
			fmt.Println(*path)
			return
		}
		c.Sound, err = film.Soundtrack(ctx, choice, *seed, *font, [4]float64{1, 1, 1, 1}, *bars, *tempo)
		c.Scenes[1].Draw = film.Spectrum(c.Sound)
		if err != nil {
			log.Fatal(err)
		}
	}
	if *format != "" {
		c, err = film.Visualizer(c.Sound, *format, *style, *tempo)
		if err != nil {
			log.Fatal(err)
		}
	}
	if *scale < 1 || *scale > 8 {
		log.Fatal("scale must be 1..8")
	}
	if *size != "" {
		if midi || audioOnly || *scale != 1 {
			log.Fatal("-size is for visual output and cannot be combined with -scale")
		}
		output, err := timeline.ParseVideoSize(*size)
		if err != nil {
			log.Fatal(err)
		}
		c, err = film.Resize(c, output)
		if err != nil {
			log.Fatal(err)
		}
	} else if *scale != 1 {
		if c.Scale > 1 {
			log.Fatal("use -scale with wide, portrait or square, or supply exact pixels")
		}
		c.Scale = *scale
		c.Width *= c.Scale
		c.Height *= c.Scale
	}
	if *accelerate {
		device, err := gpu.Open()
		if err != nil {
			log.Fatal(err)
		}
		defer device.Close()
		c.Backend = device
	}
	o := export.Options{Workers: *workers, Samples: *samples, Progress: func(done, total int) {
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
