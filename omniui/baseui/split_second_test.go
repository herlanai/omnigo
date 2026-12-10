package baseui

import (
	"math"
	"testing"
)

func TestResizableSecondPixelAnchor(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		s := surface(t)
		state := &SplitState{PixelSize: true, AnchorSecond: true, SecondSize: 120, MinFirst: 60, MinSecond: 40, DividerSize: 6}
		view := func(extent float64) *Element {
			e := Resizable("split", state, vertical, Text("first", "First"), Text("second", "Second"))
			if vertical {
				return e.Width(240).Height(extent)
			}
			return e.Width(extent).Height(240)
		}
		length := func(id string) float64 {
			r, _ := s.Bounds(id)
			if vertical {
				return r.H
			}
			return r.W
		}
		for _, extent := range []float64{300, 450, 220, 400} {
			mount(t, s, view(extent))
			if got := length("second"); got != 120 {
				t.Fatalf("vertical=%v extent=%v second=%v", vertical, extent, got)
			}
		}
		mount(t, s, view(150))
		if length("second") != 84 || state.SecondSize != 120 {
			t.Fatal("clamp overwrote desired width", state, length("second"))
		}
		mount(t, s, view(400))
		if length("second") != 120 {
			t.Fatal("width not restored after resize")
		}
		grip, _ := s.Bounds("split/divider")
		x, y := grip.X+grip.W/2, grip.Y+grip.H/2
		s.Pointer(PointerEvent{Kind: "down", X: x, Y: y})
		s.Pointer(PointerEvent{Kind: "move", X: x + 20, Y: y + 20})
		if math.Abs(state.SecondSize-100) > .001 {
			t.Fatal("drag did not resize second pane", state.SecondSize)
		}
		s.Key(KeyEvent{Key: "Escape"})
		if state.SecondSize != 120 || length("second") != 120 {
			t.Fatal("escape did not restore second width")
		}
		s.Focus("split/divider")
		key := "Right"
		if vertical {
			key = "Down"
		}
		s.Key(KeyEvent{Key: key})
		if state.SecondSize >= 120 {
			t.Fatal("arrow did not resize")
		}
		s.Key(KeyEvent{Key: "End"})
		if math.Abs(length("second")-40) > .001 {
			t.Fatal("minimum second pane ignored")
		}
		s.Key(KeyEvent{Key: "Home"})
		if length("first") != 60 {
			t.Fatal("minimum first pane ignored")
		}
		// Cancellation retains the original desired width, even when constrained.
		state.SecondSize = 500
		mount(t, s, view(200))
		grip, _ = s.Bounds("split/divider")
		x, y = grip.X+grip.W/2, grip.Y+grip.H/2
		s.Pointer(PointerEvent{Kind: "down", X: x, Y: y})
		s.Pointer(PointerEvent{Kind: "move", X: x + 25, Y: y + 25})
		s.Pointer(PointerEvent{Kind: "cancel"})
		if state.SecondSize != 500 {
			t.Fatal("cancel lost constrained desired width")
		}
	}
}

func TestResizableSecondAnchorDoesNotChangeOtherModes(t *testing.T) {
	s := surface(t)
	state := &SplitState{Fraction: .25, AnchorSecond: true, SecondSize: 120}
	build := func(width float64) *Element {
		return Resizable("split", state, false, Text("first", "First"), Text("second", "Second")).Width(width)
	}
	mount(t, s, build(408))
	r, _ := s.Bounds("first")
	if r.W != 100 {
		t.Fatal("AnchorSecond affected fraction mode", r)
	}
	state.PixelSize = true
	state.AnchorSecond = false
	state.FirstSize = 90
	mount(t, s, build(408))
	r, _ = s.Bounds("first")
	if r.W != 90 {
		t.Fatal("first pixel mode changed", r)
	}
	mount(t, s, build(508))
	r, _ = s.Bounds("first")
	if r.W != 90 {
		t.Fatal("first pane no longer anchored", r)
	}
}
