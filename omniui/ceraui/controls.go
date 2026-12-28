package ceraui

import (
	"fmt"
	"math"
	"slices"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon"
)

// Choice.Value is the stable identity used for focus and change callbacks.
type Choice struct {
	Value, Label string
	Disabled     bool
	Icon         ui.IconSource // optional icon-only segment, with Label as the accessible name
}
type Size uint8

const (
	Medium Size = iota
	Small
	Large
)

type ButtonVariant uint8

const (
	Default ButtonVariant = iota
	Primary
	Danger
	Ghost
)

type ButtonOptions struct {
	Icon              ui.IconSource
	Variant           ButtonVariant
	Size              Size
	Loading, Selected bool
}

func buttonOption(opts []ButtonOptions) ButtonOptions {
	if len(opts) > 0 {
		return opts[0]
	}
	return ButtonOptions{}
}

func (t Theme) button(e *ui.Element, o ButtonOptions, icon bool) *ui.Element {
	height, font, pad := 42., 14., 18.9
	switch o.Size {
	case Small:
		height, font, pad = 34, 13, 13.65
	case Large:
		height, font, pad = 50, 16, 22.4
	}
	e.Height(height).FontSize(font).FontWeight(500).ButtonPadding(pad).AnimateSurface(true).Variant(ui.Outline)
	if icon {
		e.Width(height)
	}
	c := t.Palette()
	ink := c.Ink
	if o.Selected {
		ink = c.AccentInk
	}
	switch o.Variant {
	case Primary:
		ink = c.OnAccent
		e.FontWeight(600)
	case Danger:
		ink = c.Error
	case Ghost:
		e.Variant(ui.Ghost)
	}
	e.TextColor(ink)
	if !icon && !o.Loading && o.Icon != nil {
		e.ButtonIcon(o.Icon, font+2, font*.5)
	}
	if o.Loading {
		e.Disabled(true).Animate(true).Description("Loading")
		e.ButtonPadding(pad + 10).PaintSurface(func(p *ui.Painter, r ui.Rect) {
			x, y := r.X+pad/2+2, r.Y+r.H/2
			if icon {
				x = r.X + r.W/2
			}
			start := 0.
			if !p.Theme().ReduceMotion {
				start = float64(p.Now()%time.Second) / float64(time.Second) * math.Pi * 2
			}
			for i := range 24 {
				a := start + float64(i)*math.Pi/16
				p.Line(x+6*math.Cos(a), y+6*math.Sin(a), x+6*math.Cos(a+math.Pi/16), y+6*math.Sin(a+math.Pi/16), 1.7, ink)
			}
		})
	}
	return e.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		down := a.Pressed || o.Selected || a.Selected
		m := t.finish(keycap)
		if down {
			m = socket
		}
		switch o.Variant {
		case Primary:
			m = actionFill
			if down || t.Finish == Inset {
				m = actionDown
			} else if t.Finish == Flat {
				m = actionFlat
			}
		case Ghost:
			if !down {
				if a.Hovered {
					p.Fill(a.Bounds, c.Recess, a.Bounds.H/2)
				}
				return true
			}
		}
		r := a.Bounds
		if a.Pressure > 0 {
			shrink := min(1, a.Pressure) * .0125
			r.X += r.W * shrink
			r.Y += r.H*shrink + min(1, a.Pressure)
			r.W *= 1 - 2*shrink
			r.H *= 1 - 2*shrink
		}
		opacity, brightness := 1., 1.
		if a.Disabled {
			opacity = .52
		} else if a.Hovered && !down {
			brightness = 1.035
		}
		t.drawMaterial(p, r, m, -1, opacity, brightness)
		return true
	}, false)
}
func (t Theme) Button(id, label string, action func(), opts ...ButtonOptions) *ui.Element {
	return t.button(ui.Button(id, label, action), buttonOption(opts), false)
}
func (t Theme) IconButton(id, label string, source ui.IconSource, action func(), opts ...ButtonOptions) *ui.Element {
	o := buttonOption(opts)
	if o.Loading {
		return t.button(ui.Button(id, "", action).Label(label), o, true)
	}
	return t.button(ui.IconButton(id, label, source, action), o, true)
}
func (t Theme) Toggle(id, label string, checked bool, change func(bool), opts ...ButtonOptions) *ui.Element {
	o := buttonOption(opts)
	o.Selected = checked
	return t.button(ui.Toggle(id, label, checked, change), o, false)
}
func (t Theme) ButtonGroup(id string, children ...*ui.Element) *ui.Element {
	return t.skin(ui.Row(id, children...).Padding(5).Gap(2).Role("group").BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}), socket, -1)
}

