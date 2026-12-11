package gameui

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"image"
	"image/color"
	"testing"
)

func TestEditors(t *testing.T) {
	for _, dark := range []bool{true, false} {
		surface, err := ui.NewSurface(400, 340, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer surface.Close()
		mount := func(el *ui.Element) {
			if err := surface.Mount(el); err != nil {
				t.Fatal(err)
			}
			if _, err := surface.Render(); err != nil {
				t.Fatal(err)
			}
		}
		send := func(kind string, x, y float64) {
			if err := surface.Pointer(ui.PointerEvent{Kind: kind, X: x, Y: y}); err != nil {
				t.Fatal(err)
			}
		}
		m, _ := game.NewTileMap(2, 2)
		ed := MapEditor{Map: m, Sheet: game.SpriteSheet{Atlas: image.NewNRGBA(image.Rect(0, 0, 1, 1)), Cell: image.Pt(1, 1)}}
		mount(ed.View("map"))
		send("down", 110, 20)
		send("move", 250, 20)
		send("up", 250, 20)
		if m.At(0, 0) != 0 || m.At(1, 0) != 0 {
			t.Fatal(m)
		}
		ed.Undo()
		if m.At(0, 0) != -1 || m.At(1, 0) != -1 {
			t.Fatal(m)
		}
		send("down", 110, 20)
		mount(ed.View("map").Disabled(true))
		if m.At(0, 0) != -1 {
			t.Fatal("cancel")
		}
		mesh, _ := s.Terrain(2, 2, 1, []float64{0, 0, 0, 0}, color.NRGBA{A: 255})
		world := s.World{Objects: []s.Object{{Mesh: mesh, Transform: s.Identity()}}}
		scene := SceneEditor{World: &world, Camera: s.DefaultCamera(), Selected: -1, Bounds: []s.Bounds{{Min: s.Vec3{X: -.5, Y: -.5, Z: -.5}, Max: s.Vec3{X: .5, Y: .5, Z: .5}}}}
		scene.Camera.Position.Y = 2
		mount(scene.View("scene"))
		send("down", 200, 130)
		send("move", 230, 130)
		send("up", 230, 130)
		if scene.Selected != 0 || world.Objects[0].Transform.Origin.X <= 0 {
			t.Fatal(scene.Selected, world.Objects[0])
		}
		mount(scene.View("scene").ReadOnly(true))
		send("down", 10, 10)
		send("up", 10, 10)
		if scene.Selected != 0 {
			t.Fatal("read-only selection")
		}
	}
}
