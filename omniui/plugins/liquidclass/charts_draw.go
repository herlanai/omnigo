package liquidclass

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"sort"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

const chartTurn = math.Pi * 2

func chartAngle(dx, dy float64) float64 {
	v := math.Atan2(dx, -dy) / chartTurn
	if v < 0 {
		v++
	}
	return v
}

func (c *chartPlot) hit(x, y float64, r ui.Rect) int {
	dx, dy := x-r.X-r.W/2, y-r.Y-r.H/2
	n := len(c.labels)
	switch c.kind {
	case radarPlot:
		return int(math.Round(chartAngle(dx, dy)*float64(n))) % n
	case piePlot:
		return c.sliceAt(chartAngle(dx, dy))
	case radialPlot:
		outer := max(1, min(r.W, r.H)/2-5)
		return max(0, min(len(c.slices)-1, int((outer-math.Hypot(dx, dy))/(outer*.56)*float64(len(c.slices)))))
	}
	box := chartBox(r)
	f := max(0, min(1, (x-box.X)/box.W))
	if c.kind == barPlot {
		return min(n-1, int(f*float64(n)))
	}
	return int(math.Round(f * float64(n-1)))
}

func (c *chartPlot) sliceAt(f float64) int {
	return min(len(c.stops)-1, sort.Search(len(c.stops), func(i int) bool { return c.stops[i] > f }))
}

func (c *chartPlot) fraction(i int) float64 {
	if i == 0 {
		return c.stops[0]
	}
	return c.stops[i] - c.stops[i-1]
}

func (c *chartPlot) drawRings(p *ui.Painter, r ui.Rect, focus int) {
	outer := min(r.W, r.H)/2 - 5
	if outer < 1 {
		return
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	radial := c.kind == radialPlot
	hole := outer * c.hole
	if radial {
		hole = outer * .44
	}
	band := (outer - hole) / float64(len(c.slices))
	colors := make([]color.NRGBA, len(c.slices))
	for i, d := range c.slices {
		colors[i] = chartInk(p, i, d.Color)
	}
	scale := p.Scale()
	p.ShadeRounded(ui.Rect{X: x - outer, Y: y - outer, W: 2 * outer, H: 2 * outer}, outer, func(u, v, _ float64) color.NRGBA {
		dx, dy := (u*2-1)*outer, (v*2-1)*outer
		dist := math.Hypot(dx, dy)
		if dist < hole-1/scale {
			return color.NRGBA{}
		}
		a := chartAngle(dx, dy)
		var i int
		var edge float64
		if radial {
			i = min(len(c.slices)-1, max(0, int((outer-dist)/band)))
			center := outer - (float64(i)+.5)*band
			half := (band - min(4, band*.25)) / 2
			angle := math.Mod(a+.375, 1)
			nearest := func(end float64) float64 {
				if angle <= end {
					return math.Abs(center - dist)
				}
				t := chartTurn * min(1-angle, angle-end)
				return math.Hypot(dist-center*math.Cos(t), center*math.Sin(t))
			}
			extent := .75 * min(1, c.slices[i].Value/c.Max)
			edge = half - nearest(extent)
			if extent == 0 || edge < 0 {
				return alpha(p.Theme().Text, uint8(30*max(0, min(1, .5+scale*(half-nearest(.75))))))
			}
		} else {
			i = c.sliceAt(a)
			edge = dist - hole
			if c.fraction(i) < 1 {
				end := c.stops[i]
				start := end - c.fraction(i)
				edge = min(edge, min(a-start, end-a)*chartTurn*dist-.8)
			}
		}
		col := colors[i]
		opacity := (1 - .43*v) * max(0, min(1, .5+scale*edge))
		if focus >= 0 && focus != i {
			opacity *= .48
		}
		return alpha(col, uint8(opacity*float64(col.A)))
	})
	if radial || c.hole >= .42 {
		value, caption := c.total, c.CenterLabel
		if radial || focus >= 0 {
			d := c.slices[max(0, focus)]
			value, caption = d.Value, d.Label
		}
		text := c.FormatValue(value)
		size := min(25, max(10, 2.8*hole/float64(max(1, len([]rune(text))))))
		p.WithFont(size, 600, func(q *ui.Painter) {
			q.CenteredText(ui.Rect{X: x - hole, Y: y - size/2 - 6, W: 2 * hole, H: size + 4}, text, p.Theme().Text)
		})
		p.WithFont(11, 500, func(q *ui.Painter) {
			q.CenteredText(ui.Rect{X: x - hole, Y: y + 10, W: 2 * hole, H: 16}, caption, p.Theme().MutedText)
		})
	}
}

func chartDot(p *ui.Painter, x, y, radius float64, col color.NRGBA) {
	r := ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}
	p.Fill(r, col, radius)
	p.Stroke(r, color.NRGBA{255, 255, 255, 205}, radius, 1.2)
}

