package gamegpu_test

import (
	"image"
	"image/color"
	"os"
	"testing"
	"time"

	"github.com/herlanai/omnigo/omniui/plugins/game"
	"github.com/herlanai/omnigo/omniui/plugins/game/gpu"
	"github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

// Two instances of one mesh with an animated screen-space marker.
// In a window keep the renderer in the factory and call Close at teardown.
func TestMixedFrame(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("requires Metal")
	}
	mesh, err := scene3d.NewMesh(
		[]scene3d.Vec3{{X: -.4, Y: -.4}, {X: .4, Y: -.4}, {Y: .4}},
		[]scene3d.Face{{Vertices: [3]int{0, 1, 2}, Color: color.NRGBA{R: 255, A: 255}}},
	)
	if err != nil {
		t.Fatal(err)
	}
	atlas := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	atlas.SetNRGBA(0, 0, color.NRGBA{B: 255, A: 255})
	atlas.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	clip, err := game.NewClip([]game.Cel{
		{Source: image.Rect(0, 0, 1, 1), Duration: time.Second},
		{Source: image.Rect(1, 0, 2, 1), Duration: time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := gamegpu.Open([]*scene3d.Mesh{mesh}, atlas)
	if err != nil {
		t.Fatal(err)
	}
	defer renderer.Close()
	instances := []scene3d.Transform{scene3d.Identity(), scene3d.Identity()}
	instances[0].Origin.X = -.7
	instances[1].Origin.X = .7
	frame := gamegpu.Frame{Width: 320, Height: 180, Camera: scene3d.DefaultCamera(),
		Batches: []gamegpu.Batch{{Mesh: 0, Instances: instances}},
		Sprites: []gamegpu.Sprite{{Width: 8, Height: 8}},
	}
	for tick := range 2 {
		p, visible := frame.Camera.Project(instances[1].Origin, frame.Width, frame.Height)
		if !visible {
			t.Fatal("marker outside view")
		}
		marker := &frame.Sprites[0]
		marker.X, marker.Y = float32(p.X), float32(p.Y)
		marker.Source, _ = clip.Sample(time.Duration(tick)*time.Second, true)
		img, err := renderer.Render(frame)
		if err != nil {
			t.Fatal(err)
		}
		if img.NRGBAAt(124, 90).R != 255 || img.NRGBAAt(196, 99).R != 255 || img.NRGBAAt(196, 90) != atlas.NRGBAAt(tick, 0) {
			t.Fatal("missing mesh or misplaced animation")
		}
	}
}
