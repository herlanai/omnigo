package glass

import ui "github.com/herlanai/omnigo/omniui/baseui"

func TabBar(id, value string, items []ui.NavigationItem) *ui.Element {
	return ui.NavigationMenu(id, value, items).Padding(4).Gap(2).WithSurfacePainter(paint, true).
		PaintSurface(func(p *ui.Painter, r ui.Rect) {
			tint := p.Theme().Surface
			tint.A = 140
			p.Fill(r, tint, r.H/2)
			rim := p.Theme().Text
			rim.A = 30
			p.Stroke(r, rim, r.H/2, 1)
		})
}

func Sidebar(id, value string, items []ui.NavigationItem) *ui.Element {
	return ui.Sidebar(id, value, items).WithSurfacePainter(paint, true)
}

func Stepper(id, label string, value, min, max, step float64, change func(float64)) *ui.Element {
	return ui.Stepper(id, label, value, min, max, step, change).WithSurfacePainter(paint, true)
}

func SearchField(id, label string, text *ui.TextBuffer, onSearch func(string)) *ui.Element {
	return ui.SearchField(id, label, text, onSearch).WithSurfacePainter(paint, true)
}

func RadioGroup(id, label, value string, options []ui.Option, change func(string)) *ui.Element {
	return ui.RadioGroup(id, label, value, options, change).WithSurfacePainter(paint, true)
}

func Menu(id, label string, state *ui.MenuState, items []ui.MenuItem) *ui.Element {
	return ui.DropdownMenu(id, label, state, items).WithSurfacePainter(paint, true)
}

func Popover(id, anchor string, open bool, close func(), children ...*ui.Element) *ui.Element {
	return ui.Popover(id, anchor, open, close, children...).WithSurfacePainter(paint, false)
}

func Sheet(id, title string, open bool, side ui.Side, close func(), children ...*ui.Element) *ui.Element {
	return ui.Sheet(id, title, open, side, close, children...).WithSurfacePainter(paint, false)
}

func AlertDialog(id, title, message string, open bool, cancel, confirm func()) *ui.Element {
	return ui.AlertDialog(id, title, message, open, cancel, confirm).WithSurfacePainter(paint, true)
}

func Combobox(id, label string, state *ui.ComboboxState, options []ui.Option, change func(string)) *ui.Element {
	return ui.Combobox(id, label, state, options, change).WithSurfacePainter(paint, true)
}

func DatePicker(id, label string, state *ui.DatePickerState, options ui.CalendarOptions) *ui.Element {
	return ui.DatePicker(id, label, state, options).WithSurfacePainter(paint, true)
}

func IconButton(id, label string, source ui.IconSource, action func()) *ui.Element {
	return ui.IconButton(id, label, source, action).WithSurfacePainter(paint, false)
}

func Toggle(id, label string, pressed bool, change func(bool)) *ui.Element {
	return ui.Toggle(id, label, pressed, change).WithSurfacePainter(paint, false)
}

func Toolbar(id, label string, items []ui.ToolbarItem) *ui.Element {
	return ui.Toolbar(id, label, items).WithSurfacePainter(paint, true)
}

func NumberInput(id, label string, state *ui.NumberInputState, options ui.NumberInputOptions) *ui.Element {
	return ui.NumberInput(id, label, state, options).WithSurfacePainter(paint, true)
}

func TimeInput(id, label string, state *ui.TimeInputState, options ui.TimeInputOptions) *ui.Element {
	return ui.TimeInput(id, label, state, options).WithSurfacePainter(paint, true)
}

func TokenField(id, label string, state *ui.TokenFieldState, options ui.TokenFieldOptions) *ui.Element {
	return ui.TokenField(id, label, state, options).WithSurfacePainter(paint, true)
}

func Breadcrumb(id string, items []ui.NavigationItem) *ui.Element {
	return ui.Breadcrumb(id, items).WithSurfacePainter(paint, true)
}

func Pagination(id string, page, count int, change func(int)) *ui.Element {
	return ui.Pagination(id, page, count, change).WithSurfacePainter(paint, true)
}

func Accordion(id string, items []ui.AccordionItem, open map[string]bool, multiple bool, change func(map[string]bool)) *ui.Element {
	return ui.Accordion(id, items, open, multiple, change).WithSurfacePainter(paint, true)
}

func ContextMenu(id string, anchor *ui.Element, state *ui.ContextMenuState, items []ui.MenuItem) *ui.Element {
	return ui.ContextMenu(id, anchor, state, items).WithSurfacePainter(paint, true)
}

func HoverCard(id, anchor string, children ...*ui.Element) *ui.Element {
	return ui.HoverCard(id, anchor, children...).WithSurfacePainter(paint, false)
}
