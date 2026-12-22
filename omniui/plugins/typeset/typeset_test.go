package typeset

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"golang.org/x/image/font/gofont/goregular"
	"image/color"
	"math"
	"testing"
)

func TestLayout(t *testing.T) {
	s, err := New(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Width: 90, Size: 18, Scale: 1.5, Color: color.NRGBA{A: 255}}
	p, err := s.Layout("é a long line of text\n\nHi", o)
	if err != nil {
		t.Fatal(err)
	}
	if p.Lines < 4 || len(p.Clusters) < 3 || p.Clusters[0].End != 2 || p.HitTest(0, 0) != 0 {
		t.Fatalf("%d lines: %+v", p.Lines, p.Clusters)
	}
	var pixels int
	for _, v := range p.Bitmap.Pix {
		if v != 0 {
			pixels++
		}
	}
	if pixels < 100 {
		t.Fatal("empty glyphs")
	}
	surf, err := ui.NewSurface(300, 400, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer surf.Close()
	if err = surf.Mount(p.Element("title")); err != nil {
		t.Fatal(err)
	}
	if _, err = surf.Render(); err != nil {
		t.Fatal(err)
	}
	o.RTL = true
	rtl, err := s.Layout("אבג", o)
	if err != nil || len(rtl.Clusters) != 3 || rtl.Clusters[0].Start != 2 || !rtl.Clusters[0].RTL || rtl.HitTest(90, 0) != 0 {
		t.Fatal(rtl, err)
	}
	if p.Clusters[0].End != 2 {
		t.Fatal("layout mutated")
	}
	o.Size = math.NaN()
	if _, err = s.Layout("", o); err == nil {
		t.Fatal("invalid size")
	}
}
