package glass

import (
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

// ActionOptions.Start runs on the UI goroutine. For asynchronous work use
// WindowEnvironment.RunTask and call finish on its UI completion callback.
type ActionOptions struct {
	PendingLabel, SuccessLabel, RetryLabel string
	Start                                  func(finish func(error))
}

// ActionState rejects duplicate starts and stale or repeated completions.
// Reset invalidates a completion, but does not stop application-owned work.
type ActionState struct {
	pending, succeeded bool
	err                error
	generation         uint64
	join               spring
}

func (a *ActionState) Pending() bool   { return a.pending }
func (a *ActionState) Succeeded() bool { return a.succeeded }
func (a *ActionState) Err() error      { return a.err }
func (a *ActionState) Reset() {
	a.generation++
	a.pending, a.succeeded, a.err = false, false, nil
	a.join.aim(0)
}
func (a *ActionState) start(o ActionOptions) {
	if a.pending || a.succeeded || o.Start == nil {
		return
	}
	a.generation++
	token := a.generation
	a.pending, a.err = true, nil
	a.join.aim(1)
	o.Start(func(err error) {
		if token != a.generation || !a.pending {
			return
		}
		a.pending, a.succeeded, a.err = false, err == nil, err
		if err != nil {
			a.join.aim(0)
		}
	})
}
func (a *ActionState) title(label string, o ActionOptions) string {
	fallback := func(v, alt string) string {
		if v != "" {
			return v
		}
		return alt
	}
	switch {
	case a.pending:
		return fallback(o.PendingLabel, "Working…")
	case a.succeeded:
		return fallback(o.SuccessLabel, "Done")
	case a.err != nil:
		return fallback(o.RetryLabel, "Retry")
	}
	return label
}

func (a *ActionState) button(id, label string, o ActionOptions, run func()) *ui.Element {
	b := ui.Button(id, "", run).Label(a.title(label, o)).Variant(ui.Outline).CornerRadius(24).Width(192).Height(44).AnimateSurface(true).Disabled(o.Start == nil)
	if a.err != nil {
		b.Description(a.err.Error()).Invalid(true)
	}
	return b.ObserveFrame(a.join.advance).AnimateWhile(func() bool { return a.pending || a.join.moving })
}

func (a *ActionState) glyph(p *ui.Painter, x, y float64, s ui.SurfaceAppearance) {
	c := p.Theme().Text
	if s.Disabled {
		c = p.Theme().MutedText
	}
	line := func(x1, y1, x2, y2 float64) { p.Line(x+x1, y+y1, x+x2, y+y2, 1.9, c) }
	switch {
	case a.pending:
		rot := 0.
		if !p.Theme().ReduceMotion {
			rot = float64(p.Now()%time.Second) / float64(time.Second) * 2 * math.Pi
		}
		for i := 0; i < 10; i++ {
			sn, cs := math.Sincos(rot + float64(i)*math.Pi/5)
			c.A = uint8(30 + 22*i)
			line(cs*4, sn*4, cs*7, sn*7)
		}
	case a.succeeded:
		c = p.Theme().Accent
		line(-6, 0, -2, 4)
		line(-2, 4, 6, -5)
	default:
		line(-6, 0, 6, 0)
		line(1, -5, 6, 0)
		line(1, 5, 6, 0)
	}
}

// ActionButton merges the arrow into its body through pending and success.
// Keep state in the window factory. Errors leave the button ready to retry.
func ActionButton(id, label string, state *ActionState, o ActionOptions) *ui.Element {
	if state == nil {
		panic("glass: nil action state")
	}
	return state.button(id, label, o, func() { state.start(o) }).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
		r, t := s.Bounds, p.Theme()
		fill, fg := controlTint(t), t.Text
		if state.err != nil {
			fill = tint(mix(t.Surface, t.Danger, .22), 195)
		}
		if s.Disabled {
			fill.A, fg = fill.A/2, t.MutedText
		}
		join := max(state.join.sample(p), s.Pressure)
		optics.Lens{Radius: r.H / 2, Bend: 10, Blur: 1, Tint: fill, Light: .85, Lit: s.Hovered}.Droplet(p, r, join)
		text := r
		text.W -= r.H + 6
		p.CenteredText(text, state.title(label, o), fg)
		state.glyph(p, r.X+r.W-r.H/2, r.Y+r.H/2, s)
		return true
	}, false)
}

