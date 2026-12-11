package gameui

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"image"
	"math"
)

// DrawMap draws a viewport from the tile at first. Size is in screen pixels.
func DrawMap(p *ui.Painter, r ui.Rect, m *game.TileMap, sheet game.SpriteSheet, first image.Point, size float64) {
	if !m.Valid() || size <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	end := first.Add(image.Pt(int(math.Ceil(r.W/size)), int(math.Ceil(r.H/size))))
	m.Visit(image.Rectangle{Min: first, Max: end}, func(x, y, i int) {
		b, ok := sheet.Region(i)
		if !ok {
			return
		}
		p.Image(ui.Rect{X: r.X + float64(x-first.X)*size, Y: r.Y + float64(y-first.Y)*size, W: size, H: size}, sheet.Atlas.SubImage(b), 0)
	})
}

type edit struct{ x, y, old int }
type MapEditor struct {
	Map      *game.TileMap
	Sheet    game.SpriteSheet
	Brush    int // -1 erases
	target   *game.TileMap
	history  [][]edit
	stroke   []edit
	painting bool
	last     image.Point
	inside   bool
}

func (e *MapEditor) Undo() {
	if !e.painting && len(e.history) > 0 && e.target == e.Map {
		n := len(e.history) - 1
		e.restore(e.history[n])
		e.history[n] = nil
		e.history = e.history[:n]
	}
}
func (e *MapEditor) restore(changes []edit) {
	for i := len(changes) - 1; i >= 0; i-- {
		c := changes[i]
		e.target.Set(c.x, c.y, c.old)
	}
}
func (e *MapEditor) View(id string) *ui.Element {
	if e.target != e.Map {
		e.target = e.Map
		e.history = nil
		e.stroke = nil
		e.painting = false
	}
	if !e.Map.Valid() {
		return ui.Text(id, "Invalid tile map")
	}
	layout := func(r ui.Rect) (ui.Rect, float64) {
		k := min(r.W/float64(e.Map.Cols), r.H/float64(e.Map.Rows))
		w, h := k*float64(e.Map.Cols), k*float64(e.Map.Rows)
		return ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, k
	}
	canvas := ui.Canvas(id+"/grid", "Tile map", func(p *ui.Painter, r ui.Rect) {
		box, k := layout(r)
		p.Fill(box, p.Theme().Muted, 0)
		DrawMap(p, box, e.Map, e.Sheet, image.Point{}, k)
		if k >= 8 {
			for i := range e.Map.Cols + 1 {
				x := box.X + float64(i)*k
				p.Line(x, box.Y, x, box.Y+box.H, 1, p.Theme().Border)
			}
			for i := range e.Map.Rows + 1 {
				y := box.Y + float64(i)*k
				p.Line(box.X, y, box.X+box.W, y, 1, p.Theme().Border)
			}
		}
	}).Height(220).OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
		switch ev.Kind {
		case "cancel":
			e.restore(e.stroke)
			e.stroke = nil
			e.painting = false
			return
		case "down":
			e.inside = false
			e.painting = true
		case "move", "up":
			if !e.painting {
				return
			}
		default:
			return
		}
		box, k := layout(r)
		if box.Contains(ev.X, ev.Y) && e.Brush >= -1 && e.Brush < e.Sheet.Count() {
			x, y := int((ev.X-box.X)/k), int((ev.Y-box.Y)/k)
			if !e.inside {
				e.last = image.Pt(x, y)
			}
			dx, dy := x-e.last.X, y-e.last.Y
			steps := max(1, int(math.Abs(float64(dx))), int(math.Abs(float64(dy))))
			for i := 1; i <= steps; i++ {
				col, row := e.last.X+dx*i/steps, e.last.Y+dy*i/steps
				old := e.Map.At(col, row)
				if old != e.Brush && e.Map.Set(col, row, e.Brush) {
					e.stroke = append(e.stroke, edit{col, row, old})
				}
			}
			e.last = image.Pt(x, y)
			e.inside = true
		} else {
			e.inside = false
		}
		if ev.Kind == "up" {
			if len(e.stroke) > 0 {
				if len(e.history) == 64 {
					e.history[0] = nil
					e.history = e.history[1:]
				}
				e.history = append(e.history, e.stroke)
			}
			e.stroke = nil
			e.painting = false
		}
	})
	return ui.Column(id, canvas, ui.Row(id+"/tools",
		ui.Button(id+"/prev", "−", func() { e.Brush = max(-1, e.Brush-1) }),
		ui.Text(id+"/brush", fmt.Sprintf("Tile %d", e.Brush)),
		ui.Button(id+"/next", "+", func() { e.Brush = min(e.Sheet.Count()-1, e.Brush+1) }),
		ui.Button(id+"/erase", "Erase", func() { e.Brush = -1 }),
		ui.Button(id+"/undo", "Undo", e.Undo).Disabled(len(e.history) == 0)).Gap(6)).Gap(8)
}