func (c *chartPlot) drawRadar(p *ui.Painter, r ui.Rect, focus int) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	radius := min(r.H/2-21, r.W/2-50)
	if radius <= 0 {
		return
	}
	n := len(c.labels)
	angle := chartTurn / float64(n)
	polar := func(i int, d float64) (float64, float64) {
		a := float64(i) * angle
		return cx + d*math.Sin(a), cy - d*math.Cos(a)
	}
	grid := alpha(p.Theme().Text, 46)
	for i, label := range c.labels {
		x, y := polar(i, radius)
		line := grid
		if i == focus {
			line = alpha(p.Theme().Text, 144)
		}
		p.Line(cx, cy, x, y, 1, line)
		for level := 1; level <= 4; level++ {
			a, b := polar(i, radius*float64(level)/4)
			u, v := polar(i+1, radius*float64(level)/4)
			p.Line(a, b, u, v, 1, grid)
		}
		x, y = polar(i, radius+14)
		x += 16 * math.Sin(angle*float64(i))
		p.WithFont(11, 500, func(q *ui.Painter) { q.CenteredText(ui.Rect{X: x - 25, Y: y - 8, W: 50, H: 16}, label, p.Theme().Text) })
	}
	ceiling := c.Max
	if ceiling == 0 {
		for _, j := range c.visible {
			for i := range n {
				ceiling = max(ceiling, c.value(j, i))
			}
		}
		if ceiling == 0 {
			ceiling = 1
		}
	}
	for _, j := range c.visible {
		ink := chartInk(p, j, c.series[j].Color)
		lengths := make([]float64, n)
		for i := range n {
			lengths[i] = radius * max(0, min(1, c.value(j, i)/ceiling))
		}
		// Each point is inside exactly one triangular sector. Intersect its
		// radial ray with that edge to fill the polygon once without seams.
		sine := math.Sin(angle)
		p.ShadeRounded(ui.Rect{X: cx - radius, Y: cy - radius, W: 2 * radius, H: 2 * radius}, radius, func(u, v, _ float64) color.NRGBA {
			dx, dy := (2*u-1)*radius, (2*v-1)*radius
			a := chartAngle(dx, dy) * float64(n)
			i := min(n-1, int(a))
			left, right := lengths[i], lengths[(i+1)%n]
			t := (a - float64(i)) * angle
			if math.Hypot(dx, dy)*(left*math.Sin(t)+right*math.Sin(angle-t)) < left*right*sine {
				return alpha(ink, 55)
			}
			return color.NRGBA{}
		})
		for i, d := range lengths {
			x, y := polar(i, d)
			x2, y2 := polar(i+1, lengths[(i+1)%n])
			p.Line(x, y, x2, y2, 2, ink)
		}
		for i, d := range lengths {
			x, y := polar(i, d)
			size := 3.
			if i == focus {
				size = 5
			}
			chartDot(p, x, y, size, ink)
		}
	}
}

func chartBox(r ui.Rect) ui.Rect {
	margin := min(30, r.W*.08)
	return ui.Rect{X: r.X + margin, Y: r.Y + 10, W: max(1, r.W-margin-14), H: max(1, r.H-39)}
}

