package games

import (
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestWeiqiCaptureSuicideAndUndo(t *testing.T) {
	m := newGoMatch()
	m.board[0] = whiteStone
	m.board[1] = blackStone
	m.play(goSize)
	if m.board[0] != 0 || m.captures[blackStone] != 1 || m.turn != whiteStone {
		t.Fatal("corner capture")
	}
	before := m.goPosition
	m.play(0)
	if m.goPosition != before || len(m.history) != 1 {
		t.Fatal("suicide changed position")
	}
	m.undo()
	if m.board[0] != whiteStone || m.board[goSize] != 0 || m.turn != blackStone || m.captures[blackStone] != 0 {
		t.Fatal("undo capture")
	}
}
func TestWeiqiKo(t *testing.T) {
	m := newGoMatch()
	pt := func(x, y int) int { return y*goSize + x }
	for _, p := range []int{pt(1, 2), pt(3, 2), pt(2, 3)} {
		m.board[p] = blackStone
	}
	for _, p := range []int{pt(2, 2), pt(1, 1), pt(3, 1), pt(2, 0)} {
		m.board[p] = whiteStone
	}
	m.play(pt(2, 1))
	after := m.goPosition
	m.play(pt(2, 2))
	if m.goPosition != after || m.note != "此手会重复先前局面" {
		t.Fatal("ko recapture accepted")
	}
}
func TestWeiqiAreaAgreement(t *testing.T) {
	m := newGoMatch()
	// Only the two corners are surrounded. All remaining empty points
	// touch both colors and stay neutral.
	m.board[1], m.board[goSize] = blackStone, blackStone
	m.board[intersections-2], m.board[intersections-1-goSize] = whiteStone, whiteStone
	m.pass()
	m.pass()
	b, w := m.area()
	if b != 3 || w != 10.5 {
		t.Fatal(b, w)
	}
	m.play(1)
	if !m.dead[1] || m.board[1] != blackStone {
		t.Fatal("dead-stone review mutated position")
	}
	m.play(1)
	if m.dead[1] {
		t.Fatal("cannot cancel mark")
	}
	m.undo()
	m.undo()
	if m.passes != 0 || m.turn != blackStone {
		t.Fatal("resuming play")
	}
}

func TestWeiqiLargeBoardHits(t *testing.T) {
	s, err := ui.NewSurface(760, 890, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	view := weiqi()
	mount := func() {
		t.Helper()
		if err := s.Mount(view()); err != nil {
			t.Fatal(err)
		}
	}
	mount()
	board, ok := s.Bounds("board")
	if !ok || board.W != goExtent || board.H != goExtent {
		t.Fatal(board)
	}
	for i, p := range []struct {
		name     string
		col, row int
	}{{"A19", 0, 0}, {"T1", 18, 18}, {"K10", 9, 9}} {
		x := board.X + goRim + goPitch*(float64(p.col)+.5)
		y := board.Y + goRim + goPitch*(float64(p.row)+.5)
		for _, kind := range []string{"down", "up"} {
			if err := s.Pointer(ui.PointerEvent{Kind: kind, X: x, Y: y}); err != nil {
				t.Fatal(err)
			}
		}
		mount()
		want := p.name + " " + []string{"黑子", "白子"}[i%2]
		found := false
		for _, n := range s.Accessibility() {
			if n.ID == "go/"+p.name {
				found = n.Label == want
				break
			}
		}
		if !found {
			t.Fatalf("intersection %s expected %s", p.name, want)
		}
	}
}
