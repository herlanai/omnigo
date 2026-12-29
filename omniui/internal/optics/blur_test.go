package optics

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestBlurPassesMatchesIndependentFilters(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 50, 27))
	for y := range 20 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: byte(x * 11), G: byte(y * 12), B: 234, A: byte(x * y)})
		}
	}
	want := Blur(Blur(Blur(src, 3), 3), 4)
	got := BlurPasses(src, 3, 3, 4)
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Fatal("scratch reuse changed filtered pixels")
	}
}