func stepChoice(ev ui.KeyEvent, choices []Choice, i int) int {
	delta := 1
	switch ev.Key {
	case "Home":
		i = -1
	case "End":
		i = len(choices)
		delta = -1
	case "Up":
		delta = -1
	case "Down":
	case "Left", "Right":
		if (ev.Key == "Left") != ev.RTL {
			delta = -1
		}
	default:
		return -1
	}
	for range choices {
		i = (i + delta + len(choices)) % len(choices)
		if !choices[i].Disabled {
			return i
		}
	}
	return -1
}

func (t Theme) ToggleGroup(id string, items []Choice, selected []string, change func([]string)) *ui.Element {
	items = slices.Clone(items)
	selected = slices.Clone(selected)
	buttons := make([]*ui.Element, len(items))
	for i, item := range items {
		on := slices.Contains(selected, item.Value)
		e := ui.Toggle(id+"/"+item.Value, item.Label, on, func(next bool) {
			if change == nil {
				return
			}
			list := slices.Clone(selected)
			if next {
				list = append(list, item.Value)
			} else {
				list = slices.DeleteFunc(list, func(v string) bool { return v == item.Value })
			}
			change(list)
		}).FocusGroup(id, on).Variant(ui.Ghost).ButtonPadding(12.32).FontWeight(500).Height(42).Disabled(item.Disabled)
		e.OnKey(func(ev ui.KeyEvent) bool {
			n := stepChoice(ev, items, i)
			if n < 0 {
				return false
			}
			ev.RequestFocus(id + "/" + items[n].Value)
			return true
		})
		if on {
			t.skin(e, keycap, -1).TextColor(t.Palette().Ink)
		} else {
			t.skin(e, transparent, -1).TextColor(t.Palette().Muted)
		}
		buttons[i] = e
	}
	return t.ButtonGroup(id, buttons...)
}

func (t Theme) Switch(id, label string, checked bool, change func(bool), size ...Size) *ui.Element {
	w, h := 44., 25.
	if len(size) > 0 {
		switch size[0] {
		case Small:
			w, h = 37, 21
		case Large:
			w, h = 55, 31
		}
	}
	e := ui.Switch(id, label, checked, change).CheckSize(w, h).SwitchThumb(w*.44, true).Height(h).FontWeight(500).TextColor(t.Palette().Ink)
	if label == "" {
		e.Width(w)
	}
	return e.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		m := trackOff
		if a.Part == ui.SurfaceThumb {
			m = keycap
			if checked {
				m = thumbOn
			}
		} else if checked {
			m = trackOn
		}
		r := a.Bounds
		if a.Pressed && a.Part == ui.SurfaceThumb {
			r = inset(r, -.04*r.W)
		}
		opacity := 1.
		if a.Disabled {
			opacity = .52
		}
		t.drawMaterial(p, r, m, -1, opacity, 1)
		return true
	}, false)
}
func (t Theme) Checkbox(id, label string, checked bool, change func(bool), size ...Size) *ui.Element {
	d := 20.
	if len(size) > 0 {
		switch size[0] {
		case Small:
			d = 17
		case Large:
			d = 25
		}
	}
	e := ui.Checkbox(id, label, checked, change).CheckSize(d, d).Height(d).FontWeight(500).TextColor(t.Palette().Ink)
	if label == "" {
		e.Width(d)
	}
	if checked {
		return t.skin(e, actionFill, .32*d)
	}
	return t.skin(e, trackOff, .32*d)
}

