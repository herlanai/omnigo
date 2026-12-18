package scene3d

import (
	"bytes"
	"image/color"
	"math"
	"testing"

	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
)

func TestShot(t *testing.T) {
	curve := func(a float64) Vec3 { return Vec3{X: math.Cos(a), Y: math.Sin(a)} }
	shade := func(_ int, n Vec3) color.NRGBA {
		if math.Abs(n.Dot(n)-1) > 1e-8 {
			t.Fatal("invalid normal")
		}
		return color.NRGBA{G: 200, A: 255}
	}
	tube, err := Tube(32, 8, .15, curve, shade)
	if err != nil || len(tube) != 512 {
		t.Fatal(len(tube), err)
	}
	if _, err = Tube(3, 3, 1, func(float64) Vec3 { return Vec3{} }, shade); err == nil {
		t.Fatal("degenerate curve")
	}
	shot := Shot{Width: 64, Height: 64, Scene: func(f animation.Frame) (Scene, error) {
		return Scene{Triangles: tube, Background: color.NRGBA{R: uint8(f.Position * 2)}}, nil
	}, Camera: func(f animation.Frame) Camera {
		cam := DefaultCamera()
		cam.Position.Z += f.Position
		return cam
	}}
	first, err := shot.Render(animation.Frame{})
	if err != nil {
		t.Fatal(err)
	}
	next, err := shot.Render(animation.Frame{Position: .5})
	if err != nil {
		t.Fatal(err)
	}
	if first.Pix[0] != 0 || next.Pix[0] != 1 || bytes.Count(first.Pix, []byte{200}) <= bytes.Count(next.Pix, []byte{200}) {
		t.Fatal("frame-dependent camera and geometry must sample independently")
	}
}
