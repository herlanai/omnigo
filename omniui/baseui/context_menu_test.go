package baseui

import "testing"

func TestContextMenuSecondaryAndKeyboard(t *testing.T) {
	s := surface(t)
	state := &ContextMenuState{}
	primary, action := 0, 0
	view := func() *Element {
		return Column("root", ContextMenu("context", Button("anchor", "File", func() { primary++ }), state, []MenuItem{{ID: "open", Label: "Open", Action: func() { action++ }}}), Button("other", "Other", nil))
	}
	mount(t, s, view())
	s.Pointer(PointerEvent{Kind: "down", Button: 1, X: 150, Y: 20})
	s.Pointer(PointerEvent{Kind: "up", Button: 1, X: 150, Y: 20})
	mount(t, s, view())
	if primary != 0 || !state.Menu.Open {
		t.Fatal(primary, state.Menu.Open)
	}
	popup, _ := s.Bounds("context/popup")
	if popup.X != 150 || popup.Y != 20 {
		t.Fatal("pointer placement", popup)
	}
	s.Key(KeyEvent{Key: "Enter"})
	mount(t, s, view())
	if action != 1 || s.Focused() != "anchor" {
		t.Fatal("action/focus", action, s.Focused())
	}
	s.Key(KeyEvent{Key: "F10", Shift: true})
	mount(t, s, view())
	popup, _ = s.Bounds("context/popup")
	anchor, _ := s.Bounds("anchor")
	if popup.Y != anchor.Y+anchor.H+4 {
		t.Fatal("keyboard placement", popup)
	}
	s.Key(KeyEvent{Key: "Escape"})
	mount(t, s, view())
	click(t, s, "anchor")
	if primary != 1 {
		t.Fatal("primary activation lost")
	}
}
func TestDisabledContextMenuAndSnapshot(t *testing.T) {
	s := surface(t)
	state := &ContextMenuState{}
	anchor := Button("anchor", "File", nil)
	root := ContextMenu("context", anchor, state, []MenuItem{{ID: "open", Label: "Open"}}).Disabled(true)
	if anchor.onContext != nil {
		t.Fatal("builder mutated caller anchor")
	}
	mount(t, s, root)
	s.Pointer(PointerEvent{Kind: "down", Button: 1, X: 20, Y: 20})
	if state.Menu.Open {
		t.Fatal("disabled context menu opened")
	}
}

func TestContextMenuRestoresNestedInputFocus(t *testing.T) {
	s := surface(t)
	state := &ContextMenuState{}
	scroll := &ScrollState{}
	buffer := NewTextBuffer("")
	committed := ""
	view := func() *Element {
		canvas := Canvas("input", "Terminal", func(*Painter, Rect) {}).Height(200).InputMethod(buffer, Rect{H: 20}).OnTextInput(func(text string) { committed += text })
		return ContextMenu("context", ScrollArea("viewport", scroll, canvas).Height(200), state, []MenuItem{{ID: "paste", Label: "Paste", Shortcut: "⌘V"}})
	}
	mount(t, s, view())
	s.Pointer(PointerEvent{Kind: "down", Button: 1, X: 30, Y: 30})
	mount(t, s, view())
	found := false
	for _, item := range s.Accessibility() {
		if item.Role == "menuitem" {
			found = true
			if item.Label != "Paste" {
				t.Fatal("shortcut leaked into accessible label", item.Label)
			}
		}
	}
	if !found {
		t.Fatal("missing menu")
	}
	s.Key(KeyEvent{Key: "Enter"})
	mount(t, s, view())
	if s.Focused() != "input" {
		t.Fatal("lost nested input focus", s.Focused())
	}
	s.TextInput("typed after menu")
	if committed != "typed after menu" {
		t.Fatal("typing lost after context menu", committed)
	}
	s.Pointer(PointerEvent{Kind: "down", Button: 1, X: 30, Y: 30})
	mount(t, s, view())
	s.Key(KeyEvent{Key: "Escape"})
	mount(t, s, view())
	if s.Focused() != "input" {
		t.Fatal("Escape lost nested input focus", s.Focused())
	}
	s.TextInput(" after Escape")
	if committed != "typed after menu after Escape" {
		t.Fatal("typing lost after Escape", committed)
	}
}
