package ceraui

import (
	"image/color"
	"math"
	"strconv"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Alert groups a short announcement and its optional heading.
func (t Theme) Alert(id, title, message string) *ui.Element {
	ink := t.Palette().Ink
	return t.Surface(id,
		ui.Text(id+"/title", title).TextColor(ink).FontWeight(700).Wrap(true).Hidden(title == ""),
		ui.Text(id+"/message", message).TextColor(ink).FontWeight(500).Wrap(true).Hidden(message == ""),
	).Role("alert").Label(title).Description(message).Gap(8).Padding(20)
}

// Empty places an optional symbol above the centered message.
func (t Theme) Empty(id, title, message string, icon ui.IconSource, actions ...*ui.Element) *ui.Element {
	ink := t.Palette().Ink
	parts := make([]*ui.Element, 0, 4)
	if icon != nil {
		parts = append(parts, ui.Icon(id+"/icon", "", icon, ui.IconOptions{Size: 24, Color: ink}))
	}
	centered := func(suffix, value string, weight int) *ui.Element {
		return ui.Row(id+suffix+"-line", ui.Text(id+suffix, value).TextColor(ink).FontWeight(weight).Wrap(true)).
			BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter}).Hidden(value == "")
	}
	parts = append(parts, centered("/title", title, 700), centered("/message", message, 500))
	if len(actions) > 0 {
		parts = append(parts, ui.Row(id+"/actions", actions...).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter, AlignItems: ui.BoxCenter}))
	}
	return t.Surface(id, parts...).Padding(20).Gap(8).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
}

// Separator draws the thin seam and its offset highlight without changing
// layout or hit testing for its neighbors.
func (t Theme) Separator(id string, vertical ...bool) *ui.Element {
	c := t.Palette()
	e := ui.Row(id).Role("separator").Height(1)
	if len(vertical) > 0 && vertical[0] {
		e.Width(1).Height(21)
	}
	return e.PaintDecoration(func(p *ui.Painter, r ui.Rect) {
		shine := r
		shine.X += .6
		shine.Y++
		p.Fill(shine, c.Light, 0)
		p.Fill(r, c.Line, 0)
	})
}

func indicatorSquare(r ui.Rect) ui.Rect {
	d := min(r.H, r.W)
	return ui.Rect{X: r.X + (r.W-d)/2, Y: r.Y + (r.H-d)/2, W: d, H: d}
}

// Spinner has a clear quarter turn. Override both Width and Height to resize
// it. Its animation is synchronized to the host's monotonic frame clock.
func (t Theme) Spinner(id, label string) *ui.Element {
	ink := t.Palette().Ink
	return ui.Canvas(id, label, func(p *ui.Painter, r ui.Rect) {
		r = indicatorSquare(r)
		phase := 0.
		if !p.Theme().ReduceMotion {
			const period = 800 * time.Millisecond
			phase = float64(p.Now()%period) / float64(period) * 2 * math.Pi
		}
		dx, dy := math.Cos(phase), math.Sin(phase)
		p.ShadeStroke(r, r.W/2, 2, func(u, v float64) color.NRGBA {
			x, y := (u-.5)*r.W, (v-.5)*r.H
			dist := (x*dx + y*dy - math.Abs(x*dy-y*dx)) / math.Sqrt2
			return alpha(ink, max(0, min(1, .5-dist*p.Scale())))
		})
	}).Width(17.5).Height(17.5).Role("status").Animate(true)
}

// Skeleton paints a moving diagonal band. ReduceMotion freezes its gradient.
func (t Theme) Skeleton(id string) *ui.Element {
	c := t.Palette()
	return ui.Canvas(id, "", func(p *ui.Painter, r ui.Rect) {
		const period = 1850 * time.Millisecond
		position := 1.
		if !p.Theme().ReduceMotion {
			phase := float64(p.Now()%period) / float64(period)
			position -= .9 * (1 - math.Cos(math.Pi*phase))
		}
		w := r.W * 2.4
		angle := 20 * math.Pi / 180
		dx, dy := math.Cos(angle), math.Sin(angle)
		span := w*dx + r.H*dy
		if span <= 0 {
			return
		}
		p.ShadeRounded(r, 30, func(u, v, edge float64) color.NRGBA {
			at := ((u*r.W+position*(w-r.W))*dx + v*r.H*dy) / span
			return mix(c.Line, c.Recess, max(0, 1-5*math.Abs(at-.5)))
		})
	}).Role("presentation").Height(14).Animate(true)
}

func progressFraction(value float64, limit []float64) float64 {
	maximum := 100.
	if len(limit) > 0 && limit[0] > 0 && !math.IsInf(limit[0], 1) {
		maximum = limit[0]
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return min(1, max(0, value/maximum))
}

// Progress is 220×8 DIP by default. The optional maximum defaults to 100.
func (t Theme) Progress(id, label string, value float64, maximum ...float64) *ui.Element {
	n := progressFraction(value, maximum)
	return ui.Progress(id, label, n).Width(220).Height(8).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if a.Part == ui.SurfaceTrack {
			t.paint(p, a.Bounds, rail, -1)
		} else if a.Bounds.W > 0 {
			t.paint(p, a.Bounds, progressFill, -1)
		}
		return true
	}, false)
}

// ProgressRing has a round-ended value arc, starting at twelve o'clock.
// Both the accessible value and the printed percentage use the clamped ratio.
func (t Theme) ProgressRing(id, label string, value float64, maximum ...float64) *ui.Element {
	n := progressFraction(value, maximum)
	c := t.Palette()
	text := strconv.Itoa(int(math.Round(n*100))) + "%"
	return ui.Progress(id, label, n).Width(86).Height(86).FontSize(16).FontWeight(500).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			if a.Part != ui.SurfaceTrack {
				return true
			}
			r := indicatorSquare(a.Bounds)
			t.paint(p, r, keycap, -1)
			scale := r.W / 42
			track := inset(r, 1.8*scale)
			p.Stroke(track, alpha(c.Ink, .22), track.W/2, 2.4*scale)
			if n > 0 {
				p.ShadeStroke(track, track.W/2, 2.4*scale, func(u, v float64) color.NRGBA {
					azimuth := math.Atan2(u-.5, .5-v)
					if azimuth < 0 {
						azimuth += 2 * math.Pi
					}
					if azimuth > n*2*math.Pi {
						return color.NRGBA{}
					}
					return c.Accent
				})
				if n < 1 {
					for _, angle := range []float64{0, n * 2 * math.Pi} {
						x := r.X + (21+18*math.Sin(angle)-1.2)*scale
						y := r.Y + (21-18*math.Cos(angle)-1.2)*scale
						p.Fill(ui.Rect{X: x, Y: y, W: 2.4 * scale, H: 2.4 * scale}, c.Accent, 1.2*scale)
					}
				}
			}
			p.CenteredText(r, text, c.Ink)
			return true
		}, false)
}
