package gameui

import (
	"image"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
)

// Stick retains a normalized analog input. Positive Y points down.
type Stick struct {
	value  game.Point
	active bool
}

func (s *Stick) Value() game.Point { return s.value }

// View captures primary pointer drags and recenters on release or cancel.
// Read Value on each game step or provide an optional change handler.
func (s *Stick) View(id, label string, change func(game.Point)) *ui.Element {
	return ui.Canvas(id, label, func(p *ui.Painter, r ui.Rect) {
		radius := min(r.W, r.H) / 2
		x, y := r.X+r.W/2, r.Y+r.H/2
		p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}, p.Theme().Muted, radius)
		k := radius * .36
		x += s.value.X * (radius - k)
		y += s.value.Y * (radius - k)
		p.Fill(ui.Rect{X: x - k, Y: y - k, W: 2 * k, H: 2 * k}, p.Theme().Accent, k)
	}).Width(112).Height(112).OnPointer(func(e ui.PointerEvent, r ui.Rect) {
		switch e.Kind {
		case "down":
			s.active = true
		case "move":
			if !s.active {
				return
			}
		case "up", "cancel":
			s.active = false
		default:
			return
		}
		var next game.Point
		if s.active {
			radius := max(1, .32*min(r.W, r.H))
			x, y := (e.X-r.X-r.W/2)/radius, (e.Y-r.Y-r.H/2)/radius
			length := math.Hypot(x, y)
			if length > .1 {
				scale := min(1, (length-.1)/.9) / length
				next = game.Point{X: x * scale, Y: y * scale}
			}
		}
		if next != s.value {
			s.value = next
			if change != nil {
				change(next)
			}
		}
	})
}

// Sprite draws a clip at an explicit simulation time. Retain the immutable
// atlas and clip across frames. A nil clock loops using the surface clock.
// Set Width and Height on the returned element to size the viewport.
func Sprite(id, label string, atlas *image.NRGBA, clip *game.Clip, clock func() time.Duration) *ui.Element {
	return ui.Canvas(id, label, func(p *ui.Painter, r ui.Rect) {
		if atlas == nil || clip == nil || r.W <= 0 || r.H <= 0 {
			return
		}
		now := p.Now()
		if clock != nil {
			now = clock()
		} else if p.Theme().ReduceMotion {
			now = 0
		}
		b, _ := clip.Sample(now, true)
		if b.Empty() || !b.In(atlas.Bounds()) {
			return
		}
		scale := min(r.W/float64(b.Dx()), r.H/float64(b.Dy()))
		w, h := float64(b.Dx())*scale, float64(b.Dy())*scale
		p.Image(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, atlas.SubImage(b), 0)
	}).Width(64).Height(64).Animate(clock == nil && clip != nil && atlas != nil && clip.Duration() > 0)
}
