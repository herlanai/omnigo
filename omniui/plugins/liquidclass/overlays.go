package liquidclass

import (
	"image"
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

// Frost the scene beneath modal windows once per paint, before applying
// the dimming layer. The sample spacing depends on the framebuffer size.
func modalBackdrop(p *ui.Painter, r ui.Rect) {
	p.FilterBackdrop(r, func(in *image.NRGBA, step int) *image.NRGBA {
		radius := max(1, 4/step)
		return optics.BlurPasses(in, radius-1, radius-1, radius)
	})
}

func modalSurface(e *ui.Element) *ui.Element {
	return Frost(e.CornerRadius(26).Padding(24).Gap(18).Width(420).
		Backdrop(color.NRGBA{R: 3, G: 20, B: 40, A: 85}).BackdropFilter(modalBackdrop))
}

func dismissButton(id, label string, dismiss func()) *ui.Element {
	return IconButton(id, label, lucide.X(), dismiss).Width(34).Height(34).
		CornerRadius(17).Disabled(dismiss == nil)
}

// Dialog is a controlled focus scope. The owner closes it in the callback
// and can set AutoFocus on the returned element.
func Dialog(id, title string, open bool, close func(), children ...*ui.Element) *ui.Element {
	header := ui.Row(id+"/header", ui.Heading(id+"/title", title, 3).Grow(1),
		dismissButton(id+"/close", "Close", close)).
		Gap(12).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	return modalSurface(ui.Modal(id, title, open, close, append([]*ui.Element{header}, children...)...))
}

// AlertDialog focuses Cancel and cannot be dismissed via its backdrop.
func AlertDialog(id, title, message string, open bool, cancel, confirm func()) *ui.Element {
	return modalSurface(ui.AlertDialog(id, title, message, open, cancel, confirm))
}

// Sheet docks a modal 10 DIP from the given edge.
func Sheet(id, title string, open bool, side ui.Side, close func(), children ...*ui.Element) *ui.Element {
	return Dialog(id, title, open, close, children...).OverlayLayout(ui.OverlayLayout{
		Sheet: true, Side: side, Inset: 10,
	})
}

// Drawer is a centered, inset bottom panel. Drag down on its handle to dismiss.
func Drawer(id, title string, state *ui.DrawerState, close func(), children ...*ui.Element) *ui.Element {
	return modalSurface(ui.Drawer(id, title, state, close, children...)).Width(640).AutoFocus(id + "/close").
		OverlayLayout(ui.OverlayLayout{Sheet: true, Side: ui.Bottom, Inset: 10})
}

func floating(e *ui.Element) *ui.Element {
	return Frost(e.CornerRadius(22).Padding(16).Width(0).
		BoxLayout(ui.BoxLayout{MinWidth: 170}).
		OverlayLayout(ui.OverlayLayout{Align: ui.BoxCenter, Gap: 8}))
}

// Popover centers below an existing anchor, flipping at viewport edges.
func Popover(id, anchor string, open bool, close func(), children ...*ui.Element) *ui.Element {
	return floating(ui.Popover(id, anchor, open, close, children...))
}

// Popup includes a button to toggle the anchored focus scope. Arrow down
// opens it from the keyboard, and Escape restores focus to the trigger.
func Popup(id, label string, open bool, change func(bool), children ...*ui.Element) *ui.Element {
	if change == nil {
		panic("liquidclass: nil popup change handler")
	}
	trigger := Button(id+"/trigger", label, func() { change(!open) }).Expanded(open).
		OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key != "Down" {
				return false
			}
			if !ev.Repeat && !open {
				change(true)
			}
			return true
		})
	return ui.Column(id, trigger, Popover(id+"/popup", trigger.ID(), open, func() { change(false) }, children...)).Gap(0)
}

// HoverCard stays open while the pointer or focus is within the anchor or panel.
func HoverCard(id, anchor string, children ...*ui.Element) *ui.Element {
	return floating(ui.HoverCard(id, anchor, children...))
}

// Tooltip opens immediately for keyboard focus and pointer entry. It uses
// the lighter, more transparent finish of an inline control.
func Tooltip(id, anchor, text string) *ui.Element {
	return ui.Tooltip(id, anchor, text).Variant(ui.Secondary).HoverDelay(0, 0).Placement(ui.Above).
		CornerRadius(12).OverlayLayout(ui.OverlayLayout{Align: ui.BoxCenter, Gap: 8}).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingTop: 6, PaddingBottom: 6, PaddingLeft: 12, PaddingRight: 12}).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			finish{fill: milk(p.Theme()), radius: a.Radius, shadow: 4}.draw(p, a.Bounds)
			return true
		}, false)
}

// Menu and command rows share one panel, with a flat highlight on the
// current choice. The trigger and the query editor retain their own surfaces.
func choices(e *ui.Element) *ui.Element {
	return e.AnimateSurface(true).WithSurfacePainter(paintSuggestion, true)
}

// DropdownMenu binds a menu to a supplied button. For a button group, only
// the last action is replaced and the entire group serves as its anchor.
func DropdownMenu(id string, trigger *ui.Element, state *ui.MenuState, items []ui.MenuItem) *ui.Element {
	return choices(ui.DropdownMenuAnchor(id, trigger, state, items))
}

// Menu supplies a text trigger for a nested dropdown menu.
func Menu(id, label string, state *ui.MenuState, items []ui.MenuItem) *ui.Element {
	return DropdownMenu(id, Button(id+"/trigger", label, nil), state, items)
}

// ContextMenu preserves the anchor's primary action and accepts secondary
// clicks and Shift+F10.
func ContextMenu(id string, anchor *ui.Element, state *ui.ContextMenuState, items []ui.MenuItem) *ui.Element {
	return choices(ui.ContextMenu(id, anchor, state, items))
}

// Command is an inline searchable list. For a modal palette, pass it to
// Dialog and request AutoFocus(id+"/query") on the dialog.
func Command(id string, state *ui.CommandState, items []ui.CommandItem) *ui.Element {
	return ui.Command(id, state, items).Gap(10).AnimateSurface(true).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			if a.Kind == ui.InputKind {
				// The built-in command editor already paints its keyboard ring.
				a.Focused, a.FocusWithin = false, false
				a.Radius = a.Bounds.H / 2
			}
			return paintSuggestion(p, a)
		}, true)
}

// Toast renders one inline notification with an application-owned dismiss
// action. Use Toaster and its ToastManager for automatic timeout and pause.
func Toast(id string, options ui.ToastOptions, dismiss func()) *ui.Element {
	var actions []*ui.Element
	if options.ActionLabel != "" {
		actions = append(actions, Button(id+"/action", options.ActionLabel, options.Action).
			Height(34).CornerRadius(17).ButtonPadding(14).Disabled(options.Action == nil))
	}
	actions = append(actions, dismissButton(id+"/dismiss", "Dismiss", dismiss).Variant(ui.Ghost))
	role := "status"
	if options.Error {
		role = "alert"
	}
	return ui.Item(id, options.Title, options.Description, actions...).Role(role).CornerRadius(22).AnimateSurface(true).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingTop: 10, PaddingBottom: 10, PaddingLeft: 20, PaddingRight: 12}).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			if a.Kind == ui.CardKind {
				a.Kind = ui.PopupKind
			}
			return paint(p, a)
		}, true)
}
