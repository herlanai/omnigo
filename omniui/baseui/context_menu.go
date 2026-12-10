package baseui

// ContextMenuState retains menu selection and the pointer's anchor-relative
// location. Keyboard invocation instead attaches below the focused anchor.
type ContextMenuState struct {
	Menu      MenuState
	x, y      float64
	atPointer bool
}

// ContextMenu attaches secondary-click and Shift+F10 handling to anchor while
// preserving its normal activation and key handler. It shares menu semantics
// with DropdownMenu, including nested submenus and focus restoration.
func ContextMenu(id string, anchor *Element, state *ContextMenuState, items []MenuItem) *Element {
	if anchor == nil || state == nil {
		panic("baseui: context menu requires anchor and state")
	}
	clone := *anchor
	clone.contextItems = func() []MenuItem { return items }
	clone.onContext = func(x, y float64, keyboard bool) {
		state.Menu.Open = true
		state.Menu.Path = nil
		state.Menu.search = typeSearch{}
		state.x, state.y, state.atPointer = x, y, !keyboard
	}
	clone.controls = id + "/popup"
	clone.expanded = state.Menu.Open
	root := menuView(id, &clone, &state.Menu, items)
	popup := root.children[1]
	popup.pointAnchor = state.atPointer
	popup.pointX = state.x
	popup.pointY = state.y
	return root
}
func (s *Surface) contextAt(x, y float64) error {
	s.pressed = ""
	target := ""
	for i := len(s.entries) - 1; i >= 0; i-- {
		item := s.entries[i]
		if item.clip.Contains(x, y) && s.inScope(item) {
			target = item.element.id
			break
		}
	}
	editorFocus := false
	focusTarget := ""
	for target != "" {
		item := s.entries[s.index[target]]
		if focusTarget == "" && !item.disabled && interactive(item.element) {
			focusTarget = target
		}
		if !editorFocus {
			editorFocus = s.codeContextSelection(item, x, y)
		}
		if item.element.onContext != nil {
			if item.disabled || item.element.readOnly {
				return nil
			}
			if !editorFocus {
				if focusTarget != "" {
					s.changeFocus(focusTarget)
				} else {
					s.changeFocus(target)
				}
			}
			return guarded(func() { s.presentContext(item, x-item.bounds.X, y-item.bounds.Y, false) })
		}
		target = item.parent
	}
	return nil
}
func (s *Surface) contextFocused() error {
	for target := s.focus; target != ""; {
		i, ok := s.index[target]
		if !ok {
			return nil
		}
		item := s.entries[i]
		if item.element.onContext != nil {
			if item.disabled || item.element.readOnly || !s.inScope(item) {
				return nil
			}
			return guarded(func() { s.presentContext(item, 0, 0, true) })
		}
		target = item.parent
	}
	return nil
}

// SetContextMenuPresenter installs a platform menu presenter. Coordinates are
// surface DIP. Return true when handled (including cancellation); false uses
// the Go popup. The callback and item actions run on the owning UI goroutine.
func (s *Surface) SetContextMenuPresenter(fn func([]MenuItem, float64, float64) bool) {
	s.contextMenuPresenter = fn
}

// ContextMenuLazy constructs dynamic commands only when invoked or while the
// fallback popup is open. Native presentation never opens the fallback popup.
func ContextMenuLazy(id string, anchor *Element, state *ContextMenuState, items func() []MenuItem) *Element {
	if state == nil || items == nil {
		panic("baseui: context menu requires state and provider")
	}
	var current []MenuItem
	if state.Menu.Open {
		current = items()
	}
	root := ContextMenu(id, anchor, state, current)
	root.children[0].contextItems = items
	return root
}
func (s *Surface) presentContext(item entry, x, y float64, keyboard bool) {
	if s.contextMenuPresenter != nil && item.element.contextItems != nil {
		items := item.element.contextItems()
		validateMenu(items, 0)
		px, py := item.bounds.X+x, item.bounds.Y+y
		if keyboard {
			px, py = item.bounds.X, item.bounds.Y+item.bounds.H
		}
		if s.contextMenuPresenter(items, px, py) {
			s.touch()
			return
		}
	}
	item.element.onContext(x, y, keyboard)
	s.touch()
}
