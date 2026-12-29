package ceraui

import (
	"image"
	"strconv"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

// Dialog is a modal focus scope. Keep open in application state; Escape,
// clicking the backdrop and activating the close button all invoke close.
// AutoFocus on the returned element selects a preferred initial control.
func (t Theme) Dialog(id, title string, open bool, close func(), children ...*ui.Element) *ui.Element {
	header := ui.Row(id+"/header",
		ui.Heading(id+"/title", title, 3).TextColor(t.Palette().Ink).Grow(1),
		t.Button(id+"/close", "×", close, ButtonOptions{Size: Small}).FontSize(20).Width(34).Label("Close").Disabled(close == nil),
	).Gap(12).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	body := append([]*ui.Element{header}, children...)
	return t.popupSurface(ui.Modal(id, title, open, close, body...).Backdrop(rgba(0x00000077)).BackdropFilter(blurBackdrop).Padding(24).Gap(18).Width(420))
}

// Three sliding boxes approximate a four-DIP Gaussian. Scale the kernel in
// sample space as well as the image so large windows keep the same softness.
func blurBackdrop(p *ui.Painter, r ui.Rect) {
	p.FilterBackdrop(r, func(pixels *image.NRGBA, step int) *image.NRGBA {
		radius := 4 / step
		return optics.BlurPasses(pixels, radius-1, radius-1, radius)
	})
}

func (t Theme) popupSurface(e *ui.Element) *ui.Element {
	return e.CornerRadius(26).AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		t.drawMaterial(p, a.Bounds, floating, a.Radius, a.Arrival, 1)
		return true
	}, false)
}

// Sheet attaches a dialog to the right or left edge with a 10 DIP margin.
func (t Theme) Sheet(id, title string, open bool, side ui.Side, close func(), children ...*ui.Element) *ui.Element {
	return t.Dialog(id, title, open, close, children...).OverlayLayout(ui.OverlayLayout{Sheet: true, Side: side, Inset: 10})
}

// Drawer is a centered bottom panel with a maximum width of 640 DIP.
func (t Theme) Drawer(id, title string, open bool, close func(), children ...*ui.Element) *ui.Element {
	return t.Sheet(id, title, open, ui.Bottom, close, children...).Width(640)
}

// Popover attaches to an existing anchor ID. Override alignment and gap with
// OverlayLayout. Its contents can dismiss the panel via the same close action.
func (t Theme) Popover(id, anchor string, open bool, close func(), children ...*ui.Element) *ui.Element {
	return t.popupSurface(ui.Popover(id, anchor, open, close, children...).
		Width(0).Padding(16).BoxLayout(ui.BoxLayout{MinWidth: 170}).
		OverlayLayout(ui.OverlayLayout{Align: ui.BoxCenter, Gap: 8}))
}

// Tooltip is passive, opens on pointer entry or keyboard focus and can be
// dismissed with Escape without moving focus away from the anchor.
func (t Theme) Tooltip(id, anchor, text string) *ui.Element {
	return ui.Tooltip(id, anchor, text).Placement(ui.Above).HoverDelay(0, 0).CornerRadius(12).
		OverlayLayout(ui.OverlayLayout{Align: ui.BoxCenter, Gap: 8}).BoxLayout(displayInsets(6, 12)).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			p.RaisedShadow(a.Bounds, 12, 8, 4, 36)
			p.Fill(a.Bounds, t.Palette().Ink, 12)
			return true
		}, false)
}

// Toast binds a Cera viewport to baseui's host-clock-driven notifications.
// Call manager.Add on an event, not on each view build. Duration zero is
// persistent. Countdown pauses during hover, focus and window deactivation.
func (t Theme) Toast(id string, manager *ui.ToastManager) *ui.Element {
	return ui.NotificationViewport(id, manager, func(cards []*ui.Element) []*ui.Element {
		for _, card := range cards {
			t.style(card.BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingTop: 10, PaddingRight: 12, PaddingBottom: 10, PaddingLeft: 20}))
		}
		return cards
	}).Gap(12).WithSurfacePainter(func(*ui.Painter, ui.SurfaceAppearance) bool { return true }, false)
}

