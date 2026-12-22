package glass

import ui "github.com/herlanai/omnigo/omniui/baseui"

func Sidebar(id, value string, items []ui.NavigationItem) *ui.Element {
	return composite(ui.Sidebar(id, value, items))
}

func Stepper(id, label string, value, min, max, step float64, change func(float64)) *ui.Element {
	return composite(ui.Stepper(id, label, value, min, max, step, change))
}

func SearchField(id, label string, text *ui.TextBuffer, onSearch func(string)) *ui.Element {
	return composite(ui.SearchField(id, label, text, onSearch))
}

func RadioGroup(id, label, value string, options []ui.Option, change func(string)) *ui.Element {
	return composite(ui.RadioGroup(id, label, value, options, change))
}

func Combobox(id, label string, state *ui.ComboboxState, options []ui.Option, change func(string)) *ui.Element {
	return composite(ui.Combobox(id, label, state, options, change))
}

func DatePicker(id, label string, state *ui.DatePickerState, options ui.CalendarOptions) *ui.Element {
	return composite(ui.DatePicker(id, label, state, options))
}

func Toolbar(id, label string, items []ui.ToolbarItem) *ui.Element {
	return composite(ui.Toolbar(id, label, items))
}

func NumberInput(id, label string, state *ui.NumberInputState, options ui.NumberInputOptions) *ui.Element {
	return composite(ui.NumberInput(id, label, state, options))
}

func TimeInput(id, label string, state *ui.TimeInputState, options ui.TimeInputOptions) *ui.Element {
	return composite(ui.TimeInput(id, label, state, options))
}

func TokenField(id, label string, state *ui.TokenFieldState, options ui.TokenFieldOptions) *ui.Element {
	return composite(ui.TokenField(id, label, state, options))
}

func Breadcrumb(id string, items []ui.NavigationItem) *ui.Element {
	return composite(ui.Breadcrumb(id, items))
}

func Pagination(id string, page, count int, change func(int)) *ui.Element {
	return composite(ui.Pagination(id, page, count, change))
}

func Accordion(id string, items []ui.AccordionItem, open map[string]bool, multiple bool, change func(map[string]bool)) *ui.Element {
	return accordion(ui.Accordion(id, items, open, multiple, change))
}
