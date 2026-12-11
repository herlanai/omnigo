package scene3d

import "math"

type CameraMode uint8

const (
	ThirdPerson CameraMode = iota
	FirstPerson
	FreeCamera
)

// Rig angles are radians. Yaw zero looks down -Z. Move is local right/up/forward displacement.
type Rig struct {
	Mode                            CameraMode
	Position                        Vec3
	Yaw, Pitch, Distance, EyeHeight float64
}

func (r *Rig) View(target, move Vec3) Camera {
	c := DefaultCamera()
	y, x := math.Sincos(r.Yaw)
	p, h := math.Sincos(max(-1.56, min(1.56, r.Pitch)))
	dir := Vec3{y * h, p, -x * h}
	eye := target.Add(Vec3{Y: r.EyeHeight})
	switch r.Mode {
	case FreeCamera:
		right := Vec3{x, 0, y}
		r.Position = r.Position.Add(right.Scale(move.X)).Add(right.Cross(dir).Scale(move.Y)).Add(dir.Scale(move.Z))
	case FirstPerson:
		r.Position = eye
	default:
		r.Position = eye.Sub(dir.Scale(max(.1, r.Distance)))
	}
	c.Position = r.Position
	c.Target = c.Position.Add(dir)
	return c
}
