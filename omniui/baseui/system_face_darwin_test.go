//go:build darwin

package baseui

import (
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

func TestNativeSystemFontFaces(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 500, 150))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for i, weight := range []int{400, 500, 600, 700} {
		f := platformSystemFace("system-ui", weight, 20)
		if f == nil {
			t.Fatal("native system font unavailable")
		}
		if f.Metrics().Ascent <= 0 {
			t.Fatal("invalid metrics")
		}
		for _, r := range "Aa中文界面" {
			if advance, ok := f.GlyphAdvance(r); !ok || advance <= 0 {
				t.Fatalf("missing native fallback %U", r)
			}
		}
		d := font.Drawer{Dst: img, Src: image.Black, Face: f, Dot: fixed.P(10, 25+i*30)}
		d.DrawString("Ag System UI · 中文界面")
		f.Close()
		f.Close()
	}
	if path := os.Getenv("OMNIGO_FONT_SCREENSHOT"); path != "" {
		out, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		if err = png.Encode(out, img); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeGlyphOrientationWeightAndMonospace(t *testing.T) {
	regular := platformSystemFace("system-ui", 400, 28)
	bold := platformSystemFace("system-ui", 700, 28)
	mono := platformSystemFace("system-monospace", 400, 13)
	if regular == nil || bold == nil || mono == nil {
		t.Fatal("native faces unavailable")
	}
	defer regular.Close()
	defer bold.Close()
	defer mono.Close()
	_, mask, _, _, ok := regular.Glyph(fixed.P(0, 40), 'F')
	if !ok {
		t.Fatal("F missing")
	}
	bounds := mask.Bounds()
	top, bottom := 0, 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, a := mask.At(x, y).RGBA()
			if y < bounds.Min.Y+bounds.Dy()/3 {
				top += int(a)
			}
			if y >= bounds.Max.Y-bounds.Dy()/3 {
				bottom += int(a)
			}
		}
	}
	if top <= bottom {
		t.Fatalf("native glyph inverted: top=%d bottom=%d", top, bottom)
	}
	ink := func(f font.Face) uint64 {
		_, m, _, _, _ := f.Glyph(fixed.P(0, 40), 'H')
		var sum uint64
		for y := m.Bounds().Min.Y; y < m.Bounds().Max.Y; y++ {
			for x := m.Bounds().Min.X; x < m.Bounds().Max.X; x++ {
				_, _, _, a := m.At(x, y).RGBA()
				sum += uint64(a)
			}
		}
		return sum
	}
	if ink(bold) <= ink(regular) {
		t.Fatal("system bold weight not applied")
	}
	narrow, _ := mono.GlyphAdvance('i')
	wide, _ := mono.GlyphAdvance('W')
	if narrow != wide {
		t.Fatal("system monospace has proportional advances")
	}
}
