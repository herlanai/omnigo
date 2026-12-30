package glass

import (
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/glasskit"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

var specialized = glasskit.Style{
	Button: Button, Input: Input, Toggle: Toggle, Card: Card, Control: paint,
	Action: func(p *ui.Painter, a ui.SurfaceAppearance, join float64) {
		t := p.Theme()
		fill := controlTint(t)
		if a.Invalid {
			fill = tint(mix(t.Surface, t.Danger, .22), 195)
		}
		if a.Disabled {
			fill.A /= 2
		}
		optics.Lens{Radius: a.Bounds.H / 2, Bend: 10, Blur: 1, Tint: fill, Light: .85, Lit: a.Hovered}.Droplet(p, a.Bounds, join)
	},
	Track: func(p *ui.Painter, a ui.SurfaceAppearance) {
		optics.Lens{Radius: a.Bounds.H / 2, Bend: 6, Blur: 2, Tint: tint(p.Theme().Surface, 86)}.Paint(p, a.Bounds)
	},
	Thumb: func(p *ui.Painter, a ui.SurfaceAppearance) {
		optics.Lens{Radius: a.Radius, Bend: 6, Tint: controlTint(p.Theme()), Elevation: 2, Magnification: 1.35}.Paint(p, a.Bounds)
	},
	Reel: func(p *ui.Painter, r ui.Rect) {
		optics.Lens{Radius: 23, Bend: 13, Tint: tint(p.Theme().Surface, 58), Blur: 3}.Paint(p, r)
		r = ui.Rect{X: r.X + 5, Y: r.Y + r.H/2 - 19, W: r.W - 10, H: 38}
		optics.Lens{Radius: 17, Bend: 7, Elevation: 1.4, Tint: controlTint(p.Theme())}.Paint(p, r)
	},
	Field: func(p *ui.Painter, a ui.SurfaceAppearance, join float64) {
		c := tint(p.Theme().Surface, 94)
		if a.Disabled {
			c.A /= 2
		}
		optics.Lens{Radius: a.Radius, Blur: 2, Bend: 9, Tint: c}.Droplet(p, a.Bounds, join)
	},
	Stack: func(p *ui.Painter, r ui.Rect) {
		optics.Lens{Radius: 20, Bend: 7, Tint: tint(p.Theme().Surface, 130)}.Paint(p, r)
	},
	Wave: [4]color.NRGBA{{100, 217, 255, 100}, {151, 129, 255, 204}, {255, 194, 234, 215}, {255, 247, 201, 100}},
}

// ActionOptions.Start runs on the UI goroutine. For asynchronous work,
// invoke finish from the UI completion callback of WindowEnvironment.RunTask.
type ActionOptions = glasskit.ActionOptions

// ActionState rejects duplicate starts, stale completions and repeated calls
// to finish. Reset invalidates a completion without stopping application work.
type ActionState = glasskit.ActionState

// ActionButton shows progress, latches success and allows retry after failure.
func ActionButton(id, label string, state *ActionState, o ActionOptions) *ui.Element {
	return specialized.ActionButton(id, label, state, o)
}

// SlideState owns a single confirmation gesture and its action state.
type SlideState = glasskit.SlideState

// SlideToConfirm requires a drag from the handle to the end of the track.
// Right or End arms a keyboard confirmation. Enter confirms and Escape cancels.
func SlideToConfirm(id, label string, state *SlideState, o ActionOptions) *ui.Element {
	return specialized.SlideToConfirm(id, label, state, o)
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
	return specialized.Search(id, label, state, layers, choose)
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
