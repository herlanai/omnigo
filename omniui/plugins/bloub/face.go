package bloub

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type eye struct {
	w, h, tilt, arch, offset float64
}

// All dimensions are fractions of the body box. The same geometry drives
// regular and felt eyes so that the two styles can share a pose.
func features(e Expression, mode Mode, side float64) eye {
	a := eye{w: .089, h: .185}
	switch mode {
	case Wink:
		if side > 0 {
			a.w, a.h, a.arch = .15, .043, -.035
		}
		return a
	case Wide:
		return eye{w: .128, h: .224}
	case Asleep:
		e = Sleepy
	case Failed:
		e = Sad
	}
	switch e {
	case Attentive:
		a.w, a.h = .076, .22
	case Surprised:
		a.w, a.h = .126, .17
	case Excited:
		a.w, a.h, a.tilt = .107, .217, .19*side
	case Happy, Laughing:
		a.w, a.h, a.arch = .15, .047, -.045
		if e == Laughing {
			a.arch, a.h = -.064, .058
		}
	case Angry:
		a.h, a.tilt = .133, .54*side
	case Sad:
		a.h, a.tilt, a.offset = .128, -.49*side, .036
	case Scared:
		a.w, a.h, a.offset = .056, .205, -.038
	case Wary:
		a.w, a.h, a.tilt = .116, .057, side*.2
	case Confused:
		a.w, a.h, a.tilt = .106, .127+side*.048, -.29*side
		a.offset = -side * .026
	case Curious:
		a.h, a.tilt, a.offset = .188-side*.025, -.19, -.035*side
	case Proud:
		a.w, a.h, a.arch, a.offset = .134, .055, -.03, -.043
	case Shy:
		a.w, a.h, a.offset = .075, .112, .047
	case Unimpressed:
		a.w, a.h = .125, .046
	case Sleepy:
		a.w, a.h, a.arch = .14, .037, .027
	}
	return a
}

func drawEye(p *ui.Painter, style Style, x, y, size float64, a eye, c color.NRGBA) {
	pixel := 1 / p.Scale()
	a.w, a.h = max(pixel*1.25, a.w*size), max(pixel*1.25, a.h*size)
	a.arch *= size
	y += a.offset * size
	shadow := 0.
	if style == Plush {
		shadow = .014 * size
	}
	span := math.Hypot(a.w, a.h) + 2*(math.Abs(a.arch)+pixel+2*shadow)
	sin, cos := math.Sincos(a.tilt)
	p.ShadeRounded(ui.Rect{X: x - span/2, Y: y - span/2, W: span, H: span}, 0, func(u, v, _ float64) color.NRGBA {
		dx, dy := (u-.5)*span, (v-.5)*span
		lx, ly := dx*cos+dy*sin, dy*cos-dx*sin
		t := min(1, math.Abs(2*lx/a.w))
		ly -= a.arch * (.5 - t*t)
		radius := min(a.w, a.h) / 2
		d := box(lx, ly, a.w/2, a.h/2, radius)
		coverage := max(0, min(1, .5-d/pixel))
		if style == Flat {
			out := c
			out.A = byteOf(coverage * float64(c.A))
			return out
		}
		// A pressed seam below the felt and a narrow highlight on top.
		under := box(lx-shadow*.38, ly-shadow, a.w/2, a.h/2, radius)
		shade := .55 * max(0, min(1, .65-under/max(pixel, shadow*1.8)))
		alpha := coverage + (1-coverage)*shade
		if alpha == 0 {
			return color.NRGBA{}
		}
		light := 1 - .10*ly/a.h - .045*lx/a.w - .1*max(0, 1+d/max(pixel, shadow))
		channel := func(b uint8) uint8 { return byteOf((float64(b)*light*coverage + 20*(alpha-coverage)) / alpha) }
		return color.NRGBA{R: channel(c.R), G: channel(c.G), B: channel(c.B), A: byteOf(alpha * float64(c.A))}
	})
}
