package liquidclass

import (
	"fmt"
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// Select retains the virtualized option list, typeahead and enabled-row focus.
func Select(id, label string, state *ui.SelectState, options []ui.Option, onChange ...func(string)) *ui.Element {
	return selectFrame(id, ui.Select(id, label, state, options, onChange...))
}

func selectFrame(id string, control *ui.Element) *ui.Element {
	return control.FocusTarget(id+"/trigger").FocusRing(false).Height(46).CornerRadius(23).
		OverlayLayout(ui.OverlayLayout{Align: ui.BoxCenter, Gap: 7}).
		BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter}).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			if a.Kind == ui.ColumnKind {
				a.Kind, a.Fill = ui.InputKind, p.Theme().Surface
				return paint(p, a)
			}
			if a.Kind == ui.ButtonKind && a.Variant == ui.Outline {
				// The native trigger already draws its text and disclosure mark.
				return true
			}
			return paintSuggestion(p, a)
		}, true).AnimateSurface(true)
}

// Keep the list on one pane. A flat highlight doesn't cast overlapping
// shadows into neighboring rows or get cut off by the scroll viewport.
func paintSuggestion(p *ui.Painter, a ui.SurfaceAppearance) bool {
	if a.Kind == ui.PopupKind {
		a.Radius = 23
	}
	if a.Kind == ui.ButtonKind && a.Variant == ui.Ghost {
		if !a.Disabled && (a.Selected || a.Focused || a.Hovered || a.Pressed || a.Expanded) {
			fill := alpha(p.Theme().Text, 22)
			if a.Selected || a.Pressed {
				fill = alpha(p.Theme().Selection, 198)
			}
			if a.Fill == p.Theme().Accent {
				fill = a.Fill
			}
			p.Fill(a.Bounds, fill, 17)
		}
		return true
	}
	return paint(p, a)
}

// Combobox keeps the text editor active during filtering. The trailing button
// also lets pointer users inspect suggestions before typing.
func Combobox(id, label string, state *ui.ComboboxState, options []ui.Option, change func(string)) *ui.Element {
	if state == nil {
		panic("liquidclass: missing combobox state")
	}
	if state.Query == nil {
		for _, option := range options {
			if option.ID == state.Value {
				state.Query = ui.NewTextBuffer(option.Label)
				break
			}
		}
	}
	field := ui.Combobox(id+"/field", label, state, options, change).Grow(1).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			if a.Kind == ui.InputKind {
				// The entire row shares a single, uninterrupted entry surface.
				return true
			}
			return paintSuggestion(p, a)
		}, true).AnimateSurface(true)
	chevron := lucide.ChevronDown()
	if state.Open {
		chevron = lucide.Must("chevron-up")
	}
	toggle := Frost(ui.IconButton(id+"/toggle", "Toggle suggestions", chevron, func() {
		state.Open = !state.Open
	}).Expanded(state.Open).Variant(ui.Ghost).CornerRadius(18))
	return ui.Row(id, field, toggle).Height(46).Gap(0).CornerRadius(23).
		OverlayLayout(ui.OverlayLayout{Align: ui.BoxCenter, Gap: 7}).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 4, PaddingRight: 6, AlignItems: ui.BoxCenter}).
		FocusTarget(id+"/field/input").FocusRing(false).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		a.Kind, a.Fill = ui.InputKind, p.Theme().Surface
		return paint(p, a)
	}, false)
}

