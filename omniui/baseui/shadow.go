package baseui

import (
	"image/color"
	"math"
)

// Shadow draws a bounded, soft shadow behind a rounded surface. It obeys
// the caller's current clip and never retains the Painter or allocates a bitmap.
func (p *Painter) Shadow(r Rect, radius, blur, offsetY float64, c color.NRGBA) {
	if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || !finite(blur) || !finite(offsetY) || !finite(radius) || blur <= 0 || blur > 32 || math.Abs(offsetY) > 64 || r.W <= 0 || r.H <= 0 {
		return
	}
	p.shadow(r, radius, blur, offsetY, c, roundedSpan{})
}
func (p *Painter) shadow(r Rect, radius, blur, offsetY float64, c color.NRGBA, skip roundedSpan) {
	shape := r
	shape.Y += offsetY
	if p.batch != nil {
		p.softShadow(shape, radius, blur, c)
		return
	}
	spread := blur * 3
	area := Rect{shape.X - spread, shape.Y - spread, shape.W + 2*spread, shape.H + 2*spread}
	p.rasterSpans(area, func(x, y float64) float64 { return -1 }, func(x, y float64) color.NRGBA {
		distance := max(0, roundedDistance(shape, radius, x, y))
		out := c
		out.A = uint8(math.Round(float64(c.A) * math.Exp(-distance*distance/(2*blur*blur))))
		return out
	}, skip)
}

// RaisedShadow casts a shadow behind a face that will cover its interior.
// Surface painters may extend the shadow into the surrounding padding, up
// to the nearest clipping ancestor. Clipped painters keep their own clip.
func (p *Painter) RaisedShadow(r Rect, radius, blur, offset float64, opacity uint8) {
	if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || !finite(radius) ||
		!finite(blur) || !finite(offset) || blur <= 0 || blur > 32 || math.Abs(offset) > 64 ||
		r.W <= 0 || r.H <= 0 || opacity == 0 {
		return
	}
	q := *p
	if p.decorationClip.W > 0 && p.decorationClip.H > 0 && containsFace(p.clip, r) {
		q.clip = p.decorationClip
	}
	q.raisedShadow(r, radius, blur, offset, opacity)
}

// raisedShadow skips pixels guaranteed to be covered by the opaque face.
// The caller supplies the ancestor decoration clip, not the element clip.
func (p *Painter) raisedShadow(r Rect, radius, blur, offset float64, opacity uint8) {
	if p.theme.Background.R < 128 {
		opacity += min(255-opacity, opacity/2)
	}
	skip := p.interior(r, radius)
	p.shadow(r, radius, blur, offset, color.NRGBA{A: opacity}, skip)
}

// Subtraction in intersect can discard a few low bits of fractional widths.
// Do not cut off shadows for an otherwise completely visible face.
func containsFace(clip, face Rect) bool {
	const epsilon = 1e-8
	return face.X >= clip.X-epsilon && face.Y >= clip.Y-epsilon &&
		face.X+face.W <= clip.X+clip.W+epsilon && face.Y+face.H <= clip.Y+clip.H+epsilon
}
