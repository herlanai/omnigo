package baseui

import (
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Place the four bytes of an RGBA pixel in independent 16-bit lanes. The
// lane order is R, B, G, A, which makes expansion and packing two shifts.
const glyphLanes uint64 = 0x00ff00ff00ff00ff

func expandGlyphPixel(v uint32) uint64 {
	return (uint64(v) | uint64(v)<<24) & glyphLanes
}

// image/draw does mask compositing at 16 bits before dropping the low
// byte. For opaque ink, w = dst*(255-coverage) + ink*coverage is at most
// 65025. The result for each channel is floor(257*w/(255*256)). An exact
// integer correction in this range keeps even translucent destinations
// bit-identical to draw.Over. No addition can carry into a neighbor.
// TestGlyphLaneRounding checks every possible value of w.
func glyphChannels(w uint64) uint32 {
	const ones uint64 = 0x0001000100010001
	const low9 uint64 = 0x01ff01ff01ff01ff
	scaled := w + ((w >> 8) & glyphLanes) + ones
	w += (scaled >> 7) & low9
	packed := (w >> 8) & glyphLanes
	return uint32(packed | packed>>24)
}

func drawOpaqueGlyph(dst *image.RGBA, r image.Rectangle, alpha *image.Alpha, at image.Point, ink uint64) {
	for y := range r.Dy() {
		pos := alpha.PixOffset(at.X, at.Y+y)
		row := alpha.Pix[pos : pos+r.Dx()]
		i := dst.PixOffset(r.Min.X, r.Min.Y+y)
		pixels := dst.Pix[i : i+len(row)*4]
		for x, coverage := range row {
			if coverage == 0 {
				continue
			}
			pixel := pixels[x*4:][:4]
			a := uint64(coverage)
			original := expandGlyphPixel(binary.LittleEndian.Uint32(pixel))
			binary.LittleEndian.PutUint32(pixel, glyphChannels(original*(255-a)+ink*a))
		}
	}
}

func (t *cpuText) drawOpaque(face font.Face, dot fixed.Point26_6, text string, c color.NRGBA) {
	ink := expandGlyphPixel(uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | 0xff000000)
	prev := rune(-1)
	for _, ch := range text {
		if prev >= 0 {
			dot.X += face.Kern(prev, ch)
		}
		r, mask, at, advance, _ := face.Glyph(dot, ch)
		dot.X += advance
		prev = ch
		visible := r.Intersect(t.dst.Rect)
		if visible.Empty() {
			continue
		}
		at = at.Add(visible.Min.Sub(r.Min))
		if alpha, ok := mask.(*image.Alpha); ok && (image.Rectangle{Min: at, Max: at.Add(visible.Size())}).In(alpha.Rect) {
			drawOpaqueGlyph(&t.dst, visible, alpha, at, ink)
		} else {
			draw.DrawMask(&t.dst, visible, t.source(c), image.Point{}, mask, at, draw.Over)
		}
	}
}
