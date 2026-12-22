//go:build android && cgo

package baseui

import (
	"image"
	"math"

	"github.com/herlanai/omnigo/internal/mobilebridge"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Android's system fallback chain includes locale-specific CJK and emoji
// fonts. Cache missing glyphs without reading entire system font collections.
func init() {
	platformFallback = func(size float64) font.Face {
		if !(size > 0 && size <= 256) {
			return nil
		}
		return &androidFace{size: size, cache: make(map[rune]rasterGlyph)}
	}
}

type androidFace struct {
	size    float64
	cache   map[rune]rasterGlyph
	bytes   int
	scratch []int32
}

func (f *androidFace) Close() error                  { f.cache = nil; f.scratch = nil; return nil }
func (f *androidFace) Kern(rune, rune) fixed.Int26_6 { return 0 }
func (f *androidFace) Metrics() font.Metrics {
	return font.Metrics{Height: fixed.I(int(math.Ceil(f.size * 1.25))), Ascent: fixed.I(int(math.Ceil(f.size))), Descent: fixed.I(int(math.Ceil(f.size * .25)))}
}
func (f *androidFace) load(r rune) rasterGlyph {
	if g, ok := f.cache[r]; ok {
		return g
	}
	if f.cache == nil {
		return rasterGlyph{}
	}
	if f.scratch == nil {
		edge := int(math.Ceil(3*f.size)) + 4
		f.scratch = make([]int32, 4+edge*edge)
	}
	p := f.scratch
	n := mobilebridge.Glyph(r, f.size, p)
	g := rasterGlyph{}
	if n > 4 && p[2] > 0 && (n-4)%int(p[2]) == 0 {
		x, y, w := int(p[0]), int(p[1]), int(p[2])
		h := (n - 4) / w
		a := image.NewAlpha(image.Rect(0, 0, w, h))
		for i, pixel := range p[4:n] {
			v := uint32(pixel)
			alpha := v >> 24
			// Preserve contrast inside color glyphs in the monochrome mask.
			luma := (77*((v>>16)&255) + 150*((v>>8)&255) + 29*(v&255)) >> 8
			a.Pix[i] = byte(alpha * (320 - luma) / 320)
		}
		g = rasterGlyph{image.Rect(x, y, x+w, y+h), a, fixed.Int26_6(p[3]), true}
	}
	if len(f.cache) >= 2048 || f.bytes+n > 1<<20 {
		clear(f.cache)
		f.bytes = 0
	}
	if n <= 1<<20 {
		f.cache[r] = g
		f.bytes += n
	}
	return g
}
func (f *androidFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	g := f.load(r)
	return g.advance, g.ok
}
func (f *androidFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	g := f.load(r)
	b := g.relative
	return fixed.R(b.Min.X, b.Min.Y, b.Max.X, b.Max.Y), g.advance, g.ok
}
func (f *androidFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	g := f.load(r)
	return g.relative.Add(image.Pt(dot.X.Floor(), dot.Y.Floor())), g.mask, image.Point{}, g.advance, g.ok
}