// Action is a selectable item in a dropdown or command palette. ID is a
// stable optional key. If omitted the original position is used.
type Action struct {
	ID, Label string
	Icon      ui.IconSource
	Disabled  bool
	OnSelect  func()
}

func actionID(a Action, i int) string {
	if a.ID != "" {
		return a.ID
	}
	return strconv.Itoa(i)
}

func (t Theme) actionRow(id string, a Action, selected bool, choose func()) *ui.Element {
	ink := t.Palette().Ink
	var children []*ui.Element
	if a.Icon != nil {
		children = append(children, ui.Icon(id+"/icon", "", a.Icon, ui.IconOptions{Size: 16, Color: ink}))
	}
	children = append(children, ui.Label(id+"/label", a.Label).TextColor(ink).Height(20))
	layout := displayInsets(10, 14)
	layout.Justify = ui.BoxStart
	return ui.ActionRow(id, a.Label, choose, children...).Disabled(a.Disabled).Gap(10).BoxLayout(layout).
		WithSurfacePainter(func(p *ui.Painter, ap ui.SurfaceAppearance) bool {
			if !ap.Disabled && (ap.Hovered || ap.Focused || selected) {
				t.paint(p, ap.Bounds, tinyInset, 16)
			}
			return true
		}, false)
}

type DropdownState struct {
	Open   bool
	scroll ui.ScrollState
}

// DropdownMenu includes its trigger. Arrow keys open and navigate the menu.
// Disabled actions are visible but cannot receive focus or be chosen.
func (t Theme) DropdownMenu(id, trigger string, state *DropdownState, items []Action) *ui.Element {
	items = append([]Action(nil), items...)
	rowID := func(i int) string { return id + "/item/" + actionID(items[i], i) }
	navigate := func(ev ui.KeyEvent, start int) bool {
		step := 1
		switch ev.Key {
		case "Down", "Right":
		case "Up", "Left":
			step = -1
		case "Home":
			start = -1
		case "End":
			start, step = 0, -1
		default:
			return false
		}
		for n := 1; n <= len(items); n++ {
			i := (start + len(items) + step*n) % len(items)
			if !items[i].Disabled {
				if ev.RequestFocus != nil {
					ev.RequestFocus(rowID(i))
				}
				return true
			}
		}
		return true
	}
	closeMenu := func() { state.Open = false }
	anchor := t.Button(id+"/trigger", trigger, func() { state.Open = !state.Open }).
		Expanded(state.Open).OnKey(func(ev ui.KeyEvent) bool {
		switch ev.Key {
		case "Down":
			state.Open = true
			return navigate(ev, -1)
		case "Up":
			state.Open = true
			return navigate(ev, 0)
		}
		return false
	})
	var rows []*ui.Element
	first := ""
	for i, a := range items {
		choose := func() {
			if !state.Open || a.Disabled {
				return
			}
			closeMenu()
			if a.OnSelect != nil {
				a.OnSelect()
			}
		}
		row := t.actionRow(rowID(i), a, false, choose).Role("menuitem").CaptureTab(true).OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == "Tab" {
				closeMenu()
				return true
			}
			return navigate(ev, i)
		})
		if first == "" && !a.Disabled {
			first = row.ID()
		}
		rows = append(rows, row)
	}
	if len(rows) > 7 {
		rows = []*ui.Element{ui.ScrollArea(id+"/list", &state.scroll, rows...).Height(280).Gap(0).OverlayScrollbars(true).AutoHideScrollbars(true)}
	}
	popup := t.Popover(id+"/popup", anchor.ID(), state.Open, closeMenu, rows...).Role("menu").Label(trigger).
		Gap(0).Padding(6).AutoFocus(first)
	return ui.Row(id, anchor, popup)
}

