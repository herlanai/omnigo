package scene3d

import "math"

// Ray uses world coordinates. Direction is normalized by ScreenRay.
type Ray struct{ Origin, Direction Vec3 }

// ScreenRay unprojects a top-left-origin screen position. For a pixel's
// center pass its index plus 0.5. The ray starts at the eye, before Near.
func (c Camera) ScreenRay(x, y float64, width, height int) (Ray, bool) {
	right, up, forward, t, err := c.Basis()
	if err != nil || width <= 0 || height <= 0 || !finite(x) || !finite(y) {
		return Ray{}, false
	}
	dx := (2*x - float64(width)) * t / float64(height)
	dy := (float64(height) - 2*y) * t / float64(height)
	d := forward.Add(right.Scale(dx)).Add(up.Scale(dy)).unit()
	if !valid(d) || d.Dot(d) == 0 {
		return Ray{}, false
	}
	return Ray{c.Position, d}, true
}

// Project returns continuous screen coordinates and camera-space depth.
// The boolean is true only inside the six clipping planes.
func (c Camera) Project(p Vec3, width, height int) (Vec3, bool) {
	right, up, forward, t, err := c.Basis()
	if err != nil || width <= 0 || height <= 0 || !valid(p) {
		return Vec3{}, false
	}
	v := p.Sub(c.Position)
	z := v.Dot(forward)
	if !finite(z) || z < c.Near || z > c.Far {
		return Vec3{}, false
	}
	scale := float64(height) / (2 * t * z)
	x, y := float64(width)/2+v.Dot(right)*scale, float64(height)/2-v.Dot(up)*scale
	return Vec3{x, y, z}, x >= 0 && x <= float64(width) && y >= 0 && y <= float64(height)
}

// Intersect returns the nearest nonnegative ray parameter inside an AABB.
// Touching the boundary counts as a hit. An origin inside returns zero.
func (r Ray) Intersect(b Bounds) (float64, bool) {
	if !valid(r.Origin) || !valid(r.Direction) || r.Direction == (Vec3{}) || !valid(b.Min) || !valid(b.Max) {
		return 0, false
	}
	lo, hi := 0., math.Inf(1)
	for _, axis := range [3][4]float64{
		{r.Origin.X, r.Direction.X, b.Min.X, b.Max.X},
		{r.Origin.Y, r.Direction.Y, b.Min.Y, b.Max.Y},
		{r.Origin.Z, r.Direction.Z, b.Min.Z, b.Max.Z},
	} {
		o, d, a, z := axis[0], axis[1], axis[2], axis[3]
		if a > z {
			return 0, false
		}
		if d == 0 {
			if o < a || o > z {
				return 0, false
			}
			continue
		}
		t0, t1 := (a-o)/d, (z-o)/d
		lo = max(lo, min(t0, t1))
		hi = min(hi, max(t0, t1))
		if hi < lo {
			return 0, false
		}
	}
	return lo, finite(lo)
}

// AtY intersects the forward ray with a horizontal plane. It also works
// outside the camera's clipping range, for example when dragging offscreen.
// Parallel rays, including ones lying in the plane, have no unique hit.
func (r Ray) AtY(y float64) (Vec3, bool) {
	if !valid(r.Origin) || !valid(r.Direction) || !finite(y) || r.Direction.Y == 0 {
		return Vec3{}, false
	}
	t := (y - r.Origin.Y) / r.Direction.Y
	if t < 0 || !finite(t) {
		return Vec3{}, false
	}
	p := r.Origin.Add(r.Direction.Scale(t))
	if !valid(p) {
		return Vec3{}, false
	}
	p.Y = y
	return p, true
}
