package baseui

// SplitButtonOptions configures a joined action and menu. ActionDisabled
// leaves the menu usable. Element.Disabled disables both segments.
type SplitButtonOptions struct {
	ActionDisabled bool
	MenuLabel      string
	Variant        Variant
}

// SplitButton has one Tab stop and two independently accessible buttons,
// id+"/action" and id+"/menu". The MenuState belongs to the window.
func SplitButton(id, label string, action func(), state *MenuState, items []MenuItem, options ...SplitButtonOptions) *Element {
	o := SplitButtonOptions{Variant: Outline}
	if len(options) > 1 {
		panic("baseui: expected at most one split button options value")
	}
	if len(options) > 0 {
		o = options[0]
	}
	if o.MenuLabel == "" {
		o.MenuLabel = "More options"
	}
	disabled := o.ActionDisabled || action == nil
	primary := Button(id+"/action", label, action).Variant(o.Variant).Disabled(disabled)
	arrow := Button(id+"/menu", "", nil).Variant(o.Variant).Label(o.MenuLabel).Width(30)
	arrow.disclosureMark = true
	primary.focusGroup = id
	arrow.focusGroup = id
	navigate := func(ev KeyEvent) bool {
		arrowTarget := false
		switch ev.Key {
		case "Left":
			arrowTarget = ev.RTL
		case "Right":
			arrowTarget = !ev.RTL
		case "Home":
		case "End":
			arrowTarget = true
		default:
			return false
		}
		if arrowTarget || disabled {
			ev.RequestFocus(arrow.id)
		} else {
			ev.RequestFocus(primary.id)
		}
		return true
	}
	arrow.OnKey(navigate)
	group := ButtonGroup(id+"/group", label, primary, arrow).Role("toolbar")
	// DropdownMenuAnchor preserves the toolbar's navigation and uses its
	// trailing button as the trigger, anchored to the complete group.
	result := DropdownMenuAnchor(id, group, state, items)
	joined := result.children[0]
	joined.role = "group"
	trigger := joined.children[1]
	primary.OnKey(func(ev KeyEvent) bool {
		if ev.Alt && ev.Key == "Down" {
			return trigger.onKey(ev)
		}
		return navigate(ev)
	})
	return result
}
