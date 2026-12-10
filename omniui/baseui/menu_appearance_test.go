package baseui

import (
	"image/color"
	"testing"
)

func TestMenuAppearanceIsScopedAndKeepsActions(t *testing.T) {
	theme := NewTheme(false)
	theme.Radius = 0
	theme.MenuStyle = &MenuAppearance{PanelRadius: 16, ItemRadius: 12, RowHeight: 36, Background: color.NRGBA{255, 255, 255, 255}, Hover: color.NRGBA{244, 244, 244, 255}, Border: color.NRGBA{228, 228, 228, 255}}
	s, err := NewSurface(500, 500, theme)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	state := &MenuState{Open: true}
	calls := 0
	view := func() *Element {
		return Column("root", Button("plain", "Unchanged", nil), DropdownMenu("menu", "Open", state, []MenuItem{{ID: "run", Label: "Run", Shortcut: "⌘R", Action: func() { calls++ }}, {ID: "disabled", Label: "Unavailable", Disabled: true}, {ID: "sub", Label: "More", Children: []MenuItem{{ID: "nested", Label: "Nested", Action: func() { calls++ }}}}}))
	}
	mount(t, s, view())
	panel := s.entries[s.index["menu/popup"]]
	row := s.entries[s.index["menu/item/run"]]
	if controlRadius(s.theme, panel.element) != 16 || controlRadius(s.theme, row.element) != 12 || row.bounds.H != 36 {
		t.Fatal("menu geometry did not use dedicated theme")
	}
	if controlRadius(s.theme, s.entries[s.index["plain"]].element) != 0 {
		t.Fatal("menu styling leaked to ordinary button")
	}
	viewport := s.entries[s.index["menu/scroll"]]
	if s.scrollViewport(viewport).W != viewport.bounds.W {
		t.Fatal("styled menu reserved an asymmetric scrollbar gutter")
	}
	frame, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	x, y := int(row.bounds.X+row.bounds.W/2), int(row.bounds.Y+4)
	if got := color.NRGBAModel.Convert(frame.At(x, y)).(color.NRGBA); got != theme.MenuStyle.Hover {
		t.Fatalf("highlight=%v", got)
	}
	click(t, s, "menu/item/run")
	if calls != 1 || state.Open {
		t.Fatal("styled menu action lost")
	}
	state.Open = true
	mount(t, s, view())
	click(t, s, "menu/item/disabled")
	if calls != 1 {
		t.Fatal("disabled action ran")
	}
	s.Focus("menu/item/sub")
	s.Key(KeyEvent{Key: "Right"})
	mount(t, s, view())
	click(t, s, "menu/item/sub/item/nested")
	if calls != 2 {
		t.Fatal("nested action lost")
	}
}
func TestSelectUsesMenuAppearanceWithoutChangingTrigger(t *testing.T) {
	theme := NewTheme(false)
	theme.Radius = 0
	theme.MenuStyle = &MenuAppearance{PanelRadius: 16, ItemRadius: 12, RowHeight: 36, Background: color.NRGBA{255, 255, 255, 255}, Hover: color.NRGBA{244, 244, 244, 255}, Border: color.NRGBA{228, 228, 228, 255}}
	s, _ := NewSurface(400, 300, theme)
	defer s.Close()
	state := &SelectState{Open: true, Value: "a"}
	mount(t, s, Select("select", "Choice", state, []Option{{ID: "a", Label: "Alpha"}, {ID: "b", Label: "Beta"}}))
	for _, id := range []string{"select/option/a", "select/option/b"} {
		e := s.entries[s.index[id]]
		if e.bounds.H != 36 || controlRadius(s.theme, e.element) != 12 {
			t.Fatal("option styling missing")
		}
	}
	if controlRadius(s.theme, s.entries[s.index["select/trigger"]].element) != 0 {
		t.Fatal("trigger changed")
	}
	click(t, s, "select/option/b")
	if state.Value != "b" || state.Open {
		t.Fatal("select action failed")
	}
}