// RadioGroup, Dock, Tabs and SegmentedControl share single-selection keyboard
// behavior. A disabled item is skipped by both focus and selection.
func (t Theme) selection(id string, items []Choice, value string, change func(string), kind string) *ui.Element {
	items = slices.Clone(items)
	if value == "" {
		for _, item := range items {
			if !item.Disabled {
				value = item.Value
				break
			}
		}
	}
	children := make([]*ui.Element, len(items))
	radio := kind == "radio"
	role := "radiogroup"
	if kind == "tabs" {
		role = "tablist"
	}
	for i, item := range items {
		on := item.Value == value && !item.Disabled
		childID := id + "/" + item.Value
		action := func() {
			if change != nil {
				change(item.Value)
			}
		}
		var e *ui.Element
		if radio {
			e = ui.Radio(childID, item.Label, on, action).CheckSize(22, 22).Height(22).FontWeight(500)
			m := tinyInset
			if on {
				m = keycap
			}
			t.skin(e, m, -1).TextColor(t.Palette().Ink)
		} else {
			e = ui.Button(childID, item.Label, action).Variant(ui.Ghost).Height(38).ButtonPadding(12.6).Grow(1).BoxLayout(ui.BoxLayout{FlexBasisZero: true})
			if item.Icon != nil {
				e = ui.IconButton(childID, item.Label, item.Icon, action).Variant(ui.Ghost).Height(38).Grow(1)
			}
			if kind == "dock" {
				e.Height(48).ButtonPadding(16)
			}
			if kind == "tabs" {
				e.Role("tab")
			} else {
				e.Role("radio").Checked(on)
			}
			if on {
				e.FontWeight(600).TextColor(t.Palette().Ink)
			} else {
				e.FontWeight(500).TextColor(t.Palette().Muted)
			}
			t.skin(e, transparent, -1)
		}
		children[i] = e.Disabled(item.Disabled).FocusGroup(id, on).OnKey(func(ev ui.KeyEvent) bool {
			n := stepChoice(ev, items, i)
			if n < 0 {
				return false
			}
			ev.RequestFocus(id + "/" + items[n].Value)
			if change != nil {
				change(items[n].Value)
			}
			return true
		})
	}
	row := ui.Row(id, children...).Role(role)
	if radio {
		return row.Gap(14)
	}
	return row.Gap(0).Padding(4).AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		// A tablist also has a built-in background frame.
		if a.Fill.A != 0 {
			return true
		}
		t.paint(p, a.Bounds, socket, -1)
		t.paint(p, a.Indicator, keycap, -1)
		return true
	}, false)
}
func (t Theme) SegmentedControl(id string, items []Choice, value string, change func(string)) *ui.Element {
	return t.selection(id, items, value, change, "segments")
}
func (t Theme) RadioGroup(id string, items []Choice, value string, change func(string)) *ui.Element {
	return t.selection(id, items, value, change, "radio")
}
func (t Theme) Dock(id string, items []Choice, value string, change func(string)) *ui.Element {
	return t.selection(id, items, value, change, "dock")
}

// Tabs mounts only the active panel. Store the panel's editable state outside View.
func (t Theme) Tabs(id string, items []Choice, value string, change func(string), content map[string]*ui.Element) *ui.Element {
	if value == "" {
		for _, item := range items {
			if !item.Disabled {
				value = item.Value
				break
			}
		}
	}
	list := t.selection(id+"/tabs", items, value, change, "tabs")
	if panel := content[value]; panel != nil {
		return ui.Column(id, list, ui.Column(id+"/content", panel).Role("tabpanel").SurfaceTransition(value)).Gap(12)
	}
	return ui.Column(id, list)
}

