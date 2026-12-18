// Package scene3d animates camera shots and geometry with Motion's frame clock.
// Rasterization uses OmniGo's existing CPU triangle renderer.
package scene3d

import (
	"errors"
	"image"
	"image/color"
	"math"

	raster "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
)

type (
	Vec3     = raster.Vec3
	Camera   = raster.Camera
	Scene    = raster.Scene
	Triangle = raster.Triangle
)

// Shot samples geometry and camera at the same (possibly fractional) frame.
// A nil Camera uses the default perspective camera.
type Shot struct {
	Width, Height int
	Scene         func(animation.Frame) (Scene, error)
	Camera        func(animation.Frame) Camera
}

// Render returns owned pixels, safe to retain across seeks and parallel renders
// when the callbacks are pure.
func (s Shot) Render(f animation.Frame) (*image.NRGBA, error) {
	if s.Scene == nil || s.Width < 1 || s.Height < 1 || s.Width > 2048 || s.Height > 2048 {
		return nil, errors.New("motion: invalid 3D shot")
	}
	scene, err := s.Scene(f)
	if err != nil {
		return nil, err
	}
	cam := raster.DefaultCamera()
	if s.Camera != nil {
		cam = s.Camera(f)
	}
	img, _, err := raster.Render(scene, cam, s.Width, s.Height)
	return img, err
}

func DefaultCamera() Camera { return raster.DefaultCamera() }

func unit(v Vec3) (Vec3, error) {
	length := math.Sqrt(v.Dot(v))
	if !(length > 0) || math.IsInf(length, 0) {
		return Vec3{}, errors.New("motion: degenerate tube geometry")
	}
	return v.Scale(1 / length), nil
}

// Tube sweeps a circular cross-section along a smooth 2π-periodic curve.
// Shade receives the ring index and the unit normal of each quad.
func Tube(rings, sides int, radius float64, curve func(float64) Vec3, shade func(int, Vec3) color.NRGBA) ([]Triangle, error) {
	if rings < 3 || sides < 3 || rings > 500000/sides || !(radius > 0) || math.IsInf(radius, 0) || curve == nil || shade == nil {
		return nil, errors.New("motion: invalid tube")
	}
	points := make([]Vec3, rings*sides)
	for i := range rings {
		a := 2 * math.Pi * float64(i) / float64(rings)
		tangent, err := unit(curve(a + .001).Sub(curve(a - .001)))
		if err != nil {
			return nil, err
		}
		axis := Vec3{Y: 1}
		if math.Abs(tangent.Y) > .999999 {
			axis = Vec3{X: 1}
		}
		u, err := unit(tangent.Cross(axis))
		if err != nil {
			return nil, err
		}
		v := tangent.Cross(u)
		center := curve(a)
		for j := range sides {
			b := 2 * math.Pi * float64(j) / float64(sides)
			points[i*sides+j] = center.Add(u.Scale(radius * math.Cos(b))).Add(v.Scale(radius * math.Sin(b)))
		}
	}
	tris := make([]Triangle, 0, 2*rings*sides)
	for i := range rings {
		row, next := i*sides, (i+1)%rings*sides
		for j := range sides {
			l := (j + 1) % sides
			a, b, c, d := points[row+j], points[next+j], points[next+l], points[row+l]
			normal, err := unit(b.Sub(a).Cross(d.Sub(a)))
			if err != nil {
				return nil, err
			}
			col := shade(i, normal)
			tris = append(tris, Triangle{A: a, B: b, C: c, Color: col}, Triangle{A: a, B: c, C: d, Color: col})
		}
	}
	return tris, nil
}
