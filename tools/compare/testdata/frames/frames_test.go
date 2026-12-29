package main

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

type render func(frame int) *image.RGBA

// Frame includes the model change, layout and a fresh CPU RGBA image at
// scale 1. Preflight checks guard against empty frames and stale bindings.
func BenchmarkFrame(b *testing.B) {
	for _, tc := range []struct {
		name  string
		setup func(*testing.B) render
	}{
		{"List", func(b *testing.B) render { return listView(b, false) }},
		{"ListJump", func(b *testing.B) render { return listView(b, true) }},
		{"Grid", func(b *testing.B) render { return gridView(b, false) }},
		{"GridSingle", func(b *testing.B) render { return gridView(b, true) }},
		{"Wrap", wrapView},
	} {
		b.Run(tc.name, func(b *testing.B) {
			draw := tc.setup(b)
			first := draw(0)
			if first.Bounds() != image.Rect(0, 0, frameW, frameH) {
				b.Fatal(first.Bounds())
			}
			second := draw(1)
			if bytes.Equal(first.Pix, second.Pix) {
				b.Fatal("view did not update")
			}
			if tc.name == "Wrap" && second.Bounds().Dx() != width(1) {
				b.Fatal(second.Bounds())
			}
			if tc.name == "List" {
				// Verify the label pixels themselves moved, independently of
				// scrollbar fades or a change to the viewport's background.
				ink, shifted := 0, 0
				for y := 16; y < frameH-16; y++ {
					for x := 0; x < frameW/2; x++ {
						c := first.RGBAAt(x, y)
						if c.A > 200 && c.R < 140 && c.G < 140 && c.B < 140 {
							ink++
							if c == second.RGBAAt(x, y-8) {
								shifted++
							}
						}
					}
				}
				if ink < 500 || shifted*10 < ink*9 {
					b.Fatalf("expected 8px of scrolling: matched %d/%d ink pixels", shifted, ink)
				}
			}
			if tc.name == "Grid" || tc.name == "GridSingle" {
				begin, end := changedCells(1, tc.name == "GridSingle")
				for i := range cells {
					x, y := i%cols*40, i/cols*20
					c := background(i)
					seen, changed := 0, false
					for j := y; j < y+20; j++ {
						for k := x; k < x+40; k++ {
							a := first.RGBAAt(k, j)
							if a == (color.RGBA{R: c.R, G: c.G, B: c.B, A: 255}) {
								seen++
							}
							if a != second.RGBAAt(k, j) {
								changed = true
							}
						}
					}
					if seen < 350 || changed != (begin <= i && i < end) {
						b.Fatalf("grid cell %d: background=%d changed=%v", i, seen, changed)
					}
				}
			}
			if tc.name == "ListJump" {
				if scrollPosition(1, true) != rowHeight*7919 {
					b.Fatal("jump distance")
				}
				differ := 0
				for y := range frameH {
					for x := 0; x < frameW/2; x++ {
						if first.RGBAAt(x, y) != second.RGBAAt(x, y) {
							differ++
						}
					}
				}
				if differ < 300 {
					b.Fatalf("jump left the same rows on screen: %d", differ)
				}
			}
			if tc.name == "List" || tc.name == "ListJump" || tc.name == "Wrap" {
				for y := 0; y < frameH; y += 60 {
					ink := 0
					for j := y; j < y+60; j++ {
						for k := 0; k < frameW-14; k++ {
							c := first.RGBAAt(k, j)
							if c.A > 200 && c.R < 160 && c.G < 160 && c.B < 160 {
								ink++
							}
						}
					}
					if ink < 35 {
						b.Fatalf("blank band at y=%d: %d", y, ink)
					}
				}
			}
			frame := 2
			var img *image.RGBA
			for b.Loop() {
				img = draw(frame)
				frame++
			}
			if img == nil || len(img.Pix) == 0 {
				b.Fatal("no output")
			}
		})
	}
}
