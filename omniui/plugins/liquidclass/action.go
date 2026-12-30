package liquidclass

import (
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/glasskit"
)

// The interaction model is shared with the original controls. Each surface
// is drawn here so changing finishes does not replace buffers or in-flight work.
var specialized = glasskit.Style{
	Button: Button, Input: Input, Toggle: Toggle, Card: Card, Control: paint,
	Action: func(p *ui.Painter, a ui.SurfaceAppearance, join float64) {
		paintFace(p, a, true)
		// The cap blends into the button while the action is running.
		r := a.Bounds
		d := min(r.W, r.H) - 10
		if join < 1 && d > 0 && !a.Disabled {
			cap := centerCap(r.X+r.W-r.H/2, r.Y+r.H/2, d, d)
			opacity := 1 - max(0, join)
			surface := p.Theme().Surface
			p.ShadeRounded(cap, d/2, func(_, v, _ float64) color.NRGBA {
				return alpha(surface, uint8((186-65*v)*opacity))
			})
		}
	},
	Track: func(p *ui.Painter, a ui.SurfaceAppearance) {
		fill := milk(p.Theme())
		if a.Disabled {
			fill.A /= 2
		}
		finish{fill: fill, radius: a.Bounds.H / 2, shadow: 3}.draw(p, a.Bounds)
	},
	Thumb: func(p *ui.Painter, a ui.SurfaceAppearance) {
		fill := alpha(p.Theme().Surface, 225)
		if a.Disabled {
			fill.A /= 2
		}
		finish{fill: fill, radius: a.Radius, shadow: 2, cap: true, lit: a.Hovered && !a.ReadOnly, light: .5}.draw(p, a.Bounds)
	},
	Reel: func(p *ui.Painter, r ui.Rect) {
		t := p.Theme()
		finish{fill: milk(t), radius: 24}.draw(p, r)
		selection := ui.Rect{X: r.X + 5, Y: r.Y + r.H/2 - 19, W: r.W - 10, H: 38}
		finish{fill: alpha(t.Surface, 203), radius: 19, shadow: 3, indicator: true}.draw(p, selection)
	},
	Field: func(p *ui.Painter, a ui.SurfaceAppearance, join float64) {
		r := a.Bounds
		fill := milk(p.Theme())
		if a.Disabled {
			fill.A /= 2
		}
		finish{fill: fill, radius: a.Radius, shadow: 3}.draw(p, r)
		if join < 1 && r.W > r.H {
			x := r.X + r.W - r.H - 3
			p.Line(x, r.Y+10, x, r.Y+r.H-10, 1, alpha(p.Theme().Text, uint8(34*(1-join))))
		}
	},
	Stack: func(p *ui.Painter, r ui.Rect) {
		finish{fill: alpha(p.Theme().Surface, 178), radius: 20}.draw(p, r)
	},
	Wave: [4]color.NRGBA{{53, 142, 228, 80}, {99, 82, 217, 172}, {255, 119, 118, 165}, {255, 186, 102, 75}},
}

// ActionOptions.Start runs on the UI goroutine. For asynchronous work,
// invoke finish from the UI completion callback of WindowEnvironment.RunTask.
type ActionOptions = glasskit.ActionOptions

// ActionState rejects duplicate starts, stale completions and repeated calls
// to finish. Reset invalidates a completion without stopping application work.
type ActionState = glasskit.ActionState

// ActionButton shows progress, latches success and allows retry after failure.
func ActionButton(id, label string, state *ActionState, o ActionOptions) *ui.Element {
	return specialized.ActionButton(id, label, state, o).FontSize(15).FontWeight(600)
}

// SlideState owns a single confirmation gesture and its action state.
type SlideState = glasskit.SlideState

// SlideToConfirm requires a drag from the handle to the end of the track.
// Right or End arms a keyboard confirmation. Enter confirms and Escape cancels.
func SlideToConfirm(id, label string, state *SlideState, o ActionOptions) *ui.Element {
	return specialized.SlideToConfirm(id, label, state, o).FontSize(15).FontWeight(500)
}

type ReelMode = glasskit.ReelMode

const (
	DateOnly    = glasskit.DateOnly
	TimeOnly    = glasskit.TimeOnly
	DateAndTime = glasskit.DateAndTime
)

// DateReelOptions selects visible segments and the inclusive year limits.
type DateReelOptions = glasskit.DateReelOptions

// DateReelState keeps each drum's position across remounts. The date uses
// Value's location and preserves seconds and nanoseconds while editing.
type DateReelState = glasskit.DateReelState

// DateReel accepts vertical flicks, scrolling, digits and navigation keys.
// A drag only commits on release.
func DateReel(id, label string, state *DateReelState, o DateReelOptions) *ui.Element {
	return specialized.DateReel(id, label, state, o)
}

// InputOptions adds validation, change and submit handlers. Composition
// text does not trigger validation or submit.
type InputOptions = glasskit.InputOptions

// InputWithOptions keeps the editor at id+"/input" across validation and
// clear-button visibility changes, preserving native editing and undo.
func InputWithOptions(id, label string, text *ui.TextBuffer, o InputOptions) *ui.Element {
	return specialized.InputWithOptions(id, label, text, o)
}

// SearchLayer may supply local items, remote search or both. Complete
// asynchronous searches on the UI goroutine.
type SearchLayer = glasskit.SearchLayer

// SearchState rejects stale search results. Call Refresh after updating
// the query programmatically. User edits trigger it automatically.
type SearchState = glasskit.SearchState

// Search groups matches by source. Up/Down move the highlighted result
// without taking focus from the query editor.
func Search(id, label string, state *SearchState, layers []SearchLayer, choose func(layer string, item ui.Option)) *ui.Element {
	// Keep matches on a single pane. A raised button in each row would cast
	// a shadow across its neighbors and be cut off by the scroll viewport.
	style := specialized
	style.Button = func(id, label string, action func()) *ui.Element {
		return ui.Button(id, label, action).Height(38).CornerRadius(16).Variant(ui.Ghost).
			WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
				if a.Variant == ui.Primary {
					p.Fill(a.Bounds, a.Fill, a.Radius)
					return true
				}
				return paintSuggestion(p, a)
			}, false)
	}
	return style.Search(id, label, state, layers, choose)
}

// ToasterState embeds a UI-clock-driven ToastManager. Add with the same
// ID to update a pending notification without changing its order.
type ToasterState = glasskit.ToasterState

// Toaster presents passive notifications. Activate the stack to expand or
// swipe a card to dismiss. Zero duration leaves the notification visible.
func Toaster(id string, state *ToasterState) *ui.Element {
	return specialized.Toaster(id, state)
}

// SweepState controls one page turn. Start accepts an optional immutable
// image of the outgoing page and Stop releases it.
type SweepState = glasskit.SweepState

// SweepPage animates a band above content and below modal windows without
// intercepting input. Start the transition when changing the page.
func SweepPage(id string, state *SweepState, content *ui.Element) *ui.Element {
	return specialized.SweepPage(id, state, content)
}
