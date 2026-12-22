package baseui

import (
	"strings"
	"time"
)

// MenuItem has a stable sibling-unique ID, including separators. Checked is
// optional caller-owned checkbox state; Actions run on the UI goroutine.
type MenuItem struct {
	ID, Label, Shortcut string
	Disabled, Separator bool
	Checked             *bool
	// Radio points to the selected sibling ID, shared by the group.
	Radio    *string
	Children []MenuItem
	Action   func()
}
type MenuState struct {
	Open   bool
	Path   []string
	scroll map[string]*ScrollState
	search typeSearch
}
type typeSearch struct {
	text string
	at   time.Duration
}

func (q *typeSearch) find(text string, now time.Duration, current int, options []Option) int {
	if now-q.at > 700*time.Millisecond || now < q.at {
		q.text = ""
	}
	q.at = now
	text = strings.ToLower(text)
	if text == q.text {
		q.text = ""
	}
	q.text += text
	for n := 1; n <= len(options); n++ {
		i := (current + n + len(options)) % len(options)
		if !options[i].Disabled && strings.HasPrefix(strings.ToLower(options[i].Label), q.text) {
			return i
		}
	}
	return -1
}
func menuOptions(items []MenuItem) []Option {
	result := make([]Option, len(items))
	for i, v := range items {
		result[i] = Option{ID: v.ID, Label: v.Label, Disabled: v.Disabled || v.Separator}
	}
	return result
}
func validateMenu(items []MenuItem, depth int) {
	if depth > 32 {
		panic("baseui: menu nesting exceeds 32")
	}
	validateOptions(menuOptions(items))
	for _, item := range items {
		if item.Radio != nil && item.Checked != nil {
			panic("baseui: menu item cannot be both radio and checkbox")
		}
		validateMenu(item.Children, depth+1)
	}
}
func optionKey(ev KeyEvent, index int, options []Option) int {
	if ev.RTL {
		if ev.Key == "Right" {
			ev.Key = "Left"
		} else if ev.Key == "Left" {
			ev.Key = "Right"
		}
	}
	switch ev.Key {
	case "Down", "Right":
		return nextOption(options, index, 1)
	case "Up", "Left":
		return nextOption(options, index, -1)
	case "Home":
		return nextOption(options, len(options)-1, 1)
	case "End":
		return nextOption(options, 0, -1)
	}
	return -1
}

// DropdownMenu supports nested submenus, disabled rows, checkbox actions,
// shortcuts, typeahead and keyboard navigation. Shortcut text is descriptive;
// application-wide shortcut registration remains the application's responsibility.
func DropdownMenu(id, label string, state *MenuState, items []MenuItem) *Element {
	return DropdownMenuAnchor(id, Button(id+"/trigger", label, nil).Variant(Outline), state, items)
}

// DropdownMenuAnchor attaches a menu to an application-owned native control.
// Existing trigger activation is replaced by opening/closing the menu; its
// child content, accessible label, styles and disabled state are preserved.
func DropdownMenuAnchor(id string, anchor *Element, state *MenuState, items []MenuItem) *Element {
	if state == nil || anchor == nil {
		panic("baseui: nil menu state or anchor")
	}
	validateMenu(items, 0)
	body := *anchor
	trigger := &body
	var navigate func(KeyEvent) bool
	// A split button uses the entire group for placement, while only its
	// trailing action opens the menu. Preserve roving toolbar focus.
	if body.role == "toolbar" && len(body.children) > 0 {
		last := len(body.children) - 1
		item := *body.children[last]
		body.children = append([]*Element(nil), body.children...)
		trigger = &item
		body.children[last] = trigger
		navigate = trigger.onKey
	}
	trigger.activate = func() { state.Open = !state.Open; state.Path = nil }
	trigger.controls = id + "/popup"
	trigger.expanded = state.Open
	trigger.OnKey(func(ev KeyEvent) bool {
		if (ev.Key == "Down" || ev.Key == "Up") && (navigate == nil || body.kind != ColumnKind || ev.Alt) {
			state.Open = true
			state.Path = nil
			index := nextOption(menuOptions(items), len(items)-1, 1)
			if ev.Key == "Up" {
				index = nextOption(menuOptions(items), 0, -1)
			}
			if index >= 0 {
				ev.RequestFocus(id + "/item/" + items[index].ID)
			}
			return true
		}
		return navigate != nil && navigate(ev)
	})
	return menuView(id, &body, state, items)
}