// SlideState is independently owned for each track. Keyboard users can arm
// the track with End or Right and confirm with Enter. Escape disarms it.
type SlideState struct {
	ActionState
	dragging, armed bool
	grab            float64
	slide           spring
}

func (s *SlideState) Reset() {
	s.ActionState.Reset()
	s.dragging, s.armed = false, false
	s.slide.aim(0)
}
func (s *SlideState) cancel() {
	s.dragging, s.armed = false, false
	s.slide.aim(0)
}
func (s *SlideState) position(p *ui.Painter) float64 {
	if s.pending || s.succeeded {
		return 1
	}
	return max(0, min(1, s.slide.sample(p)))
}

// SlideToConfirm accepts only a gesture beginning on the handle, released
// at the end. A track click, capture loss or short drag never runs Start.
func SlideToConfirm(id, label string, state *SlideState, o ActionOptions) *ui.Element {
	if state == nil {
		panic("glass: nil slide state")
	}
	confirm := func() {
		if state.armed && !state.dragging {
			state.cancel()
			state.start(o)
		}
	}
	b := state.button(id, label, o, confirm).Width(264).Height(48)
	if !state.pending && !state.succeeded {
		b.Description("Right or End to arm, Enter to confirm, Escape to cancel")
	}
	b.OnBlur(state.cancel)
	b.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == "Escape" {
			state.cancel()
			return true
		}
		if state.pending || state.succeeded || state.dragging {
			return true
		}
		switch ev.Key {
		case "Right", "End":
			state.armed = true
			state.slide.aim(1)
		case "Left", "Home":
			state.cancel()
		default:
			return false
		}
		return true
	})
	b.OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
		if ev.Kind == "cancel" {
			state.cancel()
			return
		}
		if state.pending || state.succeeded {
			return
		}
		span := r.W - r.H
		switch ev.Kind {
		case "down":
			state.cancel()
			if span < 12 || ev.X > r.X+r.H {
				return
			}
			state.dragging = true
			state.grab = ev.X - r.X
			state.slide.set(0)
		case "move", "up":
			if !state.dragging {
				return
			}
			if span < 12 {
				state.cancel()
				return
			}
			x := (ev.X - r.X - state.grab) / span
			state.slide.set(max(0, min(1, x)))
			if ev.Kind == "up" {
				valid := x >= .96 && ev.Y >= r.Y && ev.Y <= r.Y+r.H
				state.cancel()
				if valid {
					state.start(o)
				}
			}
		}
	})
	b.ObserveFrame(func(now time.Duration, active, reduced bool) {
		if !active {
			state.cancel()
		}
		state.slide.advance(now, active, reduced)
	}).AnimateWhile(func() bool { return state.slide.moving || state.pending })
	return b.WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
		r, t := s.Bounds, p.Theme()
		x := state.position(p)
		d := min(r.W, r.H)
		track := optics.Lens{Radius: r.H / 2, Bend: 6, Blur: 2, Tint: tint(t.Surface, 86)}
		track.Paint(p, r)
		travel := x * (r.W - d)
		fg := t.Text
		if s.Disabled {
			fg = t.MutedText
		}
		text := r
		text.W -= d + 8
		text.X += d + 4
		if state.pending || state.succeeded || state.armed {
			text.X = r.X + 4
		}
		if state.dragging {
			fg.A = uint8(255 * (1 - x))
		}
		title := state.title(label, o)
		if state.armed {
			title = "Enter to confirm"
		}
		p.CenteredText(text, title, fg)
		if travel > 0 && state.dragging {
			p.Fill(ui.Rect{X: r.X + 3, Y: r.Y + 3, W: travel + d/2, H: d - 6}, tint(t.Accent, 88), d/2)
		}
		thumb := ui.Rect{X: r.X + travel + 3, Y: r.Y + 3, W: d - 6, H: d - 6}
		optics.Lens{Radius: d / 2, Bend: 6, Tint: controlTint(t), Elevation: 2, Magnification: 1.35}.Paint(p, thumb)
		state.glyph(p, thumb.X+thumb.W/2, r.Y+r.H/2, s)
		return true
	}, false)
}
