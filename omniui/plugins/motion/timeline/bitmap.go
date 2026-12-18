package timeline

import (
	"errors"
	"image"
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// Playback selects a source range beginning at Layer.Offset. A zero rate is
// normal speed. Reverse and Loop require a positive source length.
type Playback struct {
	Rate          float64
	Length        int
	Reverse, Loop bool
}

func (p Playback) source(pos float64) int {
	rate := p.Rate
	if rate == 0 {
		rate = 1
	}
	i := int(math.Floor(pos * rate))
	if p.Length > 0 {
		if p.Loop {
			i %= p.Length
		} else {
			i = min(i, p.Length-1)
		}
		if p.Reverse {
			i = p.Length - 1 - i
		}
	}
	return i
}

type Fit int

const (
	Stretch Fit = iota
	Contain
	Cover
)

// Pose describes a bitmap in logical points. A zero Rect inherits Layer.Rect.
// Rotation in radians and Zoom (default 1) act about the center of the box.
// The result is clipped to the box. Opacity must be set explicitly, 0..1.
type Pose struct {
	Rect                    ui.Rect
	Opacity, Rotation, Zoom float64
	Fit                     Fit
}

func validRect(r ui.Rect) bool {
	return r == (ui.Rect{}) || math.Abs(r.X) <= 65536 && math.Abs(r.Y) <= 65536 && r.W > 0 && r.H > 0 && r.W <= 65536 && r.H <= 65536
}

func (s Pose) raster(src image.Image, box ui.Rect, scale int) (image.Image, error) {
	if s.Zoom == 0 {
		s.Zoom = 1
	}
	w, h := int(math.Round(box.W*float64(scale))), int(math.Round(box.H*float64(scale)))
	if !validRect(box) || w < 1 || h < 1 || w > 8192 || h > 8192 || w*h > 16<<20 || !(s.Opacity >= 0 && s.Opacity <= 1 && math.Abs(s.Rotation) <= 1e6 && s.Zoom >= .001 && s.Zoom <= 1000 && s.Fit >= Stretch && s.Fit <= Cover) {
		return nil, errors.New("motion: invalid bitmap pose")
	}
	if s.Opacity == 1 && s.Fit == Stretch && s.Zoom == 1 && s.Rotation == 0 {
		return src, nil
	}
	b := src.Bounds()
	sx, sy := float64(w)/float64(b.Dx()), float64(h)/float64(b.Dy())
	switch s.Fit {
	case Contain:
		sx, sy = min(sx, sy), min(sx, sy)
	case Cover:
		sx, sy = max(sx, sy), max(sx, sy)
	}
	sin, cos := math.Sincos(s.Rotation)
	a, bx, c, d := cos*sx*s.Zoom, -sin*sy*s.Zoom, sin*sx*s.Zoom, cos*sy*s.Zoom
	x, y := float64(b.Min.X)+float64(b.Dx())/2, float64(b.Min.Y)+float64(b.Dy())/2
	m := f64.Aff3{a, bx, float64(w)/2 - a*x - bx*y, c, d, float64(h)/2 - c*x - d*y}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	mask := image.NewUniform(color.Alpha{A: uint8(math.Round(255 * s.Opacity))})
	draw.BiLinear.Transform(dst, m, src, b, draw.Src, &draw.Options{SrcMask: mask})
	return dst, nil
}
