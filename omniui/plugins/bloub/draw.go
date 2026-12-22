package bloub

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func dot(p *ui.Painter, x, y, r float64, c color.NRGBA) {
	p.Fill(ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}, c, r)
}

func (s *State) draw(p *ui.Painter, r ui.Rect, style Style, o Options, mode Mode, t, gx, gy float64) {
	size := min(r.W, r.H)
	if o.Size > 0 {
		size = min(size, o.Size)
	}
	if size <= 0 || p.Clip().W <= 0 || p.Clip().H <= 0 {
		return
	}
	ink := o.Color
	if ink.A == 0 {
		ink = color.NRGBA{R: 125, G: 87, B: 238, A: 255}
	}
	eyes := o.Eyes
	if eyes.A == 0 {
		eyes = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		if style == Plush {
			eyes = color.NRGBA{R: 255, G: 245, B: 221, A: 255}
		}
		if 3*int(ink.R)+6*int(ink.G)+int(ink.B) > 1680 {
			eyes = color.NRGBA{R: 40, G: 34, B: 61, A: 255}
		}
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	if mode == Thinking && style == Flat {
		for i := -1.; i <= 1; i++ {
			pulse := math.Sin(t*6 - i*1.5)
			dot(p, cx+i*size*.23, cy-pulse*size*.044, size*(.079+.014*pulse), ink)
		}
		return
	}
	body := size * .94
	cy += size * .018 * math.Sin(t*2.6)
	switch mode {
	case Orbit, Burst:
		body = size * .75
	case Thinking, Asleep:
		body = size * .84
		cy += size * .067
	case Failed:
		cx += size * .048 * math.Sin(t*21) * math.Exp(-3*math.Mod(t, 2.2))
	}
	originX, originY := cx, cy
	if mode == Orbit {
		orbit(p, originX, originY, size, t, ink, false)
	}
	if mode == Idle || mode == Orbit {
		cx += gx * size * .025
		cy += gy * size * .02
	} else {
		gx, gy = 0, 0
	}
	// Keep fur in fixed device pixels while the face moves independently.
	n := max(1, min(768, int(math.Round(body*p.Scale()))))
	bitmap := s.texture(bodyKey{style, o.Shape, ink, n})
	left := math.Round((cx-body/2)*p.Scale()) / p.Scale()
	top := math.Round((cy-body/2)*p.Scale()) / p.Scale()
	p.Image(ui.Rect{X: left, Y: top, W: body, H: body}, bitmap, 0)
	ex, ey := cx, cy
	switch o.Shape {
	case Triangle:
		ey += body * .033
	case Droplet:
		ey += body * .09
	case Ghost, Jellyfish, Octopus:
		ey -= body * .055
	}
	if mode == Idle || mode == Orbit {
		if gx == 0 && gy == 0 {
			gx = .35 * math.Sin(t*1.6+.41)
			gy = .17 * math.Sin(t*1.2)
		}
		ex += body * .083 * gx
		ey += body * .076 * gy
	}
	blink := max(0, 1-math.Abs(math.Mod(t, 3.94)-3.4)/.107)
	for _, side := range []float64{-1, 1} {
		a := features(o.Expression, mode, side)
		if mode == Wink && side > 0 {
			open := max(0, min(1, (.7-math.Cos(t*3))*4))
			a.w += (.089 - a.w) * open
			a.h += (.185 - a.h) * open
			a.arch *= 1 - open
		}
		if mode == Wide {
			a.h *= .92 + .08*math.Cos(t*4)
		}
		if (mode == Idle || mode == Thinking || mode == Orbit) && a.h > .09 {
			a.h += (.032 - a.h) * blink
			if size < 64 {
				a.w *= 1.18
			}
		}
		if (o.Expression == Shy || o.Expression == Laughing) && mode == Idle {
			dot(p, ex+side*.183*body, ey+.102*body, .039*body, color.NRGBA{R: 255, G: 143, B: 166, A: 207})
		}
		drawEye(p, style, ex+side*.104*body, ey, body, a, eyes)
	}
	switch mode {
	case Thinking:
		for i := -1.; i <= 1; i++ {
			pulse := math.Sin(t*6 - i*1.5)
			dot(p, cx+i*.118*size, r.Y+r.H/2-size*(.398+.024*pulse), size*(.04+.008*pulse), ink)
		}
	case Notify:
		c := o.Badge
		if c.A == 0 {
			c = color.NRGBA{R: 42, G: 128, B: 255, A: 255}
		}
		x, y := cx+size*.252, cy-size*.244
		rad := size * (.099 + .009*math.Sin(t*5))
		dot(p, x, y, rad+size*.019, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		dot(p, x, y, rad, c)
		dot(p, x, y, .025*size, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	case Asleep:
		for i := 0.; i < 2; i++ {
			x, y, w := cx+size*(.19+i*.124), cy-size*(.292+.117*i+.018*math.Sin(3*t+i)), size*(.072+.019*i)
			p.Line(x, y, x+w, y, w*.24, ink)
			p.Line(x+w, y, x, y+w, w*.24, ink)
			p.Line(x, y+w, x+w, y+w, w*.24, ink)
		}
	case Failed:
		c := color.NRGBA{R: 239, G: 76, B: 84, A: 255}
		for _, side := range []float64{-1, 1} {
			p.Line(cx+size*.255, cy-size*(.252+side*.052), cx+size*.36, cy-size*(.252-side*.052), size*.041, c)
		}
	case Orbit:
		orbit(p, originX, originY, size, t, ink, true)
	case Burst:
		for i := 0.; i < 10; i++ {
			si, co := math.Sincos(i*math.Pi/5 + .18)
			u := math.Mod(t*.84+math.Mod(i, 2)*.36, 1)
			a, b := .303+.167*u, .327+.143*u
			p.Line(cx+a*size*co, cy+a*size*si, cx+b*size*co, cy+b*size*si, size*(.044-.038*u), ink)
		}
	}
}

func orbit(p *ui.Painter, x, y, size, t float64, c color.NRGBA, front bool) {
	for i := range 16 {
		si, co := math.Sincos(float64(i)*math.Pi/8 + t*1.85)
		if (si >= 0) != front {
			continue
		}
		d := size * (.009 + .005*si)
		if i%8 == 0 {
			d *= 3.2
		}
		dot(p, x+size*.434*co, y+size*(.155*si-.139*co), d, c)
	}
}
