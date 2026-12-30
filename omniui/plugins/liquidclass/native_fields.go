package liquidclass

import (
	"strconv"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Calendar shares the selected-day treatment of DatePicker, with its own
// frosted backing when mounted outside an anchored panel.
func Calendar(id string, state *ui.CalendarState, options ui.CalendarOptions) *ui.Element {
	return ui.Calendar(id, state, options).CornerRadius(22).Gap(5).
		AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if a.Kind == ui.CardKind {
			return paint(p, a)
		}
		return paintCalendarPanel(p, a)
	}, true)
}

// DateInput retains the supplied time and location when changing calendar days.
func DateInput(id, label string, state *ui.DateInputState, options ui.DateInputOptions) *ui.Element {
	return ui.DateInput(id, label, state, options).FocusTarget(id+"/trigger").
		AnimateSurface(true).WithSurfacePainter(paintCalendarPanel, true)
}

// ColorWell uses a compact trigger and the same live HSV controls as ColorPicker.
func ColorWell(id, label string, state *ui.ColorPickerState, options ui.ColorPickerOptions) *ui.Element {
	return ui.ColorWell(id, label, state, options).FocusTarget(id+"/trigger").
		AnimateSurface(true).WithSurfacePainter(paintPalette, true)
}

// NativeSelect delegates the menu to the host when possible. Both the
// trigger and the fallback Go list use the Frosted finish.
func NativeSelect(id, label string, state *ui.SelectState, options []ui.Option, onChange ...func(string)) *ui.Element {
	return selectFrame(id, ui.NativeSelect(id, label, state, options, onChange...))
}

// DecimalInput retains exact decimal strings through edits and stepping.
func DecimalInput(id, label string, state *ui.DecimalInputState, options ui.DecimalInputOptions) *ui.Element {
	return numericEntry(id, label, ui.DecimalInputParts(id, label, state, options), 15)
}

func EditableText(id, label string, state *ui.EditableTextState, onChange func(string)) *ui.Element {
	editor := ui.EditableText(id, label, state, onChange)
	if !state.Editing {
		return Frost(editor.Height(42).CornerRadius(21).Variant(ui.Outline))
	}
	return Frost(editor.Gap(8).FocusTarget(id + "/input"))
}

// CheckboxGroup places the tri-state selector and options on a shared panel.
func CheckboxGroup(id, label string, selected map[string]bool, options []ui.Option, onChange func(map[string]bool)) *ui.Element {
	return ui.CheckboxGroup(id, label, selected, options, onChange).Gap(2).Padding(14).CornerRadius(20).
		AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if a.Kind == ui.ColumnKind {
			a.Kind, a.Fill = ui.CardKind, p.Theme().Surface
		}
		return paint(p, a)
	}, true)
}

func Form(id string, children ...*ui.Element) *ui.Element {
	return Frost(ui.Form(id, children...).Gap(18))
}

// InputGroup preserves tall text areas. Only the cloned input has its
// horizontal text inset reset, since the glass shell supplies that padding.
func InputGroup(id string, prefix, input, suffix *ui.Element) *ui.Element {
	if input == nil {
		panic("liquidclass: missing grouped input")
	}
	entry := *input
	return Frost(ui.InputGroup(id, prefix, entry.InputTextInset(0), suffix).
		MinHeight(46).Gap(9).CornerRadius(23).FocusTarget(input.ID()).FocusRing(false).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 16, PaddingRight: 16, AlignItems: ui.BoxCenter}))
}

// InputOTP keeps the compact 40-DIP cells of baseui. PinInput uses the
// taller, dotted slots of the Liquid UI Kit reference.
func InputOTP(id, label string, buffer *ui.TextBuffer, length int) *ui.Element {
	return digitCells(id, label, buffer, length, 11).FontSize(17)
}

func KbdGroup(id string, keys ...string) *ui.Element {
	caps := make([]*ui.Element, len(keys))
	for i, key := range keys {
		caps[i] = Kbd(id+"/"+strconv.Itoa(i), key)
	}
	return ui.Row(id, caps...).Gap(6).Role("group").Label(strings.Join(keys, " + "))
}

func Meter(id, label string, value, low, high float64) *ui.Element {
	return Frost(ui.Meter(id, label, value, low, high).Height(8))
}

func ShortcutRecorder(id, label string, state *ui.ShortcutRecorderState) *ui.Element {
	group := ui.ShortcutRecorder(id, label, state).Gap(6).FocusTarget(id)
	return group.AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if a.Kind == ui.ButtonKind {
			a.Radius = 12
			if a.Focused && !a.Invalid {
				a.Selected = true
			}
		}
		return paint(p, a)
	}, true)
}

// SplitButton keeps both action targets on one pane. The menu remains
// anchored to the complete trigger and can open while the action is disabled.
func SplitButton(id, label string, action func(), state *ui.MenuState, items []ui.MenuItem, options ...ui.SplitButtonOptions) *ui.Element {
	control := ui.SplitButton(id, label, action, state, items, options...)
	variant := ui.Outline
	if len(options) != 0 {
		variant = options[0].Variant
	}
	return control.AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		switch a.Kind {
		case ui.RowKind:
			a.Kind, a.Radius, a.Variant = ui.ButtonKind, a.Bounds.H/2, variant
			return paint(p, a)
		case ui.ButtonKind:
			if a.Variant == ui.Ghost {
				return paintSuggestion(p, a)
			}
			r, ink := a.Bounds, p.Theme().Text
			if variant == ui.Primary {
				ink = p.Theme().AccentText
			}
			if a.Hovered || a.Pressed || a.Expanded {
				p.Fill(r, alpha(ink, 24), r.H/2)
			}
			if a.Disclosure {
				p.Line(r.X, r.Y+8, r.X, r.Y+r.H-8, 1, alpha(ink, 48))
			}
			return true
		}
		return paintSuggestion(p, a)
	}, true)
}
