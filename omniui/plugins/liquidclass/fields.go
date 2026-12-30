package liquidclass

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// Input keeps the text buffer and native IME geometry on the same element.
func Input(id, label string, text *ui.TextBuffer) *ui.Element {
	return Frost(ui.Input(id, label, text).Height(46).FontWeight(500).InputTextInset(16).CornerRadius(23).FocusRing(false))
}

func Textarea(id, label string, text *ui.TextBuffer) *ui.Element {
	return Frost(ui.Textarea(id, label, text).FontWeight(500).InputTextInset(16).CornerRadius(18).FocusRing(false))
}

// Field displays either a validation message or the hint beneath the control.
func Field(id, label string, control *ui.Element, hint, errorText string) *ui.Element {
	if errorText != "" {
		hint = ""
	}
	return Frost(ui.Field(id, label, control, hint, errorText).Gap(6))
}

// The whole entry has one frosted surface and one focus ring. InputGroup
// preserves the real input's text hit testing, selection, undo and composition.
func entryGroup(id string, before, input, after *ui.Element, left float64) *ui.Element {
	return Frost(ui.InputGroup(id, before, input.Height(38), after).
		Height(46).Gap(9).CornerRadius(23).FocusRing(false).FocusTarget(input.ID()).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: left, PaddingRight: 6, AlignItems: ui.BoxCenter}))
}

func SearchInput(id, label string, text *ui.TextBuffer) *ui.Element {
	return SearchField(id, label, text, nil)
}

// SearchField adds an Enter action. Escape cancels an active composition first.
func SearchField(id, label string, text *ui.TextBuffer, onSearch func(string)) *ui.Element {
	if text == nil {
		panic("liquidclass: missing search buffer")
	}
	clear := func() {
		if text.Composition() == "" {
			text.Set("")
		}
	}
	input := ui.Input(id+"/input", label, text).Placeholder("Search…").Role("searchbox").FontSize(15).FontWeight(500).
		OnSubmit(func() {
			if onSearch != nil && text.Composition() == "" {
				onSearch(text.String())
			}
		}).
		OnKey(func(e ui.KeyEvent) bool {
			if e.Key != "Escape" || text.Composition() != "" || text.String() == "" {
				return false
			}
			clear()
			return true
		})
	icon := ui.Icon(id+"/icon", "", lucide.Search(), ui.IconOptions{Size: 19})
	remove := ui.IconButton(id+"/clear", "Clear search", lucide.X(), clear).
		Variant(ui.Ghost).Hidden(text.String() == "")
	return entryGroup(id, icon, input, remove, 16).Height(50).CornerRadius(25).Role("search").Label(label)
}

var showPasswordIcon = icon.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9"><path d="M2 12 C7 3 17 3 22 12 C17 21 7 21 2 12 Z"/><circle cx="12" cy="12" r="3"/></svg>`))
var hidePasswordIcon = icon.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9"><path d="M6 8 C4.5 9 3 10 2 12 C6 19 13 20 17 17 M10 5.5 C15 4 20 8 22 12 L20 15 M3 3 L21 21"/></svg>`))

// PasswordInput masks both rendered and accessible text when *visible is false.
// The application retains the visibility flag and the buffer across mounts.
func PasswordInput(id, label string, text *ui.TextBuffer, visible *bool) *ui.Element {
	if visible == nil {
		panic("liquidclass: missing password visibility")
	}
	caption, glyph := "Show password", showPasswordIcon
	if *visible {
		caption, glyph = "Hide password", hidePasswordIcon
	}
	toggle := ui.IconButton(id+"/reveal", caption, glyph, func() {
		*visible = !*visible
	}).Variant(ui.Ghost).Checked(*visible).Height(34).Width(34)
	input := ui.Input(id+"/input", label, text).Password(!*visible).Placeholder(label).FontWeight(500)
	return entryGroup(id, nil, input, toggle, 16).Label(label)
}

// PinInput uses one native input for all slots so a paste is a single edit.
func PinInput(id, label string, text *ui.TextBuffer, length int) *ui.Element {
	return digitCells(id, label, text, length, 14).Placeholder("·").FontSize(20).FontWeight(500).
		Width(48 * float64(length)).Height(50)
}

func digitCells(id, label string, text *ui.TextBuffer, length int, radius float64) *ui.Element {
	return ui.InputOTP(id, label, text, length).FocusRing(false).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		// Keep the editor's native hit slots and expose a 7 DIP gap between faces.
		if length > 1 && a.Bounds.W > 6 {
			a.Bounds.X += 1.5
			a.Bounds.W -= 3
		}
		a.Radius = radius
		return paint(p, a)
	}, false)
}

// NumberField puts the stepping buttons on either side of the numeric draft.
func NumberField(id, label string, state *ui.NumberInputState, options ui.NumberInputOptions) *ui.Element {
	parts := ui.NumberInputParts(id, label, state, options)
	// Center short quantities without squeezing longer drafts or the caret.
	parts.Input.InputTextInset(max(0, 28-5*float64(len(state.Text.String()))))
	return numericEntry(id, label, parts, 17).Width(158)
}

func numericEntry(id, label string, parts ui.StepperParts, fontSize float64) *ui.Element {
	for _, b := range []*ui.Element{parts.Decrease, parts.Increase} {
		b.Variant(ui.Ghost).Width(44).Height(44).CornerRadius(22).FontSize(20)
	}
	parts.Input.FontSize(fontSize).FontWeight(500)
	return entryGroup(id, parts.Decrease, parts.Input, parts.Increase, 4).
		Height(52).CornerRadius(26).Gap(2).Label(label).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 4, PaddingRight: 4, AlignItems: ui.BoxCenter})
}

// NumberInput retains OmniGo's side-by-side trailing step buttons.
func NumberInput(id, label string, state *ui.NumberInputState, options ui.NumberInputOptions) *ui.Element {
	parts := ui.NumberInputParts(id, label, state, options)
	parts.Input.Height(42).CornerRadius(21)
	parts.Decrease.Height(36).Width(36).CornerRadius(18)
	parts.Increase.Height(36).Width(36).CornerRadius(18)
	return Frost(parts.Root.Gap(6))
}

func TimeInput(id, label string, state *ui.TimeInputState, options ui.TimeInputOptions) *ui.Element {
	parts := ui.TimeInputParts(id, label, state, options)
	parts.Hours.Height(42).CornerRadius(16)
	parts.Minutes.Height(42).CornerRadius(16)
	if parts.Period != nil {
		parts.Period.Height(42).CornerRadius(16)
	}
	return Frost(parts.Root.Gap(6))
}

func TokenField(id, label string, state *ui.TokenFieldState, options ui.TokenFieldOptions) *ui.Element {
	return Frost(ui.TokenField(id, label, state, options).Gap(6))
}

func Stepper(id, label string, value, low, high, step float64, change func(float64)) *ui.Element {
	return Frost(ui.Stepper(id, label, value, low, high, step, change).Gap(6))
}
