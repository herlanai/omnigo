// Package optics draws the shared backdrop material for Go glass surfaces.
package optics

import (
	"image"
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Lens dimensions are in DIP. Bend is the displacement at the outer lip.
// Light is a local horizontal light position in [0,1] when Lit is set.
type Lens struct {
	Radius, Bend float64
	// Magnification contracts the sampling coordinates towards the centre.
	// Values of one and below leave the face at its original scale.
	Magnification float64
	Elevation     float64
	Blur          int
	Tint          color.NRGBA
	Light         float64
	Lit           bool
}

func (l Lens) Paint(p *ui.Painter, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 || p.Clip().W <= 0 || p.Clip().H <= 0 {
		return
	}
	l.Radius = max(0, min(l.Radius, r.W/2, r.H/2))
	if p.TryGlass(r, ui.GlassMaterial(l)) {
		return
	}
	src := p.Snapshot(r)
	if src == nil || src.Rect.Dx()*src.Rect.Dy() > 4194304 {
		// Oversize panes must still have a legible surface.
		p.Fill(r, l.Tint, l.Radius)
		return
	}
	var face *image.NRGBA
	if l.Blur > 0 {
		face = Blur(src, l.Blur)
	} else {
		face = image.NewNRGBA(src.Bounds())
		copy(face.Pix, src.Pix)
	}
	l.shade(src, face)
	if l.Elevation > 0 && face.Opaque() {
		p.RaisedShadow(r, l.Radius, l.Elevation, l.Elevation*.5, 14)
	}
	p.Image(r, face, l.Radius)
	// Reflection is narrower than the refracting bevel. Draw it once at
	// output resolution so diagonal highlights stay smooth on Retina.
	p.ShadeStroke(r, l.Radius, rimWidth, func(u, v float64) color.NRGBA {
		x, y := (u-.5)*r.W, (v-.5)*r.H
		nx, ny, _ := normal(x, y, r.W/2-l.Radius, r.H/2-l.Radius)
		return l.reflection(u, v, nx, ny, r)
	})
}

const rimWidth = .95

// normal returns the outward unit normal and the distance from the inner
// rectangle of a rounded box. Subtract the radius for signed edge distance.
func normal(x, y, innerX, innerY float64) (nx, ny, dist float64) {
	qx, qy := math.Abs(x)-innerX, math.Abs(y)-innerY
	if qx > 0 && qy > 0 {
		dist = math.Sqrt(qx*qx + qy*qy)
		nx, ny = qx/dist, qy/dist
	} else if qx > qy {
		nx, dist = 1, qx
	} else {
		ny, dist = 1, qy
	}
	return math.Copysign(nx, x), math.Copysign(ny, y), dist
}

func (l Lens) reflection(u, v, nx, ny float64, r ui.Rect) color.NRGBA {
	// A bright upper light and a weaker reflection on the opposite arc.
	key := -.6*nx - .8*ny
	glint := key * key
	alignment := (1 - u - v) * key
	shine := .19 + .44*glint*glint + .065*key + .24*alignment
	if l.Lit {
		delta := (u - l.Light) * r.W / max(18, r.H*.8)
		shine += .39 / (1 + delta*delta)
	}
	return color.NRGBA{R: 255, G: 255, B: 255, A: uint8(255*max(0, min(.96, shine)) + .5)}
}

// The flat face transmits the filtered backdrop. Near the perimeter the
// rounded bevel exposes a sharper, displaced image of the same scene.
func (l Lens) shade(src, face *image.NRGBA) {
	w, h := face.Rect.Dx(), face.Rect.Dy()
	hw, hh := float64(w)/2, float64(h)/2
	depth := min(hw, hh, max(2, min(11, l.Radius*.40)))
	bend := max(-min(hw, hh), min(l.Bend, hw, hh))
	focus := 1 - 1/max(1, l.Magnification)
	tint := l.Tint
	for y := 0; y < h; y++ {
		dy := float64(y) + .5 - hh
		qy := math.Abs(dy) - hh + l.Radius
		row := face.Pix[y*face.Stride:][:4*w]
		for x := 0; x < w; x++ {
			c := row[x*4:][:4]
			dx := float64(x) + .5 - hw
			qx := math.Abs(dx) - hw + l.Radius
			// Avoid compositing a translucent backdrop over itself. At
			// transparent or clipped texels apply just the material tint.
			if c[3] != 255 {
				c[0], c[1], c[2], c[3] = tint.R, tint.G, tint.B, tint.A
				continue
			}
			// Most panel pixels need only the transmission calculation.
			if focus == 0 && max(qx, qy) <= l.Radius-depth && (qx <= 0 || qy <= 0) {
				a := uint32(tint.A)
				c[0] = uint8((uint32(c[0])*(255-a) + uint32(tint.R)*a + 127) / 255)
				c[1] = uint8((uint32(c[1])*(255-a) + uint32(tint.G)*a + 127) / 255)
				c[2] = uint8((uint32(c[2])*(255-a) + uint32(tint.B)*a + 127) / 255)
				continue
			}
			nx, ny, dist := normal(dx, dy, hw-l.Radius, hh-l.Radius)
			d := max(0, l.Radius-dist)
			k := max(0, 1-d/depth)
			// Tangent to the face at the inner edge, steep at the lip.
			shift := bend * k * k
			sx, sy := float64(x)-nx*shift-dx*focus, float64(y)-ny*shift-dy*focus
			split := shift * .033
			transmission := k * (2 - k)
			if focus != 0 {
				transmission = 1
			}
			// Refraction only changes the sample position. The same tint
			// as the flat face keeps uniform colors intact up to the rim.
			a := float64(tint.A) / 255
			for i, t := range [3]uint8{tint.R, tint.G, tint.B} {
				value := float64(c[i])
				if transmission > 0 {
					offset := float64(i-1) * split
					v := sample(src, sx+nx*offset, sy+ny*offset, i, value)
					value += (v - value) * transmission
				}
				value += (float64(t) - value) * a
				c[i] = uint8(value + .5)
			}
		}
	}
}

// Interpolate between texel centres. Clamp both axes before indexing, even
// for a negative displacement or a sub-DIP control with one source texel.
func sample(src *image.NRGBA, x, y float64, ch int, fallback float64) float64 {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	x, y = max(0, min(float64(w-1), x)), max(0, min(float64(h-1), y))
	ix, iy := int(x), int(y)
	fx, fy := x-float64(ix), y-float64(iy)
	i, j := iy*src.Stride, min(iy+1, h-1)*src.Stride
	a, b := ix*4, min(ix+1, w-1)*4
	if src.Pix[i+a+3] != 255 || src.Pix[i+b+3] != 255 || src.Pix[j+a+3] != 255 || src.Pix[j+b+3] != 255 {
		return fallback
	}
	a, b = a+ch, b+ch
	top := float64(src.Pix[i+a])*(1-fx) + float64(src.Pix[i+b])*fx
	bottom := float64(src.Pix[j+a])*(1-fx) + float64(src.Pix[j+b])*fx
	return top*(1-fy) + bottom*fy
}