type CommandState struct {
	Open   bool
	Query  *ui.TextBuffer
	index  int
	scroll ui.ScrollState
}

type CommandOptions struct{ Placeholder, Empty string }

// commandMatches groups exact bilingual names, then prefixes, then other
// substrings. Source order is preserved inside each group.
func commandMatches(items []Action, query string) []int {
	query = strings.ToLower(strings.TrimSpace(query))
	var ranks [3][]int
	for i, a := range items {
		label := strings.ToLower(a.Label)
		if a.Disabled || !strings.Contains(label, query) {
			continue
		}
		rank := 2
		for _, name := range strings.Split(label, " · ") {
			if name == query {
				rank = 0
				break
			}
			if strings.HasPrefix(name, query) {
				rank = 1
			}
		}
		ranks[rank] = append(ranks[rank], i)
	}
	return append(append(ranks[0], ranks[1]...), ranks[2]...)
}

// Command presents a searchable modal. The caller owns the trigger and sets
// state.Open. Selection clears the query. Escape leaves it for the next open.
func (t Theme) Command(id, title string, state *CommandState, items []Action, opts ...CommandOptions) *ui.Element {
	o := CommandOptions{}
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.Placeholder == "" {
		o.Placeholder = "Search…"
	}
	if o.Empty == "" {
		o.Empty = "No results"
	}
	if state.Query == nil {
		state.Query = ui.NewTextBuffer("")
	}
	items = append([]Action(nil), items...)
	hits := commandMatches(items, state.Query.String())
	active := min(max(0, state.index), len(hits)-1)
	closeCommand := func() { state.Open = false }
	reset := func(string) { state.index = 0; state.scroll.Y = 0 }
	choose := func(i int) {
		if !state.Open || i < 0 || i >= len(hits) || state.Query.Composition() != "" {
			return
		}
		closeCommand()
		state.Query.Set("")
		reset("")
		if fn := items[hits[i]].OnSelect; fn != nil {
			fn()
		}
	}
	navigate := func(ev ui.KeyEvent) bool {
		if len(hits) == 0 || state.Query.Composition() != "" {
			return false
		}
		switch ev.Key {
		case "Down":
			state.index = (active + 1) % len(hits)
		case "Up":
			state.index = (active + len(hits) - 1) % len(hits)
		case "Enter":
			if !ev.Repeat {
				choose(active)
			}
		default:
			return false
		}
		return true
	}
	query := t.SearchInput(id+"/search", o.Placeholder, state.Query, InputOptions{Placeholder: o.Placeholder, OnChange: reset, OnKey: navigate}).Width(0)
	matches := ui.Text(id+"/empty", o.Empty).Role("status")
	if len(hits) > 0 {
		rows := make([]*ui.Element, len(hits))
		for i, source := range hits {
			a := items[source]
			rowID := id + "/item/" + actionID(a, source)
			rows[i] = t.actionRow(rowID, a, i == active, func() { choose(i) }).Role("option").FocusGroup(id+"/choices", i == active).
				OnHover(func(ev ui.PointerEvent, _ ui.Rect) {
					if ev.Kind == "move" {
						state.index = i
					}
				}).
				OnKey(func(ev ui.KeyEvent) bool {
					if ev.Key != "Down" && ev.Key != "Up" {
						return false
					}
					by := 1
					if ev.Key == "Up" {
						by = -1
					}
					next := (i + len(hits) + by) % len(hits)
					state.index = next
					if ev.RequestFocus != nil {
						ev.RequestFocus(rows[next].ID())
					}
					return true
				})
		}
		matches = ui.ScrollArea(id+"/results", &state.scroll, rows...).Role("listbox").Label(o.Placeholder).
			Gap(0).Height(min(280, 40*float64(len(hits)))).OverlayScrollbars(true).AutoHideScrollbars(true).RevealChild(rows[active].ID())
	}
	return t.Dialog(id, title, state.Open, closeCommand, query, matches).AutoFocus(id + "/search/input")
}
