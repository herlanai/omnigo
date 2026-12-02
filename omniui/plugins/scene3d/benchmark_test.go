package scene3d

import (
	"image/color"
	"testing"
)

func BenchmarkRender720p(b *testing.B) {
	for _, mode := range []string{"Visible", "Offscreen", "Crossing", "Fill"} {
		b.Run(mode, func(b *testing.B) {
			scene := Scene{Background: color.NRGBA{7, 9, 11, 255}}
			for i := range 10000 {
				x := float64(i%100)/32 - 1.6
				y := float64(i/100)/48 - 1
				size := .018
				switch mode {
				case "Offscreen":
					x += 20
				case "Crossing":
					x = 3.075 + float64(i%7)*.001
				case "Fill":
					size = 4
				}
				scene.Triangles = append(scene.Triangles, Triangle{Vec3{x, y, 0}, Vec3{x + size, y, 0}, Vec3{x, y + size, 0}, color.NRGBA{210, 100, 50, 255}})
				if mode == "Fill" && i == 7 {
					break
				}
			}
			var r Renderer
			camera := DefaultCamera()
			if _, _, err := r.Render(scene, camera, 1280, 720); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, _, err := r.Render(scene, camera, 1280, 720); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// A moving camera looks across a grid extending past all four viewport edges.
func BenchmarkWorld1080p(b *testing.B) {
	scene := Scene{Background: color.NRGBA{17, 24, 38, 255}}
	for z := range 100 {
		for x := range 500 {
			origin := Vec3{float64(x-250) * .15, 0, float64(z-50) * .15}
			a := origin.Add(Vec3{X: .12})
			c := origin.Add(Vec3{Z: .12})
			d := origin.Add(Vec3{X: .12, Z: .12})
			tint := color.NRGBA{uint8(100 + x%128), uint8(72 + z), 94, 255}
			scene.Triangles = append(scene.Triangles, Triangle{origin, a, c, tint}, Triangle{a, d, c, tint})
		}
	}
	camera := DefaultCamera()
	camera.Position = Vec3{0, 3, 5}
	var r Renderer
	if _, stats, err := r.Render(scene, camera, 1920, 1080); err != nil || stats.Pixels == 0 {
		b.Fatal(stats, err)
	}
	frame := 0
	b.ReportAllocs()
	for b.Loop() {
		camera.Position.X = float64(frame%64) / 64
		camera.Target.X = camera.Position.X
		if _, _, err := r.Render(scene, camera, 1920, 1080); err != nil {
			b.Fatal(err)
		}
		frame++
	}
}
