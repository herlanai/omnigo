package motion

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
)

func movie() Composition {
	return Composition{Width: 96, Height: 54, FPS: 30, Frames: 30, Scale: 2, Draw: func(p *ui.Painter, f Frame) {
		p.Fill(ui.Rect{W: float64(f.Width), H: float64(f.Height)}, color.NRGBA{R: uint8(f.Position * 8), A: 255}, 0)
	}}
}
func TestMediaRoundTrip(t *testing.T) {
	if os.Getenv("MOTION_FFMPEG") == "" {
		t.Skip("set MOTION_FFMPEG to test codecs")
	}
	c := movie()
	for _, ext := range []string{"mp4", "mov", "webm"} {
		t.Run(ext, func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "film."+ext)
			c.Sound = audio.Sound{Samples: make([]float32, 48000)}
			for i := range c.Sound.Samples {
				c.Sound.Samples[i] = float32(.4 * math.Sin(2*math.Pi*440*float64(i/2)/48000))
			}
			if err := Video(t.Context(), c, name, Options{}); err != nil {
				t.Fatal(err)
			}
			imgs, err := LoadClip(t.Context(), name, 96, 54, 30, Options{})
			if err != nil || len(imgs) != 30 || imgs[28].NRGBAAt(1, 1).R < 200 {
				t.Fatal(len(imgs), err)
			}
			s, err := LoadAudio(t.Context(), name, Options{})
			if err != nil || s.Len() < 47000 || s.Len() > 50000 {
				t.Fatal(s.Len(), err)
			}
			if math.Abs(float64(s.Samples[600])) < .03 || math.Abs(float64(s.Samples[72000])) > .01 {
				t.Fatal("sound or padding")
			}
		})
	}
}

func TestAudioFiles(t *testing.T) {
	if os.Getenv("MOTION_FFMPEG") == "" {
		t.Skip("set MOTION_FFMPEG to test codecs")
	}
	sound, err := audio.Render(t.Context(), audio.Composition{Duration: time.Second, Tracks: []audio.Track{{Gain: 1, Notes: []audio.Note{{MIDI: 64, Beats: 1, Velocity: .5}}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".wav", ".mp3", ".aac", ".m4a"} {
		path := filepath.Join(t.TempDir(), "sound"+ext)
		if err = Audio(t.Context(), sound, path, Options{}); err != nil {
			t.Fatal(ext, err)
		}
		s, err := LoadAudio(t.Context(), path, Options{})
		if err != nil || s.Len() < 47000 || s.Len() > 51000 {
			t.Fatal(ext, err, s.Len())
		}
	}
}

func TestStreaming(t *testing.T) {
	if os.Getenv("MOTION_FFMPEG") == "" {
		t.Skip("requires FFmpeg")
	}
	c := movie()
	name := filepath.Join(t.TempDir(), "clip.mp4")
	if err := Video(t.Context(), c, name, Options{}); err != nil {
		t.Fatal(err)
	}
	v, err := OpenVideo(name, 96, 54, c.FPS, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	var first []byte
	for _, i := range []int{8, 8, 20, 8, 29} {
		img, err := v.Frame(t.Context(), i)
		if err != nil {
			t.Fatal(err)
		}
		if i == 8 {
			pix := img.(*image.NRGBA).Pix
			if first == nil {
				first = bytes.Clone(pix)
			} else if !bytes.Equal(pix, first) {
				t.Fatal("seek drift")
			}
		}
	}
	if _, err = v.Frame(t.Context(), 30); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = v.Frame(ctx, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	v.Close()
	if _, err = v.Frame(t.Context(), 0); err == nil {
		t.Fatal("closed reader")
	}
}

// Existing callers can continue to use only the root package.
func TestCompositionAPI(t *testing.T) {
	c := movie()
	c.Effects = Effects{Saturation: -1}
	c.Scenes = []Scene{{Draw: c.Draw, Frames: 16}, {Draw: c.Draw, Frames: 16, Overlap: 2, Transition: Slide}}
	c.Draw = nil
	p, err := NewPlayer(c)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err = p.Seek(14); err != nil || p.Index() != 14 {
		t.Fatal(err)
	}
	if Preview("motion", p) == nil {
		t.Fatal("missing preview")
	}
	img, err := Still(t.Context(), c, p.Index(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if v := img.RGBAAt(0, 0); v.R != v.B || v.R == 0 {
		t.Fatal(v)
	}
}
