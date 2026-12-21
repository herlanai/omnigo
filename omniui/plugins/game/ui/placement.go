package gameui

import (
	"fmt"
	"math"
	"slices"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
)

// PlacementEditor edits root placements in a 2D world. Hit tests and
// painting belong to the application, so editor and game can share artwork.
// Create a fresh editor when replacing the document. Set Selected to -1
// for no selection. Don't change Nodes during a drag.
type PlacementEditor struct {
	Nodes      []game.Placement
	Selected   int
	Size       game.Point
	Snap       float64
	Draw       func(*ui.Painter, ui.Rect, []game.Placement, int)
	Hit        func(game.Placement, game.Point) bool
	undo, redo []placementChange
	dragging   bool
	start      game.Point
	original   game.Placement
}
type placementChange struct {
	index         int
	before, after game.Placement
}

func (e *PlacementEditor) Editing() bool { return e.dragging }
func (e *PlacementEditor) selection() bool {
	return e.Selected >= 0 && e.Selected < len(e.Nodes) && e.Nodes[e.Selected].Parent == ""
}
func (e *PlacementEditor) commit(before game.Placement) {
	after := e.Nodes[e.Selected]
	if before == after {
		return
	}
	if len(e.undo) >= 128 {
		e.undo = slices.Delete(e.undo, 0, 1)
	}
	e.undo = append(e.undo, placementChange{e.Selected, before, after})
	e.redo = nil
}
func (e *PlacementEditor) rotate(angle float64) {
	if e.dragging || !e.selection() {
		return
	}
	before := e.Nodes[e.Selected]
	e.Nodes[e.Selected].Angle += angle
	e.commit(before)
}
func (e *PlacementEditor) history(undo bool) {
	from, to := &e.undo, &e.redo
	if !undo {
		from, to = to, from
	}
	if e.dragging || len(*from) == 0 {
		return
	}
	last := len(*from) - 1
	change := (*from)[last]
	*from = (*from)[:last]
	*to = append(*to, change)
	e.Selected = change.index
	if undo {
		e.Nodes[e.Selected] = change.before
	} else {
		e.Nodes[e.Selected] = change.after
	}
}

// FitWorld returns the largest centered rectangle with the world's aspect ratio.
func FitWorld(r ui.Rect, size game.Point) ui.Rect {
	if !(size.X > 0 && size.Y > 0) {
		return ui.Rect{}
	}
	k := min(r.W/size.X, r.H/size.Y)
	w, h := k*size.X, k*size.Y
	return ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
}
func (e *PlacementEditor) pointer(ev ui.PointerEvent, r ui.Rect) {
	if ev.Kind == "cancel" {
		if e.dragging {
			e.Nodes[e.Selected] = e.original
		}
		e.dragging = false
		return
	}
	box := FitWorld(r, e.Size)
	if box.W <= 0 || box.H <= 0 {
		return
	}
	p := game.Point{X: (ev.X - box.X) * e.Size.X / box.W, Y: (ev.Y - box.Y) * e.Size.Y / box.H}
	switch ev.Kind {
	case "down":
		e.Selected = -1
		if !box.Contains(ev.X, ev.Y) {
			return
		}
		for i := len(e.Nodes) - 1; i >= 0; i-- {
			n := e.Nodes[i]
			if n.Parent == "" && e.Hit(n, p) {
				e.Selected, e.original, e.start, e.dragging = i, n, p, true
				return
			}
		}
	case "move", "up":
		if !e.dragging {
			return
		}
		snap := func(x, limit float64) float64 {
			if e.Snap > 0 {
				x = math.Round(x/e.Snap) * e.Snap
			}
			return max(0, min(limit, x))
		}
		q := e.original.Offset
		if p != e.start {
			q = game.Point{X: snap(q.X+p.X-e.start.X, e.Size.X), Y: snap(q.Y+p.Y-e.start.Y, e.Size.Y)}
		}
		e.Nodes[e.Selected].Offset = q
		if ev.Kind == "up" {
			e.dragging = false
			e.commit(e.original)
		}
	}
}

func (e *PlacementEditor) View(id string) *ui.Element {
	if e.Draw == nil || e.Hit == nil || !(e.Size.X > 0 && e.Size.Y > 0) {
		return ui.Text(id, "Invalid scene editor")
	}
	selection := "选择物体"
	if e.selection() {
		n := e.Nodes[e.Selected]
		selection = fmt.Sprintf("%s   %.2f, %.2f   %.0f°", n.ID, n.Offset.X, n.Offset.Y, n.Angle*180/math.Pi)
	}
	canvas := ui.Canvas(id+"/canvas", "拖动物体调整位置", func(p *ui.Painter, r ui.Rect) {
		e.Draw(p, FitWorld(r, e.Size), e.Nodes, e.Selected)
	}).Height(265).OnPointer(e.pointer)
	return ui.Column(id, canvas, ui.Row(id+"/tools",
		ui.Button(id+"/undo", "撤销", func() { e.history(true) }).Disabled(e.dragging || len(e.undo) == 0),
		ui.Button(id+"/redo", "重做", func() { e.history(false) }).Disabled(e.dragging || len(e.redo) == 0),
		ui.Button(id+"/left", "−5°", func() { e.rotate(-math.Pi / 36) }).Disabled(e.dragging || !e.selection()),
		ui.Button(id+"/right", "+5°", func() { e.rotate(math.Pi / 36) }).Disabled(e.dragging || !e.selection()),
		ui.Text(id+"/selection", selection)).Gap(8)).Gap(8)
}
