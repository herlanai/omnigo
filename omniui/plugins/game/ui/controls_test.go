package gameui

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"image"
	"image/color"
	"testing"
	"time"
)

func TestControls(t *testing.T) {
	for _, dark := range []bool{false, true} {
		surface, err := ui.NewSurface(300, 300, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer surface.Close()
		mount := func(e *ui.Element) {
			t.Helper()
			if err := surface.Mount(e); err != nil {
				t.Fatal(err)
			}
		}
		pointer := func(kind string, x, y float64) {
			t.Helper()
			if err := surface.Pointer(ui.PointerEvent{Kind: kind, X: x, Y: y}); err != nil {
				t.Fatal(err)
			}
		}
		var stick Stick
		mount(stick.View("stick", "Move", nil))
		b, _ := surface.Bounds("stick")
		pointer("down", b.X+b.W/2, b.Y+b.H/2)
		pointer("move", 500, b.Y+b.H/2)
		if stick.Value().X != 1 {
			t.Fatal(stick.Value())
		}
		mount(stick.View("stick", "Move", nil).Disabled(true))
		if stick.Value() != (game.Point{}) {
			t.Fatal("capture lost")
		}
		pointer("down", 10, 10)
		if stick.Value() != (game.Point{}) {
			t.Fatal("disabled")
		}
		m, err := s.NewMesh([]s.Vec3{{X: 20}, {X: 22}, {X: 21, Y: 1}}, []s.Face{{Vertices: [3]int{0, 1, 2}, Color: color.NRGBA{R: 255, A: 255}}})
		if err != nil {
			t.Fatal(err)
		}
		var v Viewer
		if err := v.SetMesh(m); err != nil {
			t.Fatal(err)
		}
		mount(v.View("view", "Model"))
		if _, err = surface.Render(); err != nil || v.frame == nil || v.frame.NRGBAAt(150, 145).R == 0 {
			t.Fatal("fitted preview", err)
		}
		frame := v.frame
		pointer("down", 100, 100)
		pointer("move", 140, 120)
		pointer("up", 140, 120)
		if v.yaw == 0 || v.dragging || v.frame != nil {
			t.Fatal("orbit")
		}
		mount(v.View("view", "Model"))
		if _, err = surface.Render(); err != nil || frame != v.frame {
			t.Fatal("frame reuse")
		}
		v.Reset()
		mount(v.View("view", "Model").ReadOnly(true))
		pointer("down", 100, 100)
		pointer("move", 140, 120)
		pointer("up", 140, 120)
		if v.yaw != 0 {
			t.Fatal("read-only")
		}
		atlas := image.NewNRGBA(image.Rect(0, 0, 2, 1))
		atlas.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
		clip, _ := game.NewClip([]game.Cel{{Source: image.Rect(0, 0, 1, 1), Duration: 1}, {Source: image.Rect(1, 0, 2, 1), Duration: 1}})
		mount(Sprite("sprite", "Sprite", atlas, clip, func() time.Duration { return 1 }))
		img, err := surface.Render()
		if err != nil {
			t.Fatal(err)
		}
		b, _ = surface.Bounds("sprite")
		if img.RGBAAt(int(b.X+b.W/2), int(b.Y+b.H/2)).G != 255 {
			t.Fatal("wrong frame")
		}
	}
}