func (c *chartPlot) drawXY(p *ui.Painter, r ui.Rect, focus int) {
	box := chartBox(r)
	n := len(c.labels)
	bars := c.kind == barPlot
	stacked := bars && c.Stacked
	x := func(i int) float64 {
		if bars || n == 1 {
			return box.X + box.W*(float64(i)+.5)/float64(n)
		}
		return box.X + box.W*float64(i)/float64(n-1)
	}
	// Normalize before stacking, keeping both positive and negative extrema finite.
	unit := 0.
	for _, j := range c.visible {
		for i := range n {
			unit = max(unit, math.Abs(c.value(j, i)))
		}
	}
	if unit == 0 {
		unit = 1
	}
	type extent struct{ up, down float64 }
	bounds := make([]extent, n)
	base := func(i int, v float64) float64 {
		offset := &bounds[i].up
		if v < 0 {
			offset = &bounds[i].down
		}
		if !stacked {
			return 0
		}
		before := *offset
		*offset += v
		return before
	}
	lo, hi := 0., 0.
	for _, j := range c.visible {
		for i := range n {
			v := c.value(j, i) / unit
			end := v + base(i, v)
			lo, hi = min(lo, end), max(hi, end)
		}
	}
	clear(bounds)
	if hi == lo {
		hi = 1
	}
	step := (hi - lo) / 4
	// Round the grid to a decimal step where the original range permits it.
	tick := unit * step
	if tick > 0 && !math.IsInf(tick, 0) {
		magnitude := math.Pow10(int(math.Floor(math.Log10(tick))))
		if magnitude > 0 {
			base := math.Ceil(tick / magnitude)
			if tick/magnitude > 2 && tick/magnitude <= 2.5 {
				base = 2.5
			}
			candidate := base * magnitude / unit
			if candidate > 0 && !math.IsInf(candidate, 0) {
				step = candidate
			}
		}
	}
	bottom, top := math.Floor(lo/step), math.Ceil(hi/step)
	lo, hi = bottom*step, top*step
	y := func(value float64) float64 { return box.Y + box.H*(hi-value)/(hi-lo) }
	p.WithFont(11, 500, func(q *ui.Painter) {
		for i := bottom; i <= top; i++ {
			at := y(i * step)
			v := max(-math.MaxFloat64, min(math.MaxFloat64, i*step*unit))
			label := fmt.Sprintf("%.3g", v)
			if math.Abs(v) >= 1000 && math.Abs(v) < 1000000 {
				label = fmt.Sprintf("%.3gK", v/1000)
			}
			q.CenteredText(ui.Rect{X: r.X, Y: at - 8, W: box.X - r.X - 2, H: 16}, label, p.Theme().MutedText)
			col := alpha(p.Theme().Text, 45)
			if i == 0 {
				q.Line(box.X, at, box.X+box.W, at, 1, col)
			} else {
				for h := box.X; h < box.X+box.W; h += 7 {
					q.Line(h, at, min(h+3, box.X+box.W), at, 1, col)
				}
			}
		}
		// Match the tick density to the labels. The text painter elides
		// individual labels beyond 42 DIP.
		gap := 24.
		for _, label := range c.labels {
			gap = max(gap, min(42, q.TextWidth(label))+8)
			if gap == 50 {
				break
			}
		}
		ticks := min(n, 1+int(box.W/gap))
		if ticks < n {
			ticks = min(ticks, 1+n/2)
		}
		for j := range ticks {
			i := int(math.Round(float64(j) * float64(n-1) / float64(max(1, ticks-1))))
			q.CenteredText(ui.Rect{X: x(i) - 21, Y: r.Y + r.H - 18, W: 42, H: 16}, c.labels[i], p.Theme().MutedText)
		}
	})
	if focus >= 0 {
		p.Line(x(focus), box.Y, x(focus), box.Y+box.H, 1, alpha(p.Theme().Text, 122))
	}
	cols := len(c.visible)
	if stacked {
		cols = 1
	}
	width := min(40, box.W*.7/float64(n*cols))
	for pos, j := range c.visible {
		ink := c.seriesInk(p, j)
		if bars {
			for i := range n {
				v := c.value(j, i) / unit
				start := base(i, v)
				h := math.Abs(y(start) - y(start+v))
				if h == 0 {
					continue
				}
				left := x(i) - width*.45
				if !stacked {
					left += width * (float64(pos) - float64(cols-1)/2)
				}
				bar := ui.Rect{X: left, Y: min(y(start), y(start+v)), W: width * .9, H: h}
				col := ink
				if focus >= 0 && i != focus {
					col.A /= 2
				}
				radius := min(width*.4, 6)
				if stacked {
					radius = min(radius, 2)
				}
				p.ShadeRounded(bar, radius, func(_, v, _ float64) color.NRGBA { return alpha(col, uint8(float64(col.A)*(1-.43*v))) })
				p.Stroke(bar, col, radius, .8)
			}
			continue
		}
		ys := make([]float64, n)
		for i := range n {
			ys[i] = y(c.value(j, i) / unit)
		}
		if n > 1 {
			chartPath(p, box, ys, y(0), c.Curve, ink, c.kind == areaPlot)
			if c.kind == linePlot && n <= int(box.W/10) {
				for i := range ys {
					chartDot(p, x(i), ys[i], 3.25, ink)
				}
			}
		}
		if focus >= 0 || n == 1 {
			i := max(0, focus)
			chartDot(p, x(i), ys[i], 4, ink)
		}
	}
}

