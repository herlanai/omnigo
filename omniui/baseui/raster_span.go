package baseui

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// fillOpaqueRect handles opaque fills whose visible edges lie exactly on the
// pixel grid. Fractional coverage and rounded corners stay on rasterSpans.
func (p *Painter) fillOpaqueRect(r Rect, c color.NRGBA) bool {
	if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || r.W <= 0 || r.H <= 0 {
		return true
	}
	scale := p.Scale()
	left := max(r.X, p.clip.X) * scale
	top := max(r.Y, p.clip.Y) * scale
	right := min(r.X+r.W, p.clip.X+p.clip.W) * scale
	bottom := min(r.Y+r.H, p.clip.Y+p.clip.H) * scale
	if left >= right || top >= bottom {
		// Adjacent fractional edges can still share a coverage pixel.
		return false
	}
	if left != math.Floor(left) || top != math.Floor(top) || right != math.Floor(right) || bottom != math.Floor(bottom) {
		return false
	}
	bounds := p.image.Bounds()
	x0, y0 := max(bounds.Min.X, int(left)), max(bounds.Min.Y, int(top))
	x1, y1 := min(bounds.Max.X, int(right)), min(bounds.Max.Y, int(bottom))
	if x0 >= x1 || y0 >= y1 {
		return true
	}
	base := p.image.PixOffset(x0, y0)
	size := (x1 - x0) * 4
	line := p.image.Pix[base : base+size]
	pixel := uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | 0xff000000
	for i := 0; i < size; i += 4 {
		binary.LittleEndian.PutUint32(line[i:], pixel)
	}
	for y := y0 + 1; y < y1; y++ {
		base += p.image.Stride
		copy(p.image.Pix[base:base+size], line)
	}
	return true
}

// wholePixels returns only pixels entirely inside the rectangle and the clip.
// Conservative rounding keeps fractional boundary coverage on the scalar path.
func (p *Painter) wholePixels(r Rect) image.Rectangle {
	if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || r.W <= 0 || r.H <= 0 {
		return image.Rectangle{}
	}
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	r = intersect(r, p.clip)
	b := p.image.Bounds()
	r = intersect(r, Rect{X: float64(b.Min.X) / scale, Y: float64(b.Min.Y) / scale, W: float64(b.Dx()) / scale, H: float64(b.Dy()) / scale})
	if r.W <= 0 || r.H <= 0 {
		return image.Rectangle{}
	}
	left, top := int(math.Ceil(r.X*scale)), int(math.Ceil(r.Y*scale))
	right, bottom := int(math.Floor((r.X+r.W)*scale)), int(math.Floor((r.Y+r.H)*scale))
	if right <= left || bottom <= top {
		return image.Rectangle{}
	}
	return image.Rect(left, top, right, bottom)
}

// roundedSpan describes a fully covered interior. Keep boundary pixels on
// the scalar path, including fractional clips. No per-frame mask allocation.
type roundedSpan struct {
	bounds                           image.Rectangle
	left, right, top, bottom, radius float64
	fill                             color.NRGBA
}

func (p *Painter) interior(r Rect, radius float64) roundedSpan {
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	radius = max(0, min(radius, r.W/2, r.H/2))
	return roundedSpan{bounds: p.wholePixels(r), left: r.X * scale, right: (r.X + r.W) * scale, top: r.Y * scale, bottom: (r.Y + r.H) * scale, radius: radius * scale}
}

func (s roundedSpan) row(y int) (int, int) {
	if y < s.bounds.Min.Y || y >= s.bounds.Max.Y {
		return 0, 0
	}
	left, right := s.bounds.Min.X, s.bounds.Max.X
	// Use the edge of this pixel row furthest from the center. Both outer
	// corners of every returned pixel must fit inside the rounded rect.
	d := s.radius - min(float64(y)-s.top, s.bottom-float64(y+1))
	if d > 0 {
		inset := s.radius - math.Sqrt(max(0, s.radius*s.radius-d*d))
		left = max(left, int(math.Ceil(s.left+inset)))
		right = min(right, int(math.Floor(s.right-inset)))
	}
	return left, right
}

// blendSolidSpan covers whole pixels only. For alpha in [0,255], a channel's
// numerator is an integer over 255, so an exact half tie cannot occur. The
// +127 implements the same nearest rounding as rasterSpans at coverage 1.
func blendSolidSpan(pixels []byte, c color.NRGBA) {
	a := uint32(c.A)
	remain := 255 - a
	r, g, b, alpha := uint32(c.R)*a+127, uint32(c.G)*a+127, uint32(c.B)*a+127, 255*a+127
	// Window backgrounds often cover the entire span with one color.
	// Blend the first pair once. Stop at the first different pair so
	// detailed or already painted backgrounds use the scalar path.
	if len(pixels) >= 64 {
		original := binary.LittleEndian.Uint64(pixels)
		if uint32(original) == uint32(original>>32) && binary.LittleEndian.Uint64(pixels[8:]) == original {
			v := uint64((r+uint32(pixels[0])*remain)/255) |
				uint64((g+uint32(pixels[1])*remain)/255)<<8 |
				uint64((b+uint32(pixels[2])*remain)/255)<<16 |
				uint64((alpha+uint32(pixels[3])*remain)/255)<<24
			v |= v << 32
			for len(pixels) >= 8 && binary.LittleEndian.Uint64(pixels) == original {
				binary.LittleEndian.PutUint64(pixels, v)
				pixels = pixels[8:]
			}
		}
	}
	for len(pixels) >= 4 {
		pixels[0] = uint8((r + uint32(pixels[0])*remain) / 255)
		pixels[1] = uint8((g + uint32(pixels[1])*remain) / 255)
		pixels[2] = uint8((b + uint32(pixels[2])*remain) / 255)
		pixels[3] = uint8((alpha + uint32(pixels[3])*remain) / 255)
		pixels = pixels[4:]
	}
}
