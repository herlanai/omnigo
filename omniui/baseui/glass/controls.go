// Package glass provides opt-in translucent Go controls for OmniUI.
// Glass controls can be mounted beside baseui controls on the same Surface.
package glass

import ui "github.com/herlanai/omnigo/omniui/baseui"

// Material controls transmission through a panel's background.
type Material uint8

const (
	Regular Material = iota // Frosted background for controls and text.
	Clear                   // More of the underlying scene remains visible.
	Opaque                  // Solid theme surface for reduced transparency.
)

// PanelWithMaterial applies a finish to the panel without restyling children.
func PanelWithMaterial(id string, material Material, children ...*ui.Element) *ui.Element {
	if material > Opaque {
		panic("glass: unknown panel material")
	}
	return Panel(id, children...).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
		return paintMaterial(p, s, material)
	}, false)
}

// Panel groups content on a glass surface. Children keep their own appearance.
func Panel(id string, children ...*ui.Element) *ui.Element {
	return ui.Card(id, children...).Padding(20).Gap(14).CornerRadius(24).WithSurfacePainter(paint, false)
}

// Button defaults to a neutral glass finish. Use ui.Primary for a filled action.
func Button(id, label string, action func()) *ui.Element {
	return ui.Button(id, label, action).Variant(ui.Outline).CornerRadius(32).WithSurfacePainter(paint, false)
}

func Badge(id, label string) *ui.Element {
	return ui.Badge(id, label).Variant(ui.Outline).CornerRadius(32).WithSurfacePainter(paint, false)
}

func Input(id, label string, buffer *ui.TextBuffer) *ui.Element {
	return ui.Input(id, label, buffer).CornerRadius(32).WithSurfacePainter(paint, false)
}

func Textarea(id, label string, buffer *ui.TextBuffer) *ui.Element {
	return ui.Textarea(id, label, buffer).CornerRadius(16).WithSurfacePainter(paint, false)
}

func Checkbox(id, label string, checked bool, change func(bool)) *ui.Element {
	return ui.Checkbox(id, label, checked, change).WithSurfacePainter(paint, false)
}

func Switch(id, label string, checked bool, change func(bool)) *ui.Element {
	return ui.Switch(id, label, checked, change).WithSurfacePainter(paint, false)
}

func Slider(id, label string, value, min, max, step float64, change func(float64)) *ui.Element {
	return ui.Slider(id, label, value, min, max, step, change).WithSurfacePainter(paint, false)
}

func Progress(id, label string, value float64) *ui.Element {
	return ui.Progress(id, label, value).WithSurfacePainter(paint, false)
}

func SegmentedControl(id, label, value string, options []ui.Option, change func(string)) *ui.Element {
	return ui.Tabs(id, label, value, options, change).WithSurfacePainter(paint, true)
}

func Select(id, label string, state *ui.SelectState, options []ui.Option, change ...func(string)) *ui.Element {
	return ui.Select(id, label, state, options, change...).WithSurfacePainter(paint, true)
}

// Dialog applies the glass material to the panel. Supply glass controls for
// any actions or fields that should also use the glass finish.
func Dialog(id, title string, open bool, close func(), children ...*ui.Element) *ui.Element {
	return ui.Dialog(id, title, open, close, children...).CornerRadius(24).WithSurfacePainter(paint, false)
}