// The gradient and stroke share the same interpolated curve. Limit tangents
// at local extrema so that the curve stays inside each interval.
func chartPath(p *ui.Painter, r ui.Rect, ys []float64, zero float64, curve ChartCurve, ink color.NRGBA, area bool) {
	n := len(ys) - 1
	dx := r.W / float64(n)
	slope := func(i int) float64 {
		if i == 0 {
			return ys[1] - ys[0]
		}
		if i == n {
			return ys[n] - ys[n-1]
		}
		a, b := ys[i]-ys[i-1], ys[i+1]-ys[i]
		if a*b <= 0 {
			return 0
		}
		return 2 * a * b / (a + b)
	}
	y := func(t float64) float64 {
		i := min(n-1, int(t))
		f := t - float64(i)
		a, b := ys[i], ys[i+1]
		switch curve {
		case Linear:
			return a + (b-a)*f
		case Step:
			return a
		}
		return a + (b-a)*f*f*(3-2*f) + f*(1-f)*((1-f)*slope(i)-f*slope(i+1))
	}
	if area {
		p.ShadeRounded(r, 0, func(u, v, _ float64) color.NRGBA {
			py := v*r.H + r.Y
			if (py-y(u*float64(n)))*(py-zero) > 0 {
				return color.NRGBA{}
			}
			return alpha(ink, uint8((.55-.53*v)*float64(ink.A)))
		})
	}
	for i := range n {
		x := r.X + float64(i)*dx
		if curve == Step {
			p.Line(x, ys[i], x+dx, ys[i], 2.6, ink)
			p.Line(x+dx, ys[i], x+dx, ys[i+1], 2.6, ink)
			continue
		}
		steps := 1
		if curve == Smooth {
			steps = max(1, int(math.Ceil(dx/4)))
		}
		a, b := x, ys[i]
		for j := 1; j <= steps; j++ {
			f := float64(j) / float64(steps)
			tx, ty := x+dx*f, y(float64(i)+f)
			p.Line(a, b, tx, ty, 2.6, ink)
			a, b = tx, ty
		}
	}
}

type MetricOptions struct {
	Change    *float64
	Data      []float64
	LineColor color.NRGBA
}

// MetricCard combines a formatted value, optional percentage change and trend.
func MetricCard(id, title, value string, o MetricOptions) *ui.Element {
	info := []*ui.Element{ui.Text(id+"/value", value).FontWeight(600).FontSize(32).Height(38)}
	if o.Change != nil && chartNumber(*o.Change) == *o.Change {
		v := *o.Change
		info = append(info, ui.Canvas(id+"/change", fmt.Sprintf("%+.1f%%", v), func(p *ui.Painter, r ui.Rect) {
			col := p.Theme().MutedText
			dark := darkTheme(p.Theme())
			if v > 0 {
				col = color.NRGBA{0, 102, 76, 255}
				if dark {
					col = color.NRGBA{154, 255, 214, 255}
				}
			}
			if v < 0 {
				col = color.NRGBA{169, 27, 69, 255}
				if dark {
					col = color.NRGBA{255, 207, 219, 255}
				}
			}
			bg := alpha(col, 26)
			if v > 0 {
				bg = alpha(rgb(0x0bb88e), 36)
				if dark {
					bg = alpha(rgb(0x074439), 112)
				}
			} else if v < 0 {
				bg = alpha(rgb(0xef5c67), 36)
				if dark {
					bg = alpha(rgb(0x561b37), 94)
				}
			}
			p.Fill(r, bg, 11)
			if v != 0 {
				x, y := r.X+11, r.Y+r.H/2
				h := math.Copysign(3, v)
				p.Line(x, y+h, x+6, y-h, 1.4, col)
				p.Line(x+6, y-h, x+1, y-h, 1.4, col)
				p.Line(x+6, y-h, x+6, y+h*.6, 1.4, col)
				r.X += 12
				r.W -= 12
			}
			p.WithFont(12, 600, func(q *ui.Painter) { q.CenteredText(r, fmt.Sprintf("%.1f%%", math.Abs(v)), col) })
		}).Width(68).Height(22))
	}
	children := []*ui.Element{ui.Column(id+"/info", info...).Gap(5).Grow(1)}
	if len(o.Data) > 1 {
		values := slices.Clone(o.Data)
		largest := 0.
		for i, v := range values {
			values[i] = chartNumber(v)
			largest = max(largest, math.Abs(values[i]))
		}
		if largest > 0 {
			for i := range values {
				values[i] /= largest
			}
		}
		lo, hi := slices.Min(values), slices.Max(values)
		children = append(children, ui.Canvas(id+"/trend", title, func(p *ui.Painter, r ui.Rect) {
			if r.W <= 12 {
				return
			}
			ys := make([]float64, len(values))
			for i, v := range values {
				ys[i] = r.Y + r.H/2
				if hi > lo {
					ys[i] = r.Y + 6 + (hi-v)/(hi-lo)*(r.H-18)
				}
			}
			ink := chartInk(p, 0, o.LineColor)
			r.X += 4
			r.W -= 8
			chartPath(p, r, ys, r.Y+r.H, Smooth, ink, true)
			chartDot(p, r.X+r.W, ys[len(ys)-1], 4, ink)
		}).Grow(42.0/58).Height(50))
	}
	return Card(id, ui.Text(id+"/title", title).Height(22).FontSize(15).FontWeight(600), ui.Row(id+"/data", children...).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})).Padding(14).Gap(7).CornerRadius(24)
}
