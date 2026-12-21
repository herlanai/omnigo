package gameui

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"testing"
)

func TestPlacementHistory(t *testing.T) {
	e := PlacementEditor{Nodes: []game.Placement{{ID: "rail", Offset: game.Point{X: 1, Y: 1}}}, Size: game.Point{X: 10, Y: 5}, Snap: .5, Hit: func(game.Placement, game.Point) bool { return true }}
	drag := func(end string) {
		for _, ev := range []ui.PointerEvent{{Kind: "down", X: 10, Y: 35}, {Kind: "move", X: 48, Y: 42}, {Kind: end, X: 48, Y: 42}} {
			e.pointer(ev, ui.Rect{W: 100, H: 100})
		}
	}
	initial := e.Nodes[0]
	drag("cancel")
	if e.Editing() || e.Nodes[0] != initial || len(e.undo) > 0 {
		t.Fatal(e.Nodes)
	}
	drag("up")
	if e.Nodes[0].Offset != (game.Point{X: 5, Y: 1.5}) {
		t.Fatal(e.Nodes)
	}
	e.history(true)
	if e.Nodes[0] != initial {
		t.Fatal("undo")
	}
	e.history(false)
	if e.Nodes[0].Offset.X != 5 {
		t.Fatal("redo")
	}
	e.history(true)
	e.rotate(1)
	e.history(false)
	if e.Nodes[0].Angle != 1 || len(e.redo) != 0 {
		t.Fatal("stale redo")
	}
}
