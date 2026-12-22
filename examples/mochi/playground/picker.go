package playground

import (
	"fmt"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/mochi"
)

func tile(p *ui.Painter, s ui.SurfaceAppearance, radius float64) {
	t := p.Theme()
	fill := t.Muted
	if s.Hovered {
		fill = t.Hover
	}
	if s.Selected || s.Pressed {
		fill = t.Selection
	}
	p.Fill(s.Bounds, fill, radius)
	if s.Selected {
		p.Stroke(s.Bounds, t.Accent, radius, 1.6)
	}
}

func (l *Lab) inspector() *ui.Element {
	var rows []*ui.Element
	for line := range 2 {
		var cells []*ui.Element
		for col := range 7 {
			i := line*7 + col
			shape := mochi.Shape(i)
			b := ui.Toggle("shape/"+shapes[i], "", l.shape == shape, func(bool) { l.shape = shape }).Label(shapes[i])
			b.Grow(1).Height(36).CornerRadius(10).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
				tile(p, s, 10)
				c := p.Theme().MutedText
				if s.Selected {
					c = p.Theme().Accent
				}
				l.silhouettes[i].Preview(p, s.Bounds, mochi.Flat, mochi.Options{Size: 26, Shape: shape, Color: c}, 0)
				return true
			}, false)
			cells = append(cells, b)
		}
		rows = append(rows, ui.Row(fmt.Sprintf("shape-row/%d", line), cells...).Gap(6).Height(36))
	}
	shapeRows := ui.Column("shapes", rows...).Gap(6)
	var swatches []*ui.Element
	for line := range 2 {
		var cells []*ui.Element
		for col := range 6 {
			i := line*6 + col
			b := ui.Toggle("color/"+colors[i].name, "", l.palette == i, func(bool) { l.palette = i }).Label(colors[i].name)
			b.Grow(1).Height(37).CornerRadius(18).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
				r := s.Bounds
				d := min(r.W, r.H) - 10
				if s.Hovered {
					d += 3
				}
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				circle := func(d float64) ui.Rect { return ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d} }
				c := rgb(colors[i].hex)
				p.Fill(circle(d), c, d/2)
				if s.Selected {
					p.Stroke(circle(d+8), p.Theme().Accent, d, 2)
				}
				return true
			}, false)
			cells = append(cells, b)
		}
		swatches = append(swatches, ui.Row(fmt.Sprintf("swatch-row/%d", line), cells...).Gap(6).Height(37))
	}
	var choices []ui.Option
	for _, name := range expressions {
		choices = append(choices, ui.Option{ID: name, Label: name})
	}
	return panel("inspector",
		caption("shape", "Shape", shapes[l.shape]), shapeRows,
		ui.Separator("rule1"),
		caption("color", "Color", fmt.Sprintf("#%06X", colors[l.palette].hex)), ui.Column("swatches", swatches...).Gap(5),
		ui.Separator("rule2"),
		ui.Text("expression/title", "Expression").FontWeight(600),
		ui.Select("expression", "Expression", &l.expression, choices, func(string) { l.mode, l.loop = mochi.Idle, false }),
	).Width(334).Height(384).Gap(11)
}

func (l *Lab) animations() *ui.Element {
	var choices []*ui.Element
	o := l.config()
	o.Size, o.Cycle = 53, nil
	for i, name := range modes {
		mode := mochi.Mode(i)
		b := ui.Toggle("mode/"+name, "", !l.loop && mode == l.mode, func(bool) { l.loop, l.mode = false, mode }).Label(name)
		b.Grow(1).Height(83).FontSize(13).FontWeight(500).CornerRadius(12).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
			tile(p, s, 12)
			r := s.Bounds
			sample := o
			sample.Mode = mode
			l.poses[i].Preview(p, ui.Rect{X: r.X, Y: r.Y + 4, W: r.W, H: 53}, mochi.Flat, sample, 80*time.Millisecond)
			p.CenteredText(ui.Rect{X: r.X, Y: r.Y + 55, W: r.W, H: 21}, name, p.Theme().Text)
			return true
		}, false)
		choices = append(choices, b)
	}
	return panel("states",
		row("states/header", ui.Text("states/title", "Animation").FontWeight(600).FontSize(16).Grow(1),
			ui.Switch("loop", "Play sequence", l.loop, func(v bool) { l.loop = v; l.paused = false }).Width(151)).Height(24),
		ui.Row("poses", choices...).Gap(9).Height(83),
	).Height(156)
}
