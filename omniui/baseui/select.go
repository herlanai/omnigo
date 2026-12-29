package baseui

import "time"

// SelectState stores application selection plus the scroll/typeahead state.
type SelectState struct {
	Value   string
	Open    bool
	scroll  ScrollState
	search  typeSearch
	options optionCache
}

func Select(id, label string, state *SelectState, options []Option, onChange ...func(string)) *Element {
	return selectControl(id, label, state, options, false, onChange)
}

// NativeSelect uses the host menu for activation and falls back to Select
// when no presenter handles it. The closed trigger remains Go-rendered.
func NativeSelect(id, label string, state *SelectState, options []Option, onChange ...func(string)) *Element {
	return selectControl(id, label, state, options, true, onChange)
}

func selectControl(id, label string, state *SelectState, options []Option, native bool, onChange []func(string)) *Element {
	if state == nil {
		panic("baseui: nil selection state")
	}
	set := state.options.snapshot(options)
	options = set.items
	shown := "Select..."
	selected := set.enabled(state.Value)
	if i, ok := set.index[state.Value]; ok {
		shown = options[i].Label
	}
	first := selected
	if first < 0 {
		first = nextOption(options, len(options)-1, 1)
	}
	trigger := Button(id+"/trigger", shown, func() { state.Open = !state.Open }).Label(label + ": " + shown).Variant(Outline).Role("combobox")
	trigger.selected = state.Open
	trigger.controls = id + "/popup"
	trigger.expanded = state.Open
	trigger.OnKey(func(ev KeyEvent) bool {
		if ev.Key != "Down" && ev.Key != "Up" {
			return false
		}
		state.Open = true
		n := first
		if ev.Key == "Up" && selected < 0 {
			n = nextOption(options, 0, -1)
		}
		if n >= 0 {
			ev.RequestFocus(id + "/option/" + options[n].ID)
		}
		return true
	})
	if !state.Open {
		if native {
			trigger.nativeSelect = &nativeSelection{state, options, append([]func(string){}, onChange...)}
			trigger.Disabled(first < 0)
		}
		// Closed lists do not need row elements, callbacks or a scroll viewport.
		return Column(id, trigger).Gap(2)
	}
	value := state.Value
	viewport := optionViewport(id, &state.scroll, set, "No options", func(i int, o Option) *Element {
		row := Button(id+"/option/"+o.ID, o.Label, func() {
			state.Value = o.ID
			state.Open = false
			for _, change := range onChange {
				if change != nil {
					change(o.ID)
				}
			}
		}).Variant(Ghost).Disabled(o.Disabled).Role("option")
		row.selected = o.ID == value
		row.optionMark = true
		row.menuStyled = true
		row.alignStart = true
		row.FontWeight(400)
		row.OnKey(func(ev KeyEvent) bool {
			n := listOptionKey(ev, i, options)
			if n >= 0 {
				ev.RequestFocus(id + "/option/" + options[n].ID)
				return true
			}
			return false
		})
		row.onText = func(text string, now time.Duration) string {
			n := state.search.find(text, now, i, options)
			if n >= 0 {
				return id + "/option/" + options[n].ID
			}
			return ""
		}
		return row
	})
	popup := Popover(id+"/popup", trigger.id, state.Open, func() { state.Open = false }, viewport).Padding(6).Role("listbox")
	popup.menuStyled = true
	if first >= 0 {
		popup.AutoFocus(id + "/option/" + options[first].ID)
	}
	return Column(id, trigger, popup).Gap(2)
}

type ComboboxState struct {
	Value      string
	Query      *TextBuffer
	Open       bool
	active     string
	lastActive string
	scroll     ScrollState
	options    optionCache
}

