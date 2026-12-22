//go:build js && wasm

package baseui

import (
	"fmt"
	"image"
	"math"
	"syscall/js"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Fonts stay in the browser. Only glyphs missing from the bundled face
// cross into Canvas2D. fallbackFace caches the owned masks.
func init() {
	platformFallback = func(size float64) font.Face {
		doc := js.Global().Get("document")
		if !doc.Truthy() || size <= 0 || size > 512 {
			return nil
		}
		canvas := doc.Call("createElement", "canvas")
		edge := int(math.Ceil(size*3)) + 4
		canvas.Set("width", edge)
		canvas.Set("height", edge)
		ctx := canvas.Call("getContext", "2d", map[string]any{"willReadFrequently": true})
		if !ctx.Truthy() {
			return nil
		}
		ctx.Set("font", fmt.Sprintf("%.4fpx system-ui, sans-serif", size))
		return &browserFace{ctx: ctx, edge: edge, size: size, metrics: make(map[rune]browserMetric)}
	}
}

type browserMetric struct {
	rect    image.Rectangle
	advance fixed.Int26_6
}
type browserFace struct {
	ctx     js.Value
	edge    int
	size    float64
	metrics map[rune]browserMetric
}

func (f *browserFace) Close() error                  { f.ctx = js.Undefined(); f.metrics = nil; return nil }
func (f *browserFace) Kern(rune, rune) fixed.Int26_6 { return 0 }
func (f *browserFace) Metrics() font.Metrics {
	return font.Metrics{Height: fixed.I(int(math.Ceil(f.size * 1.25))), Ascent: fixed.I(int(math.Ceil(f.size))), Descent: fixed.I(int(math.Ceil(f.size * .25)))}
}
func (f *browserFace) measure(r rune) browserMetric {
	if v, ok := f.metrics[r]; ok {
		return v
	}
	m := f.ctx.Call("measureText", string(r))
	side := func(key string) int { return int(math.Ceil(m.Get("actualBoundingBox"+key).Float())) + 1 }
	rect := image.Rect(-side("Left"), -side("Ascent"), side("Right"), side("Descent"))
	v := browserMetric{rect, fixed.Int26_6(math.Round(m.Get("width").Float() * 64))}
	if len(f.metrics) >= 2048 {
		clear(f.metrics)
	}
	f.metrics[r] = v
	return v
}
func (f *browserFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) { return f.measure(r).advance, true }
func (f *browserFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	m := f.measure(r)
	return fixed.R(m.rect.Min.X, m.rect.Min.Y, m.rect.Max.X, m.rect.Max.Y), m.advance, true
}
func (f *browserFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	m := f.measure(r)
	w, h := m.rect.Dx(), m.rect.Dy()
	if w <= 0 || h <= 0 || w > f.edge || h > f.edge {
		return image.Rectangle{}, image.NewAlpha(image.Rectangle{}), image.Point{}, m.advance, false
	}
	f.ctx.Call("clearRect", 0, 0, w, h)
	f.ctx.Call("fillText", string(r), float64(-m.rect.Min.X)+float64(dot.X&63)/64, float64(-m.rect.Min.Y)+float64(dot.Y&63)/64)
	buf := make([]byte, 4*w*h)
	js.CopyBytesToGo(buf, f.ctx.Call("getImageData", 0, 0, w, h).Get("data"))
	a := image.NewAlpha(image.Rect(0, 0, w, h))
	for i := range a.Pix {
		a.Pix[i] = buf[4*i+3]
	}
	return m.rect.Add(image.Pt(dot.X.Floor(), dot.Y.Floor())), a, image.Point{}, m.advance, true
}
