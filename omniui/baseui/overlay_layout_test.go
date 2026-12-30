package baseui

import (
	"math"
	"testing"
)

func TestInsetDrawerDragAndCancel(t *testing.T) {
	s := surface(t)
	state := DrawerState{Open: true}
	view := func(width float64) *Element {
		return Column("root", Drawer("panel", "Filters", &state, nil).
			OverlayLayout(OverlayLayout{Sheet: true, Side: Bottom, Inset: 10}).
			Width(width).Height(160))
	}
	check := func(want Rect) {
		t.Helper()
		if r, ok := s.Bounds("panel"); !ok || r != want {
			t.Fatalf("drawer bounds %+v, want %+v", r, want)
		}
	}
	mount(t, s, view(880))
	check(Rect{10, 310, 620, 160})
	mount(t, s, view(340))
	check(Rect{150, 310, 340, 160})
	handle, _ := s.Bounds("panel/handle")
	send := func(kind string, dy float64) {
		t.Helper()
		if err := s.Pointer(PointerEvent{Kind: kind, X: handle.X + 10, Y: handle.Y + 8 + dy}); err != nil {
			t.Fatal(err)
		}
		mount(t, s, view(340))
	}
	send("down", 0)
	send("move", 40)
	check(Rect{150, 350, 340, 160})
	send("cancel", 40)
	check(Rect{150, 310, 340, 160})
	send("down", 0)
	send("up", 140)
	if _, ok := s.Bounds("panel"); ok || state.Open {
		t.Fatal("drawer failed to dismiss after threshold drag")
	}
}

func TestOverlayLayoutAlignmentAndDock(t *testing.T) {
	s, err := NewSurface(600, 450, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, tc := range []struct {
		dir   LayoutDirection
		align BoxAlignment
		where Placement
		want  Rect
	}{
		{LeftToRight, BoxCenter, Below, Rect{160, 248, 180, 50}},
		{LeftToRight, BoxEnd, Above, Rect{120, 142, 180, 50}},
		{RightToLeft, BoxEnd, Above, Rect{200, 142, 180, 50}},
		{LeftToRight, BoxCenter, Beside, Rect{308, 195, 180, 50}},
	} {
		anchor := Button("b", "Open", nil).Height(40).Width(100)
		popup := Popover("p", "b", true, nil).Width(180).Height(50).Placement(tc.where).
			OverlayLayout(OverlayLayout{Align: tc.align, Gap: 8})
		mount(t, s, Direction("root", tc.dir, anchor, popup).Padding(200))
		if r, ok := s.Bounds("p"); !ok || r != tc.want {
			t.Errorf("%+v: got %+v", tc, r)
		}
	}
	for side, want := range map[Side]Rect{
		Left: {10, 10, 300, 430}, Right: {290, 10, 300, 430},
		Top: {150, 10, 300, 100}, Bottom: {150, 340, 300, 100},
	} {
		panel := Modal("m", "Dock", true, nil, Button("b", "Action", nil)).
			OverlayLayout(OverlayLayout{Sheet: true, Side: side, Inset: 10}).Width(300).Height(100)
		mount(t, s, Column("root", panel))
		if r, ok := s.Bounds("m"); !ok || r != want {
			t.Errorf("side %v: got %+v, want %+v", side, r, want)
		}
	}
	for _, bad := range []OverlayLayout{{Gap: -1}, {Inset: math.Inf(1)}, {Align: 99}, {Side: 99}} {
		if err := s.Mount(Modal("bad", "", true, nil).OverlayLayout(bad)); err == nil {
			t.Errorf("accepted invalid layout %+v", bad)
		}
	}
}
