package scene3d

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
)

func sampleWorld(t testing.TB) World {
	t.Helper()
	mesh, err := NewMesh([]Vec3{{X: -1, Y: -1}, {X: 1, Y: -1}, {X: .15, Y: 1}}, []Face{{[3]int{0, 1, 2}, color.NRGBA{240, 60, 20, 255}}})
	if err != nil {
		t.Fatal(err)
	}
	return World{Objects: []Object{{Mesh: mesh, Transform: Identity()}}, Background: color.NRGBA{B: 255}}
}

func TestSupersampledCoverage(t *testing.T) {
	world := sampleWorld(t)
	var r WorldRenderer
	img, stats, err := r.RenderSupersampled(world, DefaultCamera(), 61, 49)
	if err != nil || img.Rect != image.Rect(0, 0, 61, 49) || stats.InputTriangles != 1 {
		t.Fatal(stats, err)
	}
	// The fully transparent blue background should not tint the triangle.
	samples, edges := 0, 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			p := img.NRGBAAt(x, y)
			if p.A == 0 {
				continue
			}
			if p.R != 240 || p.G != 60 || p.B != 20 {
				t.Fatalf("background bled into (%d,%d): %v", x, y, p)
			}
			count := (int(p.A)*4 + 127) / 255
			if int(p.A) != (count*255+2)/4 {
				t.Fatalf("wrong sample weight: %v", p)
			}
			samples += count
			if p.A < 255 {
				edges++
			}
		}
	}
	if samples != stats.Pixels || edges == 0 {
		t.Fatalf("coverage %d, stats %+v, %d edge pixels", samples, stats, edges)
	}
}

func TestSupersampledWorldEffects(t *testing.T) {
	world := sampleWorld(t)
	sky := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	sky.SetNRGBA(0, 0, color.NRGBA{12, 70, 34, 255})
	world.Sky = &Skybox{sky, sky, sky, sky, sky, sky}
	world.Fog = &Fog{Near: 2, Far: 6, Color: color.NRGBA{240, 170, 100, 255}}
	camera := DefaultCamera()
	var r WorldRenderer
	const width, height = 65, 45
	full, stats, err := r.Render(world, camera, width*2, height*2)
	if err != nil {
		t.Fatal(err)
	}
	want := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			for ch := range 4 {
				sum := 0
				for dy := range 2 {
					for dx := range 2 {
						sum += int(full.Pix[full.PixOffset(2*x+dx, 2*y+dy)+ch])
					}
				}
				want.Pix[want.PixOffset(x, y)+ch] = byte((sum + 2) / 4)
			}
		}
	}
	world.Bloom = .7
	referenceBloom(want, world.Bloom)
	render := func() {
		got, samples, err := r.RenderSupersampled(world, camera, width, height)
		if err != nil || samples != stats || !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("sky, fog or bloom mismatch: %v %v", samples, err)
		}
	}
	render()
	if n := testing.AllocsPerRun(20, render); n != 0 {
		t.Fatalf("allocated %.1f times per frame", n)
	}
	// Resizing and switching back to the single-sample path must not reuse
	// stale rows, even if the internal raster size matches the previous one.
	if _, _, err := r.RenderSupersampled(world, camera, 1, 1); err != nil {
		t.Fatal(err)
	}
	plain, _, err := r.Render(world, camera, 2, 2)
	if err != nil || plain.Rect != image.Rect(0, 0, 2, 2) {
		t.Fatal("unexpected non-AA size", err)
	}
	render()
}

func TestSupersampleBudget(t *testing.T) {
	var r WorldRenderer
	for _, n := range []int{-1, 0, 1025, math.MaxInt} {
		for _, size := range [][2]int{{n, 1}, {1, n}} {
			if _, _, err := r.RenderSupersampled(World{}, DefaultCamera(), size[0], size[1]); err == nil {
				t.Fatal("accepted invalid size", size)
			}
		}
	}
	if _, _, err := r.RenderSupersampled(World{}, DefaultCamera(), 1024, 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.RenderSupersampled(World{}, Camera{}, 1, 1); err == nil {
		t.Fatal("accepted invalid camera")
	}
}

func BenchmarkWorldQuality(b *testing.B) {
	world := sampleWorld(b)
	world.Background = color.NRGBA{40, 60, 70, 255}
	world.Fog = &Fog{Near: 2, Far: 6, Color: color.NRGBA{240, 170, 100, 255}}
	world.Bloom = .7
	var r WorldRenderer
	camera := DefaultCamera()
	for _, name := range []string{"Native", "SSAA4x"} {
		b.Run(name, func(b *testing.B) {
			render := r.Render
			if name == "SSAA4x" {
				render = r.RenderSupersampled
			}
			if _, _, err := render(world, camera, 640, 360); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, _, err := render(world, camera, 640, 360); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
