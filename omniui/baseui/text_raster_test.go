package baseui

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func TestCPUTextMatchesClippedDrawer(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 2, 2.5} {
		rect := image.Rect(3, 4, 170, 95)
		actual, want := image.NewRGBA(rect), image.NewRGBA(rect)
		for i := range actual.Pix {
			actual.Pix[i] = byte((i%4 + 1) * 39)
		}
		copy(want.Pix, actual.Pix)
		face := weightedFace(500, false, 14*scale)
		var scratch cpuText
		for i, c := range []color.NRGBA{{23, 156, 172, 121}, {222, 40, 193, 255}, {0, 48, 99, 0}, {27, 46, 74, 181}, {5, 111, 27, 255}} {
			x, y := -1.125+float64(i*6), 14.5+float64(i*7)
			text := "ÅV affine 👩‍💻 e\u0301 test"
			clip := Rect{X: float64(i*7) + .7, Y: 2.4, W: 60.8, H: 42.2}
			f := face
			if i == 1 {
				f = basicfont.Face7x13
			}
			p := &Painter{image: actual, face: f, clip: clip, scale: scale, textScratch: &scratch}
			p.Text(x, y, text, c)
			box := image.Rect(int(math.Ceil(clip.X*scale)), int(math.Ceil(clip.Y*scale)), int(math.Floor((clip.X+clip.W)*scale)), int(math.Floor((clip.Y+clip.H)*scale))).Intersect(rect)
			d := font.Drawer{Dst: want.SubImage(box).(*image.RGBA), Src: image.NewUniform(c), Face: f, Dot: fixed.Point26_6{X: fixed.Int26_6(math.Round(x * scale * 64)), Y: fixed.Int26_6(math.Round(y * scale * 64))}}
			d.DrawString(text)
			if !bytes.Equal(actual.Pix, want.Pix) {
				t.Fatalf("difference at scale %v, draw %d", scale, i)
			}
		}
		face.Close()
	}
}

func TestWrappedParagraphCacheMatchesFreshLayout(t *testing.T) {
	s := surface(t)
	for _, text := range []string{"a b c\n\n雪👩‍💻 \n", strings.Repeat("Hello world ", 50), strings.Repeat("x", 4096), strings.Repeat("字", 2000)} {
		for _, limit := range []int{0, 1, 3} {
			e := Text("p", text).Wrap(true).MaxLines(limit)
			for _, w := range []float64{32, 210, 210, 0.5, 90, 34, 178, 215, 215} {
				got := s.textLines(e, w)
				want := s.wrapLines(text, limit, w, nil)
				if !slices.Equal(got, want) {
					t.Fatalf("limit %d, width %f: %d vs %d lines", limit, w, len(got), len(want))
				}
			}
		}
	}
	for i := range 400 {
		s.textLines(Text("changing", strings.Repeat("n", i)).Wrap(true), 100)
	}
	if len(s.wrapped) > 128 {
		t.Fatal(len(s.wrapped))
	}
}

func TestGlyphLaneRounding(t *testing.T) {
	for i := uint64(0); i <= 65025; i++ {
		v := [4]uint64{i, 65025 - i, i * 71 % 65026, i * 3917 % 65026}
		w := v[0] | v[2]<<16 | v[1]<<32 | v[3]<<48
		got := glyphChannels(w)
		for j, a := range v {
			if byte(got>>(8*j)) != byte(a*257/255>>8) {
				t.Fatalf("input %v, channel %d: %x", v, j, got)
			}
		}
	}
}

func TestCPUTextRejectsSubpixelOnlyClip(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 70, 30))
	for _, clip := range []Rect{{.1, 0, .4, 20}, {0, 9.1, 60, .4}, {17.2, 9.1, 0, 0}} {
		p := Painter{image: img, face: basicfont.Face7x13, clip: clip, scale: 1}
		p.Text(0, 13, "########", color.NRGBA{R: 255, A: 255})
	}
	for _, v := range img.Pix {
		if v != 0 {
			t.Fatal("subpixel clip leaked into destination")
		}
	}
}
