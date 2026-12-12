package baseui

import (
	"image"
	"image/color"
	"math"
)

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
	r = intersect(r, Rect{W: float64(p.image.Bounds().Dx()) / scale, H: float64(p.image.Bounds().Dy()) / scale})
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