func menuView(id string, trigger *Element, state *MenuState, items []MenuItem) *Element {
	if state == nil {
		panic("baseui: nil menu state")
	}
	validateMenu(items, 0)
	if state.scroll == nil {
		state.scroll = map[string]*ScrollState{}
	}
	closeAll := func() { state.Open = false; state.Path = nil; state.search = typeSearch{} }
	var build func(string, string, []MenuItem, int) *Element
	build = func(prefix, anchor string, entries []MenuItem, depth int) *Element {
		options := menuOptions(entries)
		children := []*Element{}
		for i, item := range entries {
			rowID := prefix + "/item/" + item.ID
			if item.Separator {
				children = append(children, Separator(rowID))
				continue
			}
			openSub := func() {
				if len(state.Path) > depth {
					state.Path = state.Path[:depth]
				}
				if len(state.Path) == depth {
					state.Path = append(state.Path, item.ID)
				}
			}
			activate := func() {
				if len(item.Children) > 0 {
					openSub()
					return
				}
				if item.Checked != nil {
					*item.Checked = !*item.Checked
				} else if item.Radio != nil {
					*item.Radio = item.ID
				}
				closeAll()
				if item.Action != nil {
					item.Action()
				}
			}
			text := item.Label

			if item.Shortcut != "" {
				text += "   " + item.Shortcut
			}

			row := Button(rowID, text, activate).Label(item.Label).Variant(Ghost).Disabled(item.Disabled).Role("menuitem").FontWeight(400)
			row.menuStyled = true
			row.alignStart = true
			row.textIndent = 20
			if len(item.Children) > 0 {
				row.submenu = true
				row.controls = rowID + "/popup"
				row.expanded = len(state.Path) > depth && state.Path[depth] == item.ID
			}
			if item.Checked != nil {
				row.role = "menuitemcheckbox"
				row.checked = *item.Checked
			} else if item.Radio != nil {
				row.role = "menuitemradio"
				row.checked = *item.Radio == item.ID
			}
			row.OnKey(func(ev KeyEvent) bool {
				if ev.Key == "Right" && len(item.Children) > 0 {
					openSub()
					return true
				}
				if ev.Key == "Left" && depth > 0 {
					state.Path = state.Path[:min(len(state.Path), depth-1)]
					return true
				}
				if ev.Key == "Up" || ev.Key == "Down" || ev.Key == "Home" || ev.Key == "End" {
					n := optionKey(ev, i, options)
					if n >= 0 {
						ev.RequestFocus(prefix + "/item/" + entries[n].ID)
					}
					return true
				}
				return false
			})
			row.onText = func(text string, now time.Duration) string {
				n := state.search.find(text, now, i, options)
				if n >= 0 {
					return prefix + "/item/" + entries[n].ID
				}
				return ""
			}
			children = append(children, row)
			if !item.Disabled && len(item.Children) > 0 && len(state.Path) > depth && state.Path[depth] == item.ID {
				children = append(children, build(rowID, rowID, item.Children, depth+1).Placement(Beside))
			}
		}
		if state.scroll[prefix] == nil {
			state.scroll[prefix] = &ScrollState{}
		}
		contentHeight := float64(max(0, len(entries)-1)) * 2
		for _, item := range entries {
			if item.Separator {
				contentHeight++
			} else {
				contentHeight += 36
			}
		}
		viewport := ScrollArea(prefix+"/scroll", state.scroll[prefix], children...).Height(max(24, min(280, contentHeight))).Gap(2)
		close := closeAll
		if depth > 0 {
			close = func() { state.Path = state.Path[:min(len(state.Path), depth-1)] }
		}
		viewport.menuStyled = true
		popup := Popover(prefix+"/popup", anchor, state.Open, close, viewport).Width(260).Padding(6).Role("menu")
		popup.menuStyled = true
		first := nextOption(options, len(options)-1, 1)
		if first >= 0 {
			popup.AutoFocus(prefix + "/item/" + entries[first].ID)
		}
		return popup
	}
	return Column(id, trigger, build(id, trigger.id, items, 0))
}
