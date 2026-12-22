// Package glass provides opt-in refracting Go controls on an OmniUI Surface.
package glass

import ui "github.com/herlanai/omnigo/omniui/baseui"

// Button defaults to a neutral glass finish. Use ui.Primary for a filled action.
func Button(id, label string, action func()) *ui.Element {
	return control(ui.Button(id, label, action).Variant(ui.Outline).CornerRadius(22))
}

func Badge(id, label string) *ui.Element {
	return control(ui.Badge(id, label).Variant(ui.Outline).CornerRadius(22))
}

func Input(id, label string, buffer *ui.TextBuffer) *ui.Element {
	return control(ui.Input(id, label, buffer).CornerRadius(22))
}

func Textarea(id, label string, buffer *ui.TextBuffer) *ui.Element {
	return control(ui.Textarea(id, label, buffer).CornerRadius(16))
}

func Checkbox(id, label string, checked bool, change func(bool)) *ui.Element {
	return control(ui.Checkbox(id, label, checked, change))
}

func Switch(id, label string, checked bool, change func(bool)) *ui.Element {
	return control(ui.Switch(id, label, checked, change))
}

func Slider(id, label string, value, min, max, step float64, change func(float64)) *ui.Element {
	return control(ui.Slider(id, label, value, min, max, step, change))
}

func Progress(id, label string, value float64) *ui.Element {
	return control(ui.Progress(id, label, value))
}

func SegmentedControl(id, label, value string, options []ui.Option, change func(string)) *ui.Element {
	return Tabs(id, label, value, options, change)
}

func TabBar(id, value string, items []ui.NavigationItem) *ui.Element {
	return tabStrip(ui.NavigationMenu(id, value, items))
}

func IconButton(id, label string, source ui.IconSource, action func()) *ui.Element {
	return control(ui.IconButton(id, label, source, action))
}

func Toggle(id, label string, pressed bool, change func(bool)) *ui.Element {
	return control(ui.Toggle(id, label, pressed, change))
}

// All plain controls use one state resolver. Only composites opt their
// generated children into the same appearance, so user content stays local.
func control(e *ui.Element) *ui.Element {
	return e.AnimateSurface(true).WithSurfacePainter(paint, false)
}
func composite(e *ui.Element) *ui.Element {
	return e.AnimateSurface(true).WithSurfacePainter(paint, true)
}
func tabStrip(e *ui.Element) *ui.Element {
	return e.Padding(4).Gap(2).AnimateSurface(true).WithSurfacePainter(paintSegments, true)
}

// Tabs uses one floating lens beneath the selected tab, including during
// arrow-key navigation and reversals.
func Tabs(id, label, value string, options []ui.Option, change func(string)) *ui.Element {
	return tabStrip(ui.Tabs(id, label, value, options, change))
}
