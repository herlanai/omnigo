package glass

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"image"
	"image/color"
	"testing"
)

func TestBlurOwnsPixelsAndSpreadsImpulse(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 5, 5))
	src.SetNRGBA(2, 2, color.NRGBA{255, 255, 255, 255})
	out := Blur(src, 1)
	if out.NRGBAAt(1, 2).A == 0 || out.NRGBAAt(2, 2).A == 255 {
		t.Fatal("not blurred")
	}
	out.Set(2, 2, color.Transparent)
	if src.NRGBAAt(2, 2).A != 255 {
		t.Fatal("aliased source")
	}
}
func TestGlassPreservesChildInteractionAndMotion(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, _ := ui.NewSurface(240, 120, ui.NewTheme(dark))
		clicked := false
		root := Box("glass", Options{Refraction: 3}, ui.Button("button", "Save", func() { clicked = true }))
		if e := s.Mount(root); e != nil {
			t.Fatal(e)
		}
		if _, e := s.RenderScaled(2, nil); e != nil {
			t.Fatal(e)
		}
		s.Focus("button")
		s.Key(ui.KeyEvent{Key: "Enter"})
		if !clicked || s.NeedsAnimation() {
			t.Fatal("glass input or scheduling")
		}
		s.Close()
	}
}

func TestBlurPremultipliedSubImageAndLargeRadius(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 12, 6)).SubImage(image.Rect(3, 1, 6, 3)).(*image.NRGBA)
	src.SetNRGBA(3, 1, color.NRGBA{R: 255, A: 255})
	src.SetNRGBA(5, 1, color.NRGBA{G: 255, A: 0})
	src.SetNRGBA(5, 2, color.NRGBA{B: 255, A: 128})
	blurred := Blur(src, 32)
	want := color.NRGBA{R: 170, B: 85, A: 64}
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			if got := blurred.NRGBAAt(x, y); got != want {
				t.Fatalf("(%d,%d) got %v want %v", x, y, got, want)
			}
		}
	}
}
