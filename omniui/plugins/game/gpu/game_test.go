package gamegpu

import (
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"image"
	"image/color"
	"math"
	"os"
	"testing"
)

func TestInvalid(t *testing.T) {
	r := Renderer{meshes: []span{{0, 3}}, atlas: image.Rect(0, 0, 8, 8)}
	for _, f := range []Frame{
		{}, {Width: 1, Height: 1, Batches: []Batch{{Mesh: -1}}},
		{Width: 1, Height: 1, Batches: []Batch{{Instances: []s.Transform{s.Identity()}}}},
		{Width: 1, Height: 1, Sprites: []Sprite{{Source: image.Rect(0, 0, 9, 1), Width: 1, Height: 1}}},
		{Width: 1, Height: 1, Sprites: []Sprite{{Source: r.atlas, Width: 1, Height: 1, X: float32(math.NaN())}}},
	} {
		if _, err := r.prepare(f); err == nil {
			t.Fatal(f)
		}
	}
	if _, err := Open(nil, &image.NRGBA{Rect: r.atlas}); err == nil {
		t.Fatal("short atlas")
	}
}
func native(t testing.TB) {
	t.Helper()
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("set OMNIGO_NATIVE_TEST=1 for Metal")
	}
}
func TestMetal(t *testing.T) {
	native(t)
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	meshes := []*s.Mesh{}
	for _, c := range []color.NRGBA{red, blue} {
		m, err := s.NewMesh([]s.Vec3{{X: -1, Y: -1}, {X: 1, Y: -1}, {Y: 1}}, []s.Face{{Vertices: [3]int{0, 1, 2}, Color: c}})
		if err != nil {
			t.Fatal(err)
		}
		meshes = append(meshes, m)
	}
	a := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	a.SetNRGBA(3, 2, color.NRGBA{G: 255, A: 128})
	a.SetNRGBA(4, 2, blue)
	atlas := a.SubImage(image.Rect(3, 2, 5, 3)).(*image.NRGBA)
	r, err := Open(meshes, atlas)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	a.SetNRGBA(3, 2, blue)
	near := s.Identity()
	near.Origin.Z = 1
	f := Frame{Width: 64, Height: 64, Background: color.RGBA{R: 11, G: 23, B: 46, A: 255}, Camera: s.DefaultCamera(), Batches: []Batch{{0, []s.Transform{near}}, {1, []s.Transform{s.Identity()}}}}
	check := func(x, y int, c color.NRGBA) {
		t.Helper()
		img, err := r.Render(f)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.NRGBAAt(x, y); got != c {
			t.Fatalf("(%d,%d) got %v want %v", x, y, got, c)
		}
	}
	check(0, 0, color.NRGBA{11, 23, 46, 255})
	check(32, 32, red)
	f.Batches[0], f.Batches[1] = f.Batches[1], f.Batches[0]
	check(32, 32, red)
	f.Sprites = []Sprite{{Source: atlas.Bounds(), X: 32, Y: 32, Width: 12, Height: 6}}
	check(30, 32, color.NRGBA{127, 128, 0, 255})
	check(34, 32, blue)
	f.Width = 96
	f.Batches = nil
	f.Sprites[0].Rotation = math.Pi / 2
	check(32, 35, blue)
	r.Close()
	if _, err := r.Render(f); err == nil {
		t.Fatal("render after close")
	}
}

// Rasterizers can disagree on boundary pixels (Metal uses a top-left
// fill rule). Compare the whole frame, with room for subpixel rounding.
func TestMovingCamera(t *testing.T) {
	native(t)
	m, err := s.NewMesh([]s.Vec3{{X: -1, Y: -1}, {X: 1, Y: -1}, {Y: 1, Z: .35}}, []s.Face{{Vertices: [3]int{0, 1, 2}, Color: color.NRGBA{21, 190, 225, 255}}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Open([]*s.Mesh{m}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var cpu s.Renderer
	f := Frame{Width: 320, Height: 180, Camera: s.DefaultCamera()}
	for i := range 8 {
		f.Camera.Position = s.Vec3{X: float64(i) * .17, Y: .5, Z: 2}
		t1, t2 := s.RotationY(float64(i)*.2), s.RotationY(-.3)
		t1.Origin.X = -.85
		t2.Origin.X = 1.2
		f.Batches = []Batch{{0, []s.Transform{t1, t2}}}
		scene := s.Scene{Background: color.NRGBA{A: 255}, Triangles: m.AppendTo(m.AppendTo(nil, t1), t2)}
		expected, stats, err := cpu.Render(scene, f.Camera, f.Width, f.Height)
		if err != nil || stats.Pixels == 0 {
			t.Fatal(err, stats)
		}
		actual, err := r.Render(f)
		if err != nil {
			t.Fatal(err)
		}
		diff := 0
		for j, c := range actual.Pix {
			if c != expected.Pix[j] {
				diff++
			}
		}
		if diff > len(actual.Pix)/1000 {
			t.Fatalf("frame %d: %d mismatched channels", i, diff)
		}
	}
}

func TestMaterialStream(t *testing.T) {
	native(t)
	atlas := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	atlas.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	stream, err := OpenStream(`fragment float4 material(StreamPixel p [[stage_in]], texture2d<float> atlas [[texture(0)]]) {
		return atlas.read(uint2(0)) * p.color;
	}`, atlas)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	vertices := []StreamVertex{
		{Position: [4]float32{-1, -1}, Color: [4]float32{1, 1, 1, 1}},
		{Position: [4]float32{1, -1}, Color: [4]float32{1, 1, 1, 1}},
		{Position: [4]float32{0, 1}, Color: [4]float32{1, 1, 1, 1}},
	}
	for _, size := range []int{64, 96} {
		frame, err := stream.Render(s.DefaultCamera(), size, size, vertices)
		if err != nil {
			t.Fatal(err)
		}
		if frame.NRGBAAt(size/2, size/2).R != 255 || frame.NRGBAAt(0, 0).R != 0 {
			t.Fatal("texture or projection failed")
		}
	}
	vertices[0].Position[0] = float32(math.NaN())
	if _, err := stream.Render(s.DefaultCamera(), 64, 64, vertices); err == nil {
		t.Fatal("accepted invalid triangle")
	}
	stream.Close()
	if _, err := stream.Render(s.DefaultCamera(), 64, 64, vertices); err == nil {
		t.Fatal("render after close")
	}
}
