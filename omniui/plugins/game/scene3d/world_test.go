package scene3d

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
	"time"
)

func TestWorld(t *testing.T) {
	ground, err := Terrain(2, 2, 8, make([]float64, 4), color.NRGBA{80, 120, 60, 255})
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMesh([]Vec3{{X: -1, Y: .3}, {X: 1, Y: .3}, {Y: 2}}, []Face{{[3]int{0, 1, 2}, color.NRGBA{255, 255, 255, 255}}})
	if err != nil {
		t.Fatal(err)
	}
	w := World{Objects: []Object{{ground, Identity(), false}, {m, Identity(), true}}}
	c := DefaultCamera()
	c.Position = Vec3{0, 2, 5}
	c.Target.Y = 1
	var r WorldRenderer
	var prev []byte
	check := func(name string) {
		img, stats, err := r.Render(w, c, 120, 90)
		if err != nil || stats.Pixels == 0 || bytes.Equal(prev, img.Pix) {
			t.Fatal(name, stats, err)
		}
		prev = append(prev[:0], img.Pix...)
	}
	check("base")
	sky := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	sky.SetNRGBA(0, 0, color.NRGBA{B: 99, A: 255})
	w.Sky = &Skybox{sky, sky, sky, sky, sky, sky}
	check("sky")
	w.Sun = &Light{Vec3{1, 2, 2}, .4, 1}
	check("light")
	w.Shadow = &Shadow{Color: color.NRGBA{A: 255}}
	check("shadow")
	w.Bloom = 2
	check("bloom")
	w.Fog = &Fog{1, 10, color.NRGBA{B: 255, A: 255}}
	check("fog")
	for _, mode := range []CameraMode{ThirdPerson, FirstPerson, FreeCamera} {
		rig := Rig{Mode: mode, EyeHeight: 1, Distance: 4}
		camera := rig.View(Vec3{X: 1}, Vec3{Z: 1})
		if _, _, _, _, err := camera.Basis(); err != nil {
			t.Fatal(err)
		}
		if camera.Position.Z != map[CameraMode]float64{ThirdPerson: 4, FirstPerson: 0, FreeCamera: -1}[mode] {
			t.Fatal(camera)
		}
	}
}
func TestCharacter(t *testing.T) {
	world := Physics{Gravity: Vec3{Y: -10}, Bodies: []RigidBody{
		{Collider: Collider{Vec3{10, .5, 10}}, Position: Vec3{Y: -.5}},
		{Collider: Collider{Vec3{.5, .5, .5}}, Position: Vec3{Y: 2}, InverseMass: 1},
	}}
	for range 100 {
		if err := world.Step(time.Second / 60); err != nil {
			t.Fatal(err)
		}
	}
	b := &world.Bodies[1]
	if !b.Grounded || math.Abs(b.Position.Y-.5) > 1e-6 {
		t.Fatal(b)
	}
	c := CharacterController{Speed: 4, JumpSpeed: 6}
	c.Drive(b, 1, 1, true)
	if err := world.Step(time.Second / 60); err != nil {
		t.Fatal(err)
	}
	if b.Grounded || b.Position.Y <= .5 || math.Abs(math.Hypot(b.Velocity.X, b.Velocity.Z)-4) > 1e-6 {
		t.Fatal(b)
	}
}
func TestAnimation(t *testing.T) {
	bind := Identity()
	zero := make([]JointPose, 2)
	end := []JointPose{{Offset: Vec3{X: 2}}, {Rotation: [4]float64{0, 0, 1, 0}}}
	a := Animator{Bones: []Bone{{-1, bind}, {0, bind}}, States: map[string]Motion{
		"idle": {[]Keyframe{{0, zero}, {time.Second, zero}}, true},
		"wave": {[]Keyframe{{0, zero}, {time.Second, end}}, true},
	}}
	if a.Play("idle") != nil || a.Play("wave") != nil {
		t.Fatal("play")
	}
	palette, err := a.Advance(1500 * time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := NewMesh([]Vec3{{X: 1}}, nil)
	var sk Skinner
	out, err := sk.Deform(m, []Influence{{Joint: [4]int{1}, Weight: [4]float64{1}}}, palette)
	if err != nil || out.vertices[0].Sub(Vec3{1, 1, 0}).Dot(out.vertices[0].Sub(Vec3{1, 1, 0})) > 1e-10 {
		t.Fatal(out, err)
	}
	if a.Play("missing") == nil || a.State() != "wave" {
		t.Fatal("invalid transition")
	}
}
