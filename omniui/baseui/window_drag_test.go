package baseui

import "testing"

func TestWindowDragKeepsToolbarControlsInteractive(t *testing.T) {
	s, _ := NewSurface(500, 240, NewTheme(false))
	defer s.Close()
	menu := &ContextMenuState{}
	build := func() *Element {
		return Column("root", Row("toolbar", Button("button", "AI", nil).Width(60), Button("disabled", "Unavailable", nil).Disabled(true).Width(100), Column("blank").Grow(1), ContextMenu("context", Button("menu", "Terminal", nil).Width(90), menu, []MenuItem{{ID: "history", Label: "History"}})).Height(40))
	}
	s.Mount(build())
	center := func(id string) (float64, float64) { r, _ := s.Bounds(id); return r.X + r.W/2, r.Y + r.H/2 }
	for _, id := range []string{"button", "disabled", "menu"} {
		x, y := center(id)
		if s.CanStartWindowDrag("toolbar", x, y) {
			t.Fatalf("drag swallowed %s", id)
		}
	}
	x, y := center("blank")
	if !s.CanStartWindowDrag("toolbar", x, y) {
		t.Fatal("blank titlebar cannot drag")
	}
	if s.CanStartWindowDrag("toolbar", x, 100) {
		t.Fatal("drag escaped titlebar")
	}
	menu.Menu.Open = true
	s.Mount(build())
	if s.CanStartWindowDrag("toolbar", x, y) {
		t.Fatal("open menu dismissal must precede window dragging")
	}
}