// Use a filled vector so missing font glyphs cannot hide the rating.
var ratingStar = icon.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path fill="currentColor" d="M12 1 L14.75 9 L23 9 L16.25 14 L18.8 22 L12 17 L5.2 22 L7.75 14 L1 9 L9.25 9 Z"/></svg>`))

func (t Theme) Rating(id, label string, value, maximum int, change func(int)) *ui.Element {
	if maximum < 1 || maximum > 100 {
		panic("ceraui: invalid rating maximum")
	}
	cells := make([]*ui.Element, maximum)
	choices := make([]Choice, maximum)
	for i := range cells {
		n := i + 1
		name := fmt.Sprintf("%d / %d", n, maximum)
		e := ui.Button(fmt.Sprintf("%s/%d", id, n), "", func() {
			if change != nil {
				change(n)
			}
		}).Label(name).Role("radio").Checked(n == value).FocusGroup(id, n == value).Width(23).Height(36).FontSize(26).Variant(ui.Ghost)
		cells[i] = e.OnKey(func(ev ui.KeyEvent) bool {
			j := stepChoice(ev, choices, i)
			if j < 0 {
				return false
			}
			ev.RequestFocus(cells[j].ID())
			if change != nil {
				change(j + 1)
			}
			return true
		}).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			ink := t.Palette().Line
			if n <= value {
				ink = t.Palette().Accent
			}
			if a.Disabled {
				ink = alpha(ink, .52)
			}
			d := 21.
			if a.Hovered && !a.Disabled {
				d = 23
			}
			_ = p.Icon(ratingStar, middle(a.Bounds, d, d), ink, 0)
			return true
		}, false)
	}
	e := ui.Row(id, cells...).Role("radiogroup").Label(label).Gap(2).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingTop: 4, PaddingBottom: 4, PaddingLeft: 15, PaddingRight: 15})
	return t.skin(e, keycap, -1)
}

func (t Theme) Slider(id, label string, value, low, high, step float64, change func(float64)) *ui.Element {
	if v, err := ui.Snap(value, low, high, step); err == nil {
		value = v
	}
	e := ui.Slider(id, label, value, low, high, step, change).Width(200).Height(38)
	return e.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := a.Bounds
		y := r.Y + r.H/2
		m := rail
		switch a.Part {
		case ui.SurfaceTrack:
			r.X -= 10
			r.W += 20
			r.Y = y - 3.5
			r.H = 7
		case ui.SurfaceValue:
			if r.W <= 0 {
				return true
			}
			m = progressFill
			v := r.W / max(1, p.Clip().W-20)
			if r.X <= p.Clip().X+10 {
				r.X -= 10
			} else {
				r.X += 10 - 20*v
			}
			r.W += 20 * v
			r.Y = y - 3.5
			r.H = 7
		case ui.SurfaceThumb:
			m = keycap
			d := 21.
			if a.Pressed {
				d *= 1.08
			} else if a.Hovered {
				d *= 1.06
			}
			r.X += (r.W - d) / 2
			r.Y = y - d/2
			r.W = d
			r.H = d
		}
		opacity := 1.
		if a.Disabled {
			opacity = .52
		}
		t.drawMaterial(p, r, m, -1, opacity, 1)
		return true
	}, false)
}

func (t Theme) RangeSlider(id, label string, s *ui.RangeSliderState, o ui.RangeSliderOptions) *ui.Element {
	return ui.RangeSlider(id, label, s, o).Width(200).Height(38).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		y := r.Y + r.H/2
		t.paint(p, ui.Rect{X: r.X, Y: y - 3.5, W: r.W, H: 7}, rail, -1)
		lo, hi := (s.Low-o.Min)/(o.Max-o.Min), (s.High-o.Min)/(o.Max-o.Min)
		t.paint(p, ui.Rect{X: r.X + lo*r.W, Y: y - 3.5, W: (hi - lo) * r.W, H: 7}, progressFill, -1)
		for _, v := range []float64{lo, hi} {
			t.paint(p, ui.Rect{X: r.X + v*max(0, r.W-21), Y: y - 10.5, W: 21, H: 21}, keycap, -1)
		}
	})
}
