package baseui

import (
	"math"
	"testing"
)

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
