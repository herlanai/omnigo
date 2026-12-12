package baseui

import "image/color"

func cornerRadiusAt(r Rect, radii [4]float64, x, y float64) float64 {
	index := 0
	if x >= r.X+r.W/2 {
		index = 1
	}
	if y >= r.Y+r.H/2 {
		if index == 0 {
			index = 3
		} else {
			index = 2
		}
	}
	return radii[index]
}

// FillCorners paints independent top-left/top-right/bottom-right/bottom-left
// corners. The geometry remains bounded to the supplied rectangle.
func (p *Painter) FillCorners(r Rect, c color.NRGBA, radii [4]float64) {
	if radii[0] == radii[1] && radii[1] == radii[2] && radii[2] == radii[3] {
		p.Fill(r, c, radii[0])
		return
	}
	for _, v := range radii {
		if !finite(v) {
			return
		}
	}
	if c.A == 0 {
		return
	}
	if p.batch != nil {
		p.shape(r, radii, 0, c)
		return
	}
	var skip roundedSpan
	if c.A == 255 {
		skip = p.interior(r, max(radii[0], radii[1], radii[2], radii[3]))
		skip.fill = c
	}
	p.rasterSpans(r, func(x, y float64) float64 { return roundedDistance(r, cornerRadiusAt(r, radii, x, y), x, y) }, func(float64, float64) color.NRGBA { return c }, skip)
}
func (p *Painter) StrokeCorners(r Rect, c color.NRGBA, radii [4]float64, width float64) {
	if width <= 0 || !finite(width) || c.A == 0 {
		return
	}
	if radii[0] == radii[1] && radii[1] == radii[2] && radii[2] == radii[3] {
		p.Stroke(r, c, radii[0], width)
		return
	}
	if p.batch != nil {
		p.shape(r, radii, width, c)
		return
	}
	inner := r.inset(width)
	p.rasterSpans(r, func(x, y float64) float64 {
		radius := cornerRadiusAt(r, radii, x, y)
		outer := roundedDistance(r, radius, x, y)
		if inner.W == 0 || inner.H == 0 {
			return outer
		}
		return max(outer, -roundedDistance(inner, max(0, radius-width), x, y))
	}, func(float64, float64) color.NRGBA { return c }, p.interior(inner, max(0, max(radii[0], radii[1], radii[2], radii[3])-width)))
}
func (p *Painter) StrokeEdgeCorners(r Rect, c color.NRGBA, widths, radii [4]float64) {
	edges := []Rect{{r.X, r.Y, r.W, widths[0]}, {r.X + r.W - widths[1], r.Y, widths[1], r.H}, {r.X, r.Y + r.H - widths[2], r.W, widths[2]}, {r.X, r.Y, widths[3], r.H}}
	for i, edge := range edges {
		if widths[i] > 0 {
			q := *p
			q.clip = intersect(q.clip, edge)
			q.StrokeCorners(r, c, radii, widths[i])
		}
	}
}