// DatePicker reuses the calendar's keyboard navigation, including PageUp,
// PageDown and Shift for years. The caller chooses the initial visible month.
func DatePicker(id, label string, state *ui.DatePickerState, options ui.CalendarOptions) *ui.Element {
	if state == nil || state.Calendar == nil {
		panic("liquidclass: missing calendar state")
	}
	calendar := state.Calendar
	value := "Choose date"
	if state.HasValue {
		day := calendar.Value
		value = fmt.Sprintf("%02d/%02d/%04d", day.Month, day.Day, day.Year)
		if options.Mode == ui.DateRange {
			value = calendar.Start.String()
			if calendar.End.Valid() {
				value += " – " + calendar.End.String()
			}
		}
	}
	trigger := pickerTrigger(id, label, value, state.Open, func() { state.Open = !state.Open },
		ui.Label(id+"/value", value).Grow(1),
		ui.Icon(id+"/icon", "", lucide.Must("calendar"), ui.IconOptions{Size: 18})).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 16, PaddingRight: 16, AlignItems: ui.BoxCenter}).
		Role("combobox").
		OnKey(func(e ui.KeyEvent) bool {
			if e.Key == "Down" || e.Key == "Up" {
				state.Open = true
				return true
			}
			return false
		})
	changed := options.OnChange
	options.OnChange = func(day ui.Date) {
		state.HasValue = true
		if options.Mode == ui.SingleDate || options.Mode == ui.DateRange && calendar.End.Valid() {
			state.Open = false
		}
		if changed != nil {
			changed(day)
		}
	}
	grid := ui.Calendar(id+"/calendar", calendar, options).Padding(16).Gap(5).
		WithSurfacePainter(paintCalendarPanel, true)
	popup := ui.Popover(id+"/popup", trigger.ID(), state.Open, func() { state.Open = false }, grid).
		Width(280).Padding(0).CornerRadius(23).Label(label).
		OverlayLayout(ui.OverlayLayout{Align: ui.BoxCenter, Gap: 7}).
		AutoFocus(id + "/calendar/date/" + calendar.Cursor.String())
	return Frost(ui.Column(id, trigger, popup).Gap(0).FocusTarget(trigger.ID()))
}

// ColorPicker presents an anchored HSV panel, hue and opacity sliders,
// editable RGB(A) hex values and swatches. Changes are live.
func ColorPicker(id, label string, state *ui.ColorPickerState, options ui.ColorPickerOptions) *ui.Element {
	if state == nil {
		panic("liquidclass: missing color state")
	}
	c := state.Value
	value := fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
	if c.A != 255 {
		value += fmt.Sprintf("%02X", c.A)
	}
	swatch := ui.Canvas(id+"/swatch", "", func(p *ui.Painter, chip ui.Rect) {
		if c.A != 255 {
			p.ShadeRounded(chip, 16, func(u, v, _ float64) color.NRGBA {
				if (int(6*u)+int(6*v))%2 == 0 {
					return p.Theme().Surface
				}
				return p.Theme().Border
			})
		}
		p.Fill(chip, c, 16)
	}).Width(32).Height(32).Role("presentation")
	trigger := pickerTrigger(id, label, value, state.Open, func() { state.Open = !state.Open },
		swatch, ui.Label(id+"/value", value).Grow(1)).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 7, PaddingRight: 10, AlignItems: ui.BoxCenter})
	panel := ui.ColorPicker(id+"/picker", label, state, options).Gap(6).WithSurfacePainter(paintPalette, true)
	popup := ui.Popover(id+"/popup", trigger.ID(), state.Open, func() { state.Open = false }, panel).
		Padding(16).Width(292).CornerRadius(23).Label(label).
		OverlayLayout(ui.OverlayLayout{Align: ui.BoxCenter, Gap: 7}).AutoFocus(id + "/picker/square")
	return Frost(ui.Column(id, trigger, popup).Gap(0).FocusTarget(trigger.ID()))
}

func pickerTrigger(id, label, value string, open bool, toggle func(), children ...*ui.Element) *ui.Element {
	return ui.Row(id+"/trigger", children...).OnActivate(toggle).Role("button").Label(label).
		Description(value).Expanded(open).Cursor("pointer").Height(46).CornerRadius(23).Gap(9).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			a.Kind, a.Variant = ui.ButtonKind, ui.Outline
			return paint(p, a)
		}, false)
}

// A calendar in a popup uses the popup's material, avoiding a second blur pass.
func paintCalendarPanel(p *ui.Painter, a ui.SurfaceAppearance) bool {
	if a.Kind == ui.CardKind {
		return true
	}
	if a.Kind == ui.ButtonKind && a.Selected {
		a.Variant, a.Selected, a.Radius = ui.Primary, false, a.Bounds.H/2
	}
	return paint(p, a)
}

func paintPalette(p *ui.Painter, a ui.SurfaceAppearance) bool {
	// Hue and opacity already paint their own gradients and knobs.
	if a.Kind == ui.SliderKind {
		return true
	}
	if a.Kind == ui.ButtonKind && a.Variant == ui.Primary {
		// Swatches already carry a color. Keep their mounts neutral.
		a.Variant, a.Radius = ui.Outline, 8
	}
	return paint(p, a)
}
