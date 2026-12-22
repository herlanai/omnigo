package baseui

import "testing"

func TestSplitButtonInputAndFocus(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, err := NewSurface(400, 260, NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		var state MenuState
		var pressed, chosen int
		var actionDisabled, disabled, readOnly bool
		build := func() *Element {
			split := SplitButton("save", "Save", func() { pressed++ }, &state, []MenuItem{
				{ID: "blocked", Label: "Blocked", Disabled: true},
				{ID: "other", Label: "Save As", Action: func() { chosen++ }},
			}, SplitButtonOptions{ActionDisabled: actionDisabled, MenuLabel: "Alternatives", Variant: Outline})
			return Column("root", split.Disabled(disabled).ReadOnly(readOnly).Width(120), Button("next", "Next", nil))
		}
		key := func(ev KeyEvent) {
			t.Helper()
			if err := s.Key(ev); err != nil {
				t.Fatal(err)
			}
			mount(t, s, build())
		}
		mount(t, s, build())
		first, _ := s.Bounds("save/action")
		last, _ := s.Bounds("save/menu")
		if first.X+first.W != last.X || first.H != last.H {
			t.Fatal(first, last)
		}
		click(t, s, "save/action")
		if pressed != 1 || state.Open {
			t.Fatal(pressed, state)
		}
		key(KeyEvent{Key: "Right"})
		if s.Focused() != "save/menu" {
			t.Fatal(s.Focused())
		}
		key(KeyEvent{Key: "Down"})
		a, _ := s.AccessibilityByID("save/menu")
		if !state.Open || s.Focused() != "save/item/other" || !a.HasPopup || !a.Expanded || a.Label != "Alternatives" {
			t.Fatal(s.Focused(), state, a)
		}
		if _, err := s.Render(); err != nil {
			t.Fatal(err)
		}
		key(KeyEvent{Key: "Enter"})
		if state.Open || chosen != 1 || s.Focused() != "save/menu" {
			t.Fatal(state, chosen, s.Focused())
		}
		key(KeyEvent{Key: "Home"})
		key(KeyEvent{Key: "Down", Alt: true})
		if !state.Open {
			t.Fatal("alt+down")
		}
		key(KeyEvent{Key: "Escape"})
		if state.Open || s.Focused() != "save/action" {
			t.Fatal(state, s.Focused())
		}
		key(KeyEvent{Key: "Tab"})
		if s.Focused() != "next" {
			t.Fatal(s.Focused())
		}
		actionDisabled = true
		mount(t, s, build())
		key(KeyEvent{Key: "Tab", Shift: true})
		if s.Focused() != "save/menu" || s.Focus("save/action") {
			t.Fatal(s.Focused())
		}
		click(t, s, "save/menu")
		mount(t, s, build())
		if !state.Open {
			t.Fatal("disabled primary prevented menu")
		}
		key(KeyEvent{Key: "Escape"})
		disabled = true
		mount(t, s, build())
		if s.Focus("save/menu") {
			t.Fatal("disabled focus")
		}
		actionDisabled, disabled, readOnly = false, false, true
		mount(t, s, build())
		click(t, s, "save/menu")
		click(t, s, "save/action")
		if pressed != 1 || state.Open {
			t.Fatal(pressed, state)
		}
	}
}
