package baseui

import "testing"

func TestSplitCursorHoverDragAndLeave(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		s, _ := NewSurface(500, 300, NewTheme(false))
		state := &SplitState{Fraction: .5}
		root := Resizable("split", state, vertical, Text("first", "First"), Text("second", "Second"))
		if err := s.Mount(root); err != nil {
			t.Fatal(err)
		}
		r, _ := s.Bounds("split/divider")
		x, y := r.X+r.W/2, r.Y+r.H/2
		want := "resize-ew"
		if vertical {
			want = "resize-ns"
		}
		s.Pointer(PointerEvent{Kind: "move", X: x, Y: y})
		if s.Cursor() != want {
			t.Fatalf("vertical=%v hover=%q", vertical, s.Cursor())
		}
		s.Pointer(PointerEvent{Kind: "down", X: x, Y: y})
		s.Pointer(PointerEvent{Kind: "move", X: 20, Y: 20})
		if s.Cursor() != want {
			t.Fatalf("drag cursor=%q", s.Cursor())
		}
		s.Pointer(PointerEvent{Kind: "up", X: 20, Y: 20})
		s.Pointer(PointerEvent{Kind: "leave"})
		if s.Cursor() != "" {
			t.Fatalf("leave cursor=%q", s.Cursor())
		}
		for _, mode := range []string{"disabled", "readonly"} {
			root = Resizable("split", state, vertical, Text("first", "First"), Text("second", "Second"))
			if mode == "disabled" {
				root.Disabled(true)
			} else {
				root.ReadOnly(true)
			}
			s.Mount(root)
			r, _ = s.Bounds("split/divider")
			x, y = r.X+r.W/2, r.Y+r.H/2
			s.Pointer(PointerEvent{Kind: "move", X: x, Y: y})
			if s.Cursor() != "" {
				t.Fatalf("%s cursor=%q", mode, s.Cursor())
			}
			before := state.Fraction
			s.Pointer(PointerEvent{Kind: "down", X: x, Y: y})
			s.Pointer(PointerEvent{Kind: "move", X: 100, Y: 100})
			s.Pointer(PointerEvent{Kind: "up", X: 100, Y: 100})
			if state.Fraction != before {
				t.Fatalf("%s split moved", mode)
			}
		}
		s.Close()
	}
}