// SceneEditor manipulates world transforms on the horizontal plane.
// Object bounds are local coordinates, in the same order as World.Objects.
type SceneEditor struct {
	World           *s.World
	Camera          s.Camera
	Bounds          []s.Bounds
	Selected        int
	renderer        s.WorldRenderer
	dragging        bool
	start, original s.Vec3
}

func (e *SceneEditor) View(id string) *ui.Element {
	if e.World == nil {
		return ui.Text(id, "No scene")
	}
	selected := func() bool { return e.Selected >= 0 && e.Selected < len(e.World.Objects) }
	size := func(r ui.Rect) (int, int) { return max(1, min(2048, int(r.W))), max(1, min(2048, int(r.H))) }
	canvas := ui.Canvas(id+"/view", "Scene editor", func(p *ui.Painter, r ui.Rect) {
		w, h := size(r)
		img, _, err := e.renderer.Render(*e.World, e.Camera, w, h)
		if err != nil {
			p.Text(r.X+8, r.Y+20, err.Error(), p.Theme().Danger)
			return
		}
		p.Image(r, img, 6)
		if selected() {
			v, ok := e.Camera.Project(e.World.Objects[e.Selected].Transform.Origin, w, h)
			if ok {
				x, y := r.X+r.W*v.X/float64(w), r.Y+r.H*v.Y/float64(h)
				p.Line(x-8, y, x+8, y, 2, p.Theme().Accent)
				p.Line(x, y-8, x, y+8, 2, p.Theme().Accent)
			}
		}
	}).Height(260).OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
		if ev.Kind == "cancel" {
			if e.dragging && selected() {
				e.World.Objects[e.Selected].Transform.Origin = e.original
			}
			e.dragging = false
			return
		}
		if ev.Kind == "up" {
			e.dragging = false
			return
		}
		w, h := size(r)
		ray, ok := e.Camera.ScreenRay((ev.X-r.X)*float64(w)/r.W, (ev.Y-r.Y)*float64(h)/r.H, w, h)
		if !ok {
			return
		}
		if ev.Kind == "down" {
			best := math.Inf(1)
			e.Selected = -1
			e.dragging = false
			for i, o := range e.World.Objects {
				if i >= len(e.Bounds) {
					break
				}
				if d, hit := ray.Intersect(e.Bounds[i].Transformed(o.Transform)); hit && d < best {
					e.Selected = i
					best = d
				}
			}
		}
		if !selected() || math.Abs(ray.Direction.Y) < 1e-6 {
			return
		}
		tr := &e.World.Objects[e.Selected].Transform
		t := (tr.Origin.Y - ray.Origin.Y) / ray.Direction.Y
		if t < 0 {
			return
		}
		point := ray.Origin.Add(ray.Direction.Scale(t))
		if ev.Kind == "down" {
			e.dragging = true
			e.start = point
			e.original = tr.Origin
		} else if ev.Kind == "move" && e.dragging {
			tr.Origin = e.original.Add(point.Sub(e.start))
		}
	})
	rotate := func(a float64) {
		if selected() {
			t := &e.World.Objects[e.Selected].Transform
			*t = t.Compose(s.RotationY(a))
		}
	}
	return ui.Column(id, canvas, ui.Row(id+"/tools",
		ui.Button(id+"/left", "↶", func() { rotate(-math.Pi / 12) }).Disabled(!selected()),
		ui.Button(id+"/right", "↷", func() { rotate(math.Pi / 12) }).Disabled(!selected()),
		ui.Text(id+"/selection", fmt.Sprintf("Object %d", e.Selected))).Gap(8)).Gap(8)
}
