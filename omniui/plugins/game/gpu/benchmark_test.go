package gamegpu

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

// Match the geometry and 64 camera positions of scene3d.BenchmarkWorld1080p.
// Static upload is outside the measurement. Pixel readback is included.
func BenchmarkWorld(b *testing.B) {
	native(b)
	var v []s.Vec3
	var faces []s.Face
	for z := range 100 {
		for x := range 500 {
			p := s.Vec3{X: float64(x-250) * .15, Z: float64(z-50) * .15}
			i := len(v)
			v = append(v, p, p.Add(s.Vec3{X: .12}), p.Add(s.Vec3{Z: .12}), p.Add(s.Vec3{X: .12, Z: .12}))
			c := color.NRGBA{uint8(100 + x%128), uint8(72 + z), 94, 255}
			faces = append(faces, s.Face{Vertices: [3]int{i, i + 1, i + 2}, Color: c}, s.Face{Vertices: [3]int{i + 1, i + 3, i + 2}, Color: c})
		}
	}
	mesh, err := s.NewMesh(v, faces)
	if err != nil {
		b.Fatal(err)
	}
	frame := Frame{Width: 1920, Height: 1080, Background: color.RGBA{17, 24, 38, 255}, Camera: s.DefaultCamera(), Batches: []Batch{{0, []s.Transform{s.Identity()}}}}
	frame.Camera.Position = s.Vec3{Y: 3, Z: 5}
	b.Run("CPU", func(b *testing.B) {
		var r s.Renderer
		scene := s.Scene{Triangles: mesh.AppendTo(nil, s.Identity()), Background: color.NRGBA{17, 24, 38, 255}}
		measure(b, frame, func(f Frame) (*image.NRGBA, error) {
			img, _, err := r.Render(scene, f.Camera, f.Width, f.Height)
			return img, err
		})
	})
	b.Run("Metal", func(b *testing.B) {
		r, err := Open([]*s.Mesh{mesh}, nil)
		if err != nil {
			b.Fatal(err)
		}
		defer r.Close()
		measure(b, frame, r.Render)
	})
}

func BenchmarkSprites(b *testing.B) {
	native(b)
	atlas := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for i := range atlas.Pix {
		atlas.Pix[i] = 192
	}
	r, err := Open(nil, atlas)
	if err != nil {
		b.Fatal(err)
	}
	defer r.Close()
	frame := Frame{Width: 1920, Height: 1080}
	for i := range 10000 {
		frame.Sprites = append(frame.Sprites, Sprite{Source: atlas.Bounds(), X: float32(i%100) * 19, Y: float32(i/100) * 10, Width: 16, Height: 16, Rotation: float32(i) * .01})
	}
	measure(b, frame, r.Render)
}

func measure(b *testing.B, f Frame, render func(Frame) (*image.NRGBA, error)) {
	img, err := render(f)
	if err != nil {
		b.Fatal(err)
	}
	if img.NRGBAAt(960, 540).R == f.Background.R {
		b.Fatal("missing center geometry")
	}
	var samples []time.Duration
	b.ReportAllocs()
	i := 0
	samples = make([]time.Duration, 0, 1024)
	for b.Loop() {
		f.Camera.Position.X = float64(i%64) / 64
		f.Camera.Target.X = f.Camera.Position.X
		start := time.Now()
		if _, err := render(f); err != nil {
			b.Fatal(err)
		}
		samples = append(samples, time.Since(start))
		i++
	}
	slices.Sort(samples)
	b.ReportMetric(float64(samples[(len(samples)-1)*95/100])/1e6, "ms-p95")
}
