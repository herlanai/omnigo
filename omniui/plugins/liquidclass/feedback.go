package liquidclass

import (
	"image/color"
	"math"
	"strconv"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

func Alert(id, title, message string, destructive ...bool) *ui.Element {
	heading := ui.Label(id+"/title", title).FontWeight(700).Wrap(true)
	body := ui.Label(id+"/message", message).Wrap(true)
	if len(destructive) > 0 && destructive[0] {
		heading.Role("alert")
		body.Role("alert")
	}
	return displayFrame(ui.Column(id, heading, body).Role("alert").Label(title).Padding(20).Gap(8), 22)
}

func Empty(id, title, description string, actions ...*ui.Element) *ui.Element {
	center := ui.BoxLayout{Justify: ui.BoxCenter, AlignItems: ui.BoxCenter}
	children := []*ui.Element{
		ui.Row(id+"/icon", ui.Icon(id+"/glyph", "", lucide.Must("inbox"), ui.IconOptions{Size: 24})).BoxLayout(center),
		ui.Row(id+"/heading", ui.Label(id+"/title", title).FontWeight(700).Role("heading").Wrap(true)).BoxLayout(center),
		ui.Row(id+"/body", ui.Label(id+"/description", description).Role("note").Wrap(true)).BoxLayout(center).Hidden(description == ""),
	}
	if len(actions) > 0 {
		children = append(children, ui.Row(id+"/actions", actions...).Gap(8).BoxLayout(center))
	}
	return displayFrame(ui.Column(id, children...).Padding(20).Gap(8), 22)
}

// Spinner uses the surface clock. A reduced-motion theme leaves an open arc.
func Spinner(id, label string) *ui.Element {
	return ui.Canvas(id, label, func(p *ui.Painter, r ui.Rect) {
		const cycle = 800 * time.Millisecond
		phase := 0.
		if !p.Theme().ReduceMotion {
			phase = float64(p.Now()%cycle) / float64(cycle)
		}
		feedbackArc(p, r, 2, phase, .75, p.Theme().Text)
	}).Width(22).Height(22).Animate(true).Role("status")
}

// Skeleton schedules shimmer frames only while visible and motion is enabled.
func Skeleton(id string, width, height float64) *ui.Element {
	return ui.Canvas(id, "", func(p *ui.Painter, r ui.Rect) {
		const cycle = 1850 * time.Millisecond
		phase := -1.
		if !p.Theme().ReduceMotion {
			phase = .5 - .85*math.Cos(2*math.Pi*float64(p.Now()%cycle)/float64(cycle))
		}
		base := alpha(rgb(0xffffff), 61)
		p.ShadeRounded(r, r.H/2, func(u, v, _ float64) color.NRGBA {
			band := max(0, 1-3*math.Abs(u+.08*v-phase))
			return mix(base, alpha(rgb(0xffffff), 174), band)
		})
	}).Width(width).Height(height).Animate(true).Role("")
}

// Progress and ProgressRing accept a fraction in [0,1] like ui.Progress.
func Progress(id, label string, value float64) *ui.Element {
	return ui.Progress(id, label, value).Height(8).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if a.Part == ui.SurfaceTrack {
			track := alpha(rgb(0xffffff), 69)
			if a.Disabled {
				track.A /= 2
			}
			p.Fill(a.Bounds, track, a.Bounds.H/2)
			return true
		}
		return paint(p, a)
	}, false)
}

func ProgressRing(id, label string, value float64) *ui.Element {
	var track ui.Rect
	return ui.Progress(id, label, value).Width(86).Height(86).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			// baseui issues both parts consecutively. Derive the fraction
			// from them so bound updates also redraw the arc and caption.
			if a.Part == ui.SurfaceTrack {
				track = a.Bounds
				return true
			}
			if track.W <= 0 || track.H <= 0 {
				return true
			}
			progress := a.Bounds.W / track.W
			t := p.Theme()
			ink := t.Text
			if a.Disabled {
				ink = mix(ink, t.Surface, .5)
			}
			size := min(track.W, track.H)
			box := ui.Rect{X: track.X + (track.W-size)/2, Y: track.Y + (track.H-size)/2, W: size, H: size}
			finish{fill: milk(t), radius: size / 2, shadow: 4}.draw(p, box)
			w := size * 2.4 / 42
			s := size * 39 / 42
			r := ui.Rect{X: box.X + (size-s)/2, Y: box.Y + (size-s)/2, W: s, H: s}
			p.Stroke(r, alpha(ink, 56), s/2, w)
			feedbackArc(p, r, w, 0, progress, ink)
			text := strconv.Itoa(int(math.Round(progress*100))) + "%"
			p.WithFont(max(6, min(48, size*.186)), 500, func(q *ui.Painter) {
				q.CenteredText(box, text, ink)
			})
			return true
		}, false)
}

// Start and length are turns clockwise from twelve o'clock. Add round caps
// after shading the stroke to keep both ends smooth at fractional scales.
func feedbackArc(p *ui.Painter, r ui.Rect, width, start, length float64, ink color.NRGBA) {
	size := min(r.W, r.H)
	if size <= 0 || length <= 0 {
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	square := ui.Rect{X: cx - size/2, Y: cy - size/2, W: size, H: size}
	if length >= 1 {
		p.Stroke(square, ink, size/2, width)
		return
	}
	p.ShadeStroke(square, size/2, width, func(u, v float64) color.NRGBA {
		pos := math.Atan2(u-.5, .5-v)/(2*math.Pi) - start
		if pos-math.Floor(pos) > length {
			return color.NRGBA{}
		}
		return ink
	})
	for _, t := range []float64{start, start + length} {
		sin, cos := math.Sincos(2 * math.Pi * t)
		radius := (size - width) / 2
		r := ui.Rect{X: cx + sin*radius - width/2, Y: cy - cos*radius - width/2, W: width, H: width}
		p.Fill(r, ink, width/2)
	}
}
