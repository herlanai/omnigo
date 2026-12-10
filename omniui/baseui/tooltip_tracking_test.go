package baseui

import (
	"testing"
	"time"
)

func TestTooltipNativeTrackingSuspension(t *testing.T) {
	s, err := NewSurface(400, 250, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root := Column("root", Button("anchor", "Anchor", nil), Tooltip("tip", "anchor", "Hint"), HoverCard("card", "anchor", Text("info", "Interactive card")))
	if err := s.Mount(root); err != nil {
		t.Fatal(err)
	}
	s.Focus("anchor")
	if _, ok := s.Bounds("tip"); !ok {
		t.Fatal("keyboard tooltip did not open")
	}
	if _, ok := s.Bounds("card"); !ok {
		t.Fatal("hover card did not open")
	}
	s.SuspendTooltips(true)
	if _, ok := s.Bounds("tip"); ok {
		t.Fatal("tooltip remained suspended")
	}
	if _, ok := s.Bounds("card"); !ok {
		t.Fatal("suspension closed interactive hover card")
	}
	s.Pointer(PointerEvent{Kind: "leave"})
	s.Pointer(PointerEvent{Kind: "move", X: 10, Y: 10})
	s.Advance(time.Second)
	s.Mount(root)
	if _, ok := s.Bounds("tip"); ok {
		t.Fatal("nested-loop events reopened tooltip")
	}
	s.SuspendTooltips(false)
	s.Advance(2 * time.Second)
	if _, ok := s.Bounds("tip"); ok {
		t.Fatal("resume reopened stationary tooltip")
	}
	// A movement within the same anchor is enough; no leave/reentry is needed.
	s.Pointer(PointerEvent{Kind: "move", X: 11, Y: 10})
	s.Advance(2499 * time.Millisecond)
	if _, ok := s.Bounds("tip"); ok {
		t.Fatal("resume skipped ordinary delay")
	}
	s.Advance(2500 * time.Millisecond)
	if _, ok := s.Bounds("tip"); !ok {
		t.Fatal("fresh movement did not restart tooltip")
	}
	if s.Focused() != "anchor" {
		t.Fatal("suspension changed input focus")
	}
	s.Close()
	s.SuspendTooltips(true)
	s.SuspendTooltips(false)
}
