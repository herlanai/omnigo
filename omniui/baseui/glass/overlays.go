package glass

import ui "github.com/herlanai/omnigo/omniui/baseui"

func Select(id, label string, state *ui.SelectState, options []ui.Option, change ...func(string)) *ui.Element {
	return composite(ui.Select(id, label, state, options, change...))
}

// Dialog applies the glass material to the panel. Supply glass controls for
// any actions or fields that should also use the glass finish.
func Dialog(id, title string, open bool, close func(), children ...*ui.Element) *ui.Element {
	return control(ui.Dialog(id, title, open, close, children...).CornerRadius(24))
}

func Menu(id, label string, state *ui.MenuState, items []ui.MenuItem) *ui.Element {
	return DropdownMenu(id, Button(id+"/trigger", label, nil), state, items)
}

func Popover(id, anchor string, open bool, close func(), children ...*ui.Element) *ui.Element {
	return control(ui.Popover(id, anchor, open, close, children...))
}

func Sheet(id, title string, open bool, side ui.Side, close func(), children ...*ui.Element) *ui.Element {
	return control(ui.Sheet(id, title, open, side, close, children...))
}

func AlertDialog(id, title, message string, open bool, cancel, confirm func()) *ui.Element {
	return composite(ui.AlertDialog(id, title, message, open, cancel, confirm))
}

func ContextMenu(id string, anchor *ui.Element, state *ui.ContextMenuState, items []ui.MenuItem) *ui.Element {
	return composite(ui.ContextMenu(id, anchor, state, items))
}

func HoverCard(id, anchor string, children ...*ui.Element) *ui.Element {
	return control(ui.HoverCard(id, anchor, children...))
}

// DropdownMenu binds an application-supplied trigger to a nested action menu.
// Its activation is replaced. For a ButtonGroup only its last action is
// replaced and the whole group is used for positioning.
func DropdownMenu(id string, trigger *ui.Element, state *ui.MenuState, items []ui.MenuItem) *ui.Element {
	return composite(ui.DropdownMenuAnchor(id, trigger, state, items))
}

// Popup pairs a trigger and a controlled focus scope. Use Popover for an
// independently positioned anchor. Closing restores the previous focus.
func Popup(id, label string, open bool, change func(bool), children ...*ui.Element) *ui.Element {
	if change == nil {
		panic("glass: nil popup change handler")
	}
	trigger := Button(id+"/trigger", label, func() { change(!open) }).Expanded(open)
	pane := Popover(id+"/popup", trigger.ID(), open, func() { change(false) }, children...).CornerRadius(20)
	return ui.Column(id, trigger, pane).Gap(0)
}
