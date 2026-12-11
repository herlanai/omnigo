package scene3d

import (
	"image/color"
	"math"
	"testing"
)

func TestMeshInstanceAndRendererReuse(t *testing.T) {
	verts := []Vec3{{X: -1, Y: -1}, {X: 1, Y: -1}, {Y: 1}}
	faces := []Face{{[3]int{0, 1, 2}, color.NRGBA{255, 0, 0, 255}}}
	mesh, err := NewMesh(verts, faces)
	if err != nil {
		t.Fatal(err)
	}
	verts[0] = Vec3{}
	faces[0].Vertices[2] = 3
	if _, err = NewMesh(verts, faces); err == nil {
		t.Fatal("accepted invalid index")
	}
	parent := RotationY(math.Pi / 2)
	parent.Origin = Vec3{X: 3}
	child := Identity()
	child.Origin = Vec3{Z: 1}
	if p := parent.Compose(child).Apply(Vec3{}); math.Abs(p.X-4) > 1e-9 {
		t.Fatal(p)
	}
	tris := mesh.AppendTo(nil, Identity())
	if tris[0].A.X != -1 {
		t.Fatal(tris)
	}
	var r Renderer
	img, stats, err := r.Render(Scene{Triangles: tris}, DefaultCamera(), 48, 48)
	if err != nil || stats.Pixels == 0 {
		t.Fatal(stats, err)
	}
	tris[0].Color = color.NRGBA{G: 255, A: 255}
	img2, _, err := r.Render(Scene{Triangles: tris}, DefaultCamera(), 48, 48)
	if err != nil || img != img2 || img.NRGBAAt(24, 24).G != 255 {
		t.Fatal("stale frame", err)
	}
	box := Bounds{Vec3{-2, -1, -.5}, Vec3{2, 1, .5}}.Transformed(parent)
	if math.Abs(box.Min.X-2.5) > 1e-9 || math.Abs(box.Max.Z-2) > 1e-9 || !box.Overlaps(box) || box.Overlaps(Bounds{}) {
		t.Fatal(box)
	}
}
