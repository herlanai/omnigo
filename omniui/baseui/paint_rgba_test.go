package baseui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestOpaqueRGBAFrameMatchesReference(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 81, 84)).SubImage(image.Rect(3, 4, 67, 68)).(*image.RGBA)
	draw.Draw(frame, frame.Bounds(), image.NewUniform(color.RGBA{R: 32, G: 128, B: 252, A: 255}), image.Point{}, draw.Src)
	frame.SetRGBA(40, 30, color.RGBA{G: 234, A: 255})
	// Hide the concrete bitmap type to exercise the generic per-pixel path.
	reference := struct{ image.Image }{frame}
	for _, scale := range []float64{1, 2} {
		for _, radius := range []float64{0, 9} {
			paint := func(src image.Image) []byte {
				dst := image.NewRGBA(image.Rect(0, 0, 148, 148))
				p := Painter{image: dst, scale: scale, clip: Rect{X: 6.5, Y: 2, W: 65, H: 64}}
				p.Image(Rect{X: 4, Y: 4, W: 64, H: 64}, src, radius)
				return dst.Pix
			}
			if !bytes.Equal(paint(frame), paint(reference)) {
				t.Fatalf("mismatch scale %v radius %v", scale, radius)
			}
		}
	}
}
