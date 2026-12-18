package media_test

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/export"
	"github.com/herlanai/omnigo/omniui/plugins/motion/media"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

func TestBoundedVideo(t *testing.T) {
	if os.Getenv("MOTION_FFMPEG") == "" {
		t.Skip("requires FFmpeg")
	}
	for _, size := range []image.Point{{54, 96}, {96, 54}, {96, 96}} {
		path := filepath.Join(t.TempDir(), "clip.mp4")
		c := timeline.Composition{Width: size.X, Height: size.Y, FPS: 30, Frames: 3, Draw: func(p *ui.Painter, f animation.Frame) { p.Fill(p.Clip(), color.NRGBA{G: 255, A: 255}, 0) }}
		if err := export.Video(t.Context(), c, path, export.Options{}); err != nil {
			t.Fatal(err)
		}
		r, err := media.OpenVideoBounded(t.Context(), path, 192, 30, media.Options{})
		if err != nil {
			t.Fatal(err)
		}
		frame, err := r.Frame(t.Context(), 0)
		r.Close()
		if err != nil || frame.Bounds().Size() != size.Mul(2) {
			t.Fatal(size, err)
		}
	}
}
