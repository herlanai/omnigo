package liquidclass

import (
	"slices"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// DockItem supplies an accessible label even though only the icon is visible.
type DockItem struct {
	ID, Label string
	Icon      ui.IconSource
	Disabled  bool
}

type choiceStyle uint8

const (
	tabChoices choiceStyle = iota
	segmentChoices
	radioChoices
	dockChoices
	iconChoices
)

// choiceRow keeps one Tab stop and moves focus and selection together.
// Snapshot the options before installing callbacks on the mounted children.
func choiceRow(id, label, value string, options []ui.Option, icons []ui.IconSource, style choiceStyle, change func(string)) *ui.Element {
	options = slices.Clone(options)
	seen := make(map[string]bool, len(options))
	cells := make([]*ui.Element, len(options))
	for i, item := range options {
		if item.ID == "" || seen[item.ID] {
			panic("liquidclass: empty or duplicate choice ID")
		}
		seen[item.ID] = true
		selectItem := func() {
			if change != nil {
				change(item.ID)
			}
		}
		selected := item.ID == value
		key := id + "/" + item.ID
		var b *ui.Element
		switch {
		case style == radioChoices:
			b = Radio(key, item.Label, selected, selectItem)
		case icons != nil:
			size, w, h := 23., 57., 50.
			if style == iconChoices {
				size, w, h = 21, 44, 44
			}
			b = ui.IconButton(key, item.Label, icons[i], selectItem).ButtonIcon(icons[i], size, 0).Variant(ui.Ghost).Width(w).Height(h).CornerRadius(h / 2).Role("tab")
		default:
			h := 38.
			if style == segmentChoices {
				h = 40
			}
			b = ui.Button(key, item.Label, selectItem).ButtonPadding(16).Variant(ui.Ghost).Height(h).CornerRadius(h / 2).Role("tab").Grow(1)
			if selected {
				b.FontWeight(600)
			}
		}
		cells[i] = b.FocusGroup(id, selected).Disabled(item.Disabled).OnKey(func(ev ui.KeyEvent) bool {
			index, delta := i, 1
			switch ev.Key {
			case "End":
				index, delta = 0, -1
			case "Home":
				index = -1
			case "Up":
				delta = -1
			case "Down":
			case "Left", "Right":
				if (ev.Key == "Left") != ev.RTL {
					delta = -1
				}
			default:
				return false
			}
			for range options {
				index = (index + delta + len(options)) % len(options)
				target := options[index]
				if target.Disabled {
					continue
				}
				if ev.RequestFocus != nil {
					ev.RequestFocus(id + "/" + target.ID)
				}
				if target.ID != value && change != nil {
					change(target.ID)
				}
				break
			}
			return true
		})
	}
	row := ui.Row(id, cells...).Label(label)
	if style == radioChoices {
		return row.Gap(14).Role("radiogroup")
	}
	if style == iconChoices {
		return strip(row.Role("tablist"), false)
	}
	return strip(row.Role("tablist"), true).Gap(0)
}

func RadioGroup(id, label, value string, options []ui.Option, change func(string)) *ui.Element {
	return choiceRow(id, label, value, options, nil, radioChoices, change)
}
func SegmentedControl(id, label, value string, options []ui.Option, change func(string)) *ui.Element {
	return choiceRow(id, label, value, options, nil, segmentChoices, change)
}
func Dock(id, label, value string, items []DockItem, change func(string)) *ui.Element {
	return iconRow(id, label, value, items, dockChoices, change)
}

// IconButtonGroup places mutually exclusive icon actions on one capsule.
func IconButtonGroup(id, label, value string, items []DockItem, change func(string)) *ui.Element {
	return iconRow(id, label, value, items, iconChoices, change)
}
func iconRow(id, label, value string, items []DockItem, style choiceStyle, change func(string)) *ui.Element {
	options := make([]ui.Option, len(items))
	icons := make([]ui.IconSource, len(items))
	for i, v := range items {
		options[i] = ui.Option{ID: v.ID, Label: v.Label, Disabled: v.Disabled}
		icons[i] = v.Icon
	}
	return choiceRow(id, label, value, options, icons, style, change)
}

// Tabs is a tab strip. Pass a selected panel to mount it under the strip,
// keeping persistent state (such as a TextBuffer) in the window factory.
func Tabs(id, label, value string, options []ui.Option, change func(string), panel ...*ui.Element) *ui.Element {
	if len(panel) == 0 {
		return choiceRow(id, label, value, options, nil, tabChoices, change)
	}
	return ui.Column(id, choiceRow(id+"/tabs", label, value, options, nil, tabChoices, change),
		ui.Column(id+"/panel", panel...).Role("tabpanel").SurfaceTransition(value)).Gap(12)
}
func TabBar(id, value string, items []ui.NavigationItem) *ui.Element {
	return strip(ui.NavigationMenu(id, value, items), true)
}
func ToggleGroup(id, label string, selected map[string]bool, options []ui.Option, change func(string, bool)) *ui.Element {
	return strip(ui.ToggleGroup(id, label, selected, options, change), false)
}
func ButtonGroup(id, label string, items []ui.ToolbarItem, vertical bool) *ui.Element {
	return strip(ui.UniformToolbar(id, label, items, vertical), false)
}
func Toolbar(id, label string, items []ui.ToolbarItem) *ui.Element {
	return strip(ui.Toolbar(id, label, items), false)
}
func Sidebar(id, value string, items []ui.NavigationItem) *ui.Element {
	return strip(ui.Sidebar(id, value, items), false).Padding(10).Gap(5)
}

// The indicator belongs to the group so an interrupted transition can cross
// the boundary between buttons without being clipped by either button.
func strip(root *ui.Element, sliding bool) *ui.Element {
	return root.Gap(2).Padding(5).AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r, t := a.Bounds, p.Theme()
		if a.Kind == ui.ButtonKind {
			if !sliding && (a.Checked || a.Selected) {
				finish{radius: r.H / 2, shadow: 2, fill: milk(t)}.draw(p, r)
			} else if a.Pressed || a.Hovered && !a.Selected {
				p.Fill(r, alpha(t.Text, 19), r.H/2)
			}
			return true
		}
		if a.Fill.A != 0 {
			return true
		} // baseui also emits an opaque tablist track.
		radius := r.H / 2
		if a.Kind == ui.ColumnKind {
			radius = 22
		}
		finish{radius: radius, fill: milk(t), shadow: 4}.draw(p, r)
		if indicator := a.Indicator; sliding && indicator.W > 0 {
			c := alpha(rgb(0xffffff), 203)
			if darkTheme(t) {
				c = alpha(rgb(0x464646), 203)
			}
			if a.Disabled {
				c.A /= 2
			}
			finish{radius: indicator.H / 2, fill: c, shadow: 3, indicator: true}.draw(p, indicator)
		}
		return true
	}, true)
}
