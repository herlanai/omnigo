package optics

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Droplet joins a capsule to a round end cap. A smooth minimum of the
// two distance fields makes a neck, then a continuous meniscus. Sample
// the original scene once so the cap never refracts an already-painted rim.
func (l Lens) Droplet(p *ui.Painter, r ui.Rect, joined float64) {
	joined = max(0, min(1, joined))
	if r.W < 2.5*r.H || joined == 1 {
		l.Paint(p, r)
		return
	}
	if joined == 0 {
		gap := min(8., r.H*.18)
		l.Paint(p, ui.Rect{X: r.X, Y: r.Y, W: r.W - r.H - gap, H: r.H})
		l.Paint(p, ui.Rect{X: r.X + r.W - r.H, Y: r.Y, W: r.H, H: r.H})
		return
	}
	src := p.Snapshot(r)
	if src == nil {
		p.Fill(r, l.Tint, r.H/2)
		return
	}
	w, rad := r.W, r.H/2
	gap := min(8., rad*.36) * (1 - joined)
	end := w - 3*rad - gap + 2*rad*joined
	soft := rad * (.38 + .7*joined)
	l.Radius = rad
	face := Blur(src, l.Blur)
	l.shade(src, face)
	// Only the joining frames have a non-convex silhouette. Resolve it
	// at output scale and light it with the same reflection as both ends.
	p.ShadeRounded(r, rad, func(u, v, outer float64) color.NRGBA {
		x, y := u*w, (2*v-1)*rad
		nx, ny, _ := normal(x-w/2, y, w/2-rad, 0)
		d := outer
		if x > end {
			ax, bx := x-end, x-w+rad
			a, b := math.Hypot(ax, y), math.Hypot(bx, y)
			t := max(0, min(1, .5+.5*(a-b)/soft))
			neck := a + (b-a)*t - soft*t*(1-t) - rad
			if neck > outer+1e-6 {
				d = neck
				// Gradient of the smooth union, away from the cap centres.
				if d > -rimWidth-.5 && a > 0 && b > 0 {
					nx, ny = (1-t)*ax/a+t*bx/b, (1-t)*y/a+t*y/b
					if n := math.Hypot(nx, ny); n > 0 {
						nx, ny = nx/n, ny/n
					}
				}
			}
		}
		if d >= .5 {
			return color.NRGBA{}
		}
		c := face.NRGBAAt(min(int(u*float64(face.Rect.Dx())), face.Rect.Max.X-1), min(int(v*float64(face.Rect.Dy())), face.Rect.Max.Y-1))
		if d > outer {
			c.A = uint8(float64(c.A) * min(1, .5-d))
		}
		if d > -rimWidth-.5 {
			light := float64(l.reflection(u, v, nx, ny, r).A) / 255 * min(1, .5+d+rimWidth)
			c.R += uint8(light * float64(255-c.R))
			c.G += uint8(light * float64(255-c.G))
			c.B += uint8(light * float64(255-c.B))
		}
		return c
	})
}
