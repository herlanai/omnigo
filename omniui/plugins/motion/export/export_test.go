package export

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

func movie() timeline.Composition {
	return timeline.Composition{Width: 96, Height: 54, FPS: 30, Frames: 30, Scale: 2, Draw: func(p *ui.Painter, f animation.Frame) {
		p.Fill(ui.Rect{W: float64(f.Width), H: float64(f.Height)}, color.NRGBA{R: uint8(f.Position * 8), A: 255}, 0)
	}}
}
func TestFilesAndCancellation(t *testing.T) {
	c := movie()
	dir := t.TempDir()
	name := filepath.Join(dir, "a.gif")
	if err := GIF(t.Context(), c, name, Options{}); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, v := range g.Delay {
		sum += v
	}
	if sum != 100 || len(g.Image) != 30 {
		t.Fatal(sum)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err = GIF(ctx, c, name, Options{Progress: func(i, n int) {
		if i == 1 {
			cancel()
		}
	}}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(name)
	if !bytes.Equal(src, after) {
		t.Fatal("overwrote target")
	}
	if err = Video(t.Context(), c, filepath.Join(dir, "bad.mp4"), Options{FFmpeg: filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("missing encoder")
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatal("leftover files")
	}
	if err = Images(t.Context(), c, filepath.Join(dir, "frames", "%04d.jpg"), Options{}); err != nil {
		t.Fatal(err)
	}
	if files, _ := os.ReadDir(filepath.Join(dir, "frames")); len(files) != 30 {
		t.Fatal(len(files))
	}
	if err = Images(t.Context(), c, name, Options{}); err == nil {
		t.Fatal("missing placeholder")
	}
}

func TestParallel(t *testing.T) {
	c := movie()
	count := 0
	err := Frames(t.Context(), c, Options{Workers: 4, Samples: 2}, func(i int, img *image.RGBA) error {
		if i != count || img.RGBAAt(0, 0).R != byte(8*i+2) {
			t.Fatal(i, count)
		}
		count++
		return nil
	})
	if err != nil || count != 30 {
		t.Fatal(err, count)
	}
	stop := errors.New("stop")
	err = Frames(t.Context(), c, Options{Workers: 4}, func(i int, img *image.RGBA) error { return stop })
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err = Frames(ctx, c, Options{Workers: 3, Progress: func(int, int) { cancel() }}, func(int, *image.RGBA) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