// Combobox filters by label without changing Value until a result is selected.
// Query is a normal text buffer, retaining selection, undo and IME composition.
func Combobox(id, label string, state *ComboboxState, options []Option, change func(string)) *Element {
	if state == nil {
		panic("baseui: nil combobox state")
	}
	if state.Query == nil {
		state.Query = NewTextBuffer("")
	}
	set := state.options.snapshot(options)
	if state.Open {
		set = state.options.filter(state.Query.String())
	}
	filtered := set.items
	active := set.enabled(state.active)
	if active < 0 {
		active = nextOption(filtered, len(filtered)-1, 1)
	}
	selectOption := func(o Option) {
		state.Value = o.ID
		state.Query.Set(o.Label)
		state.Open = false
		state.active = o.ID
		if change != nil {
			change(o.ID)
		}
	}
	input := Input(id+"/input", label, state.Query).Placeholder("Search...").Role("combobox")
	input.controls = id + "/popup"
	input.expanded = state.Open
	input.onChange = func(string) { state.Open = true; state.active = ""; state.scroll.Y = 0 }
	input.OnKey(func(ev KeyEvent) bool {
		if state.Query.composition != "" {
			return false
		}
		switch ev.Key {
		case "Down", "Up", "PageDown", "PageUp":
			wasOpen := state.Open
			state.Open = true
			if !wasOpen {
				return true
			}
			n := listOptionKey(ev, active, filtered)
			if n >= 0 {
				state.active = filtered[n].ID
			}
			return true
		case "Enter":
			if state.Open && active >= 0 {
				selectOption(filtered[active])
				return true
			}
		}
		return false
	})
	if !state.Open {
		state.lastActive = ""
		return Column(id, input)
	}
	viewport := optionViewport(id, &state.scroll, set, "No results found.", func(i int, o Option) *Element {
		row := Button(id+"/option/"+o.ID, o.Label, func() { selectOption(o) }).Variant(Ghost).Disabled(o.Disabled).Role("option")
		row.selected = i == active
		row.menuStyled = true
		row.alignStart = true
		row.FontWeight(400)
		return row
	})
	popup := Popover(id+"/popup", input.id, state.Open, func() { state.Open = false }, viewport).Padding(6).Role("listbox").AutoFocus(input.id)
	popup.menuStyled = true
	popup.allowAnchorFocus = true
	if active >= 0 {
		if state.lastActive != filtered[active].ID {
			popup.revealChild = id + "/option/" + filtered[active].ID
		}
		state.lastActive = filtered[active].ID
	} else {
		state.lastActive = ""
	}
	return Column(id, input, popup)
}

type nativeSelection struct {
	state   *SelectState
	options []Option
	changes []func(string)
}

// SetNativeSelectPresenter installs a synchronous UI-thread popup at the
// trigger's lower edge in DIP. Return true even on cancellation. Return false
// to request the Go listbox. Actions are valid only during presentation.
func (s *Surface) SetNativeSelectPresenter(fn func([]MenuItem, float64, float64) bool) {
	s.selectPresenter = fn
}

func (s *Surface) bindNativeSelect(trigger *Element) {
	n := trigger.nativeSelect
	id := trigger.id
	open := func() {
		item, ok := s.enabled(id)
		if !ok || item.element.readOnly || n.state.Open {
			return
		}
		if s.selectPresenter != nil {
			items := make([]MenuItem, len(n.options))
			chosen := ""
			for i, o := range n.options {
				checked := o.ID == n.state.Value
				items[i] = MenuItem{ID: o.ID, Label: o.Label, Disabled: o.Disabled, Checked: &checked, Action: func() {
					if !o.Disabled {
						chosen = o.ID
					}
				}}
			}
			handled := s.selectPresenter(items, item.clip.X, item.clip.Y+item.clip.H)
			// Native menu tracking runs a nested event loop. Validate the current
			// mounted options again before committing to the original state.
			current, ok := s.enabled(id)
			if !ok || current.element.readOnly {
				return
			}
			live := current.element.nativeSelect
			if live == nil || live.state != n.state || live.state.Open {
				return
			}
			if handled {
				for _, option := range live.options {
					if option.ID == chosen && !option.Disabled && chosen != live.state.Value {
						live.state.Value = chosen
						s.touch()
						for _, change := range live.changes {
							if change != nil {
								change(chosen)
							}
						}
						break
					}
				}
				return
			}
		}
		n.state.Open = true
		s.touch()
	}
	trigger.activate = open
	trigger.onKey = func(ev KeyEvent) bool {
		if ev.Key != "Down" && ev.Key != "Up" {
			return false
		}
		if !ev.Repeat {
			open()
		}
		return true
	}
}
