// Package scene3d is an optional CPU triangle renderer with perspective,
// six-plane clipping and depth testing. It is not a GPU engine.
package scene3d

import (
	"errors"
	"image"
	"image/color"
	"math"
)

type Vec3 struct{ X, Y, Z float64 }

func (a Vec3) Add(b Vec3) Vec3      { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec3) Sub(b Vec3) Vec3      { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a Vec3) Scale(v float64) Vec3 { return Vec3{a.X * v, a.Y * v, a.Z * v} }
func (a Vec3) Dot(b Vec3) float64   { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a Vec3) Cross(b Vec3) Vec3 {
	return Vec3{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X}
}
func (a Vec3) unit() Vec3 {
	n := math.Sqrt(a.Dot(a))
	if n == 0 {
		return Vec3{}
	}
	return a.Scale(1 / n)
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func valid(v Vec3) bool     { return finite(v.X) && finite(v.Y) && finite(v.Z) }

type Camera struct {
	Position, Target, Up Vec3
	FOV, Near, Far       float64
}

func DefaultCamera() Camera {
	return Camera{Position: Vec3{0, 0, 3}, Target: Vec3{}, Up: Vec3{0, 1, 0}, FOV: math.Pi / 3, Near: .1, Far: 100}
}

type Triangle struct {
	A, B, C Vec3
	Color   color.NRGBA
}
type Scene struct {
	Triangles     []Triangle
	Background    color.NRGBA
	CullBackfaces bool
}
type Stats struct{ InputTriangles, ClippedTriangles, Pixels int }

func Render(scene Scene, c Camera, width, height int) (*image.NRGBA, Stats, error) {
	return new(Renderer).Render(scene, c, width, height)
}

// Renderer reuses its color and depth buffers. The returned image is valid until
// the next render. Use a separate Renderer for each concurrently drawn view.
type Renderer struct {
	target *image.NRGBA
	depth  []float64
}

func (r *Renderer) Render(scene Scene, c Camera, width, height int) (*image.NRGBA, Stats, error) {
	var stats Stats
	if width < 1 || height < 1 || width > 2048 || height > 2048 || len(scene.Triangles) > 1000000 {
		return nil, stats, errors.New("scene3d: render budget exceeded")
	}
	right, up, forward, tangent, err := c.Basis()
	if err != nil {
		return nil, stats, err
	}
	aspect := float64(width) / float64(height)
	bounds := image.Rect(0, 0, width, height)
	if r.target == nil || r.target.Rect != bounds {
		r.target = image.NewNRGBA(bounds)
		r.depth = make([]float64, width*height)
	} else {
		clear(r.depth)
	}
	out, depth := r.target, r.depth
	// Repeat one four-byte NRGBA pixel using bulk copies.
	pixels := out.Pix
	bg := scene.Background
	pixels[0], pixels[1], pixels[2], pixels[3] = bg.R, bg.G, bg.B, bg.A
	for filled := 4; filled < len(pixels); filled *= 2 {
		copy(pixels[filled:], pixels[:filled])
	}
	frustum := clipVolume{near: c.Near, far: c.Far, tangent: tangent, aspect: aspect}
	view := func(v Vec3) Vec3 { v = v.Sub(c.Position); return Vec3{v.Dot(right), v.Dot(up), v.Dot(forward)} }
	project := func(v Vec3) Vec3 {
		return Vec3{(v.X/(v.Z*tangent*aspect) + 1) * float64(width) / 2, (1 - v.Y/(v.Z*tangent)) * float64(height) / 2, 1 / v.Z}
	}
	for _, triangle := range scene.Triangles {
		if !valid(triangle.A) || !valid(triangle.B) || !valid(triangle.C) {
			return nil, stats, errors.New("scene3d: nonfinite vertex")
		}
		stats.InputTriangles++
		var storage [2][9]Vec3 // A convex triangle gains at most one vertex per plane.
		polygon := storage[0][:3]
		polygon[0], polygon[1], polygon[2] = view(triangle.A), view(triangle.B), view(triangle.C)
		aMask, bMask, cMask := frustum.outside(polygon[0]), frustum.outside(polygon[1]), frustum.outside(polygon[2])
		if aMask&bMask&cMask != 0 {
			continue
		}
		if planes := aMask | bMask | cMask; planes != 0 {
			scratch := storage[1][:0]
			for plane := 0; plane < 6 && len(polygon) > 0; plane++ {
				if planes&(1<<plane) == 0 {
					continue
				}
				clipped := frustum.clip(polygon, scratch, plane)
				scratch, polygon = polygon[:0], clipped
			}
		}
		for i := 1; i+1 < len(polygon); i++ {
			a, b, c := project(polygon[0]), project(polygon[i]), project(polygon[i+1])
			stats.ClippedTriangles++
			edge := func(a, b Vec3, x, y float64) float64 { return (b.X-a.X)*(y-a.Y) - (b.Y-a.Y)*(x-a.X) }
			area := edge(a, b, c.X, c.Y)
			if math.Abs(area) < 1e-12 || !finite(area) || (scene.CullBackfaces && area >= 0) {
				continue
			}
			x0, x1 := max(0, int(math.Floor(min(a.X, b.X, c.X)))), min(width-1, int(math.Ceil(max(a.X, b.X, c.X))))
			y0, y1 := max(0, int(math.Floor(min(a.Y, b.Y, c.Y)))), min(height-1, int(math.Ceil(max(a.Y, b.Y, c.Y))))
			for y := y0; y <= y1; y++ {
				lo, hi := x0, x1
				// For wide triangles restrict testing to the intersection with this
				// scanline. Keep an extra pixel at each end for rounding at edges.
				if x1-x0 >= 48 {
					lo, hi = scanSpan(a, b, c, float64(y)+.5, x0, x1)
				}
				for x := lo; x <= hi; x++ {
					px, py := float64(x)+.5, float64(y)+.5
					wa, wb, wc := edge(b, c, px, py)/area, edge(c, a, px, py)/area, edge(a, b, px, py)/area
					if wa < 0 || wb < 0 || wc < 0 {
						continue
					}
					z := wa*a.Z + wb*b.Z + wc*c.Z
					at := y*width + x
					if z > depth[at] {
						depth[at] = z
						out.SetNRGBA(x, y, triangle.Color)
						stats.Pixels++
					}
				}
			}
		}
	}
	return out, stats, nil
}

type clipVolume struct{ near, far, tangent, aspect float64 }

// Bit positions follow the clipping order: near, far, left, right, bottom, top.
func (f clipVolume) outside(p Vec3) uint8 {
	y := p.Z * f.tangent
	x := y * f.aspect
	var mask uint8
	if p.Z < f.near {
		mask |= 1
	}
	if p.Z > f.far {
		mask |= 2
	}
	if p.X < -x {
		mask |= 4
	}
	if p.X > x {
		mask |= 8
	}
	if p.Y < -y {
		mask |= 16
	}
	if p.Y > y {
		mask |= 32
	}
	return mask
}

func (f clipVolume) distance(p Vec3, plane int) float64 {
	switch plane {
	case 0:
		return p.Z - f.near
	case 1:
		return f.far - p.Z
	case 2:
		return p.Z*f.tangent*f.aspect + p.X
	case 3:
		return p.Z*f.tangent*f.aspect - p.X
	case 4:
		return p.Z*f.tangent + p.Y
	default:
		return p.Z*f.tangent - p.Y
	}
}

func (f clipVolume) clip(polygon, dst []Vec3, plane int) []Vec3 {
	prev := polygon[len(polygon)-1]
	pd := f.distance(prev, plane)
	for _, current := range polygon {
		cd := f.distance(current, plane)
		if (pd >= 0) != (cd >= 0) {
			dst = append(dst, prev.Add(current.Sub(prev).Scale(pd/(pd-cd))))
		}
		if cd >= 0 {
			dst = append(dst, current)
		}
		prev, pd = current, cd
	}
	return dst
}

func scanSpan(a, b, c Vec3, y float64, lo, hi int) (int, int) {
	left, right := float64(hi+1), float64(lo-1)
	for _, v := range [3]Vec3{b, c, a} {
		if y >= min(a.Y, v.Y) && y <= max(a.Y, v.Y) {
			if a.Y == v.Y {
				left = min(left, a.X, v.X)
				right = max(right, a.X, v.X)
			} else {
				x := a.X + (y-a.Y)*(v.X-a.X)/(v.Y-a.Y)
				left = min(left, x)
				right = max(right, x)
			}
		}
		a = v
	}
	return max(lo, int(math.Floor(left))-1), min(hi, int(math.Ceil(right))+1)
}

// Basis validates the camera and returns orthonormal view axes and tan(FOV/2).
func (c Camera) Basis() (right, up, forward Vec3, tangent float64, err error) {
	if !valid(c.Position) || !valid(c.Target) || !valid(c.Up) || !finite(c.FOV) || !finite(c.Near) || !finite(c.Far) || c.FOV <= 0 || c.FOV >= math.Pi || c.Near <= 0 || c.Far <= c.Near {
		return Vec3{}, Vec3{}, Vec3{}, 0, errors.New("scene3d: invalid camera")
	}
	forward = c.Target.Sub(c.Position).unit()
	right = forward.Cross(c.Up).unit()
	up = right.Cross(forward)
	if !valid(right) || !valid(up) || !valid(forward) || right.Dot(right) == 0 || forward.Dot(forward) == 0 {
		return Vec3{}, Vec3{}, Vec3{}, 0, errors.New("scene3d: degenerate camera")
	}
	tangent = math.Tan(c.FOV / 2)
	if tangent <= 0 || !finite(tangent) {
		err = errors.New("scene3d: invalid field of view")
	}
	return
}
