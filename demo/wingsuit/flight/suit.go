package flight

import "math"

// Bank about the head-to-toe axis, then sit upright under canopy.
func (m *mesh) flier(p *pilot, scratch []point) {
	pos, open := p.pos(), p.chute()
	yaw := (center(p.d+24)-center(p.d))/24 + .34*p.bank
	back := unit(v(-yaw, .012+.27*p.diveAngle, 1))
	right := unit(v(1, 0, yaw))
	up := back.Cross(right)
	sin, cos := math.Sincos(p.bank * .9)
	right, up = right.Scale(cos).Sub(up.Scale(sin)), up.Scale(cos).Add(right.Scale(sin))
	sin, cos = math.Sincos(open * 1.44)
	back, up = back.Scale(cos).Sub(up.Scale(sin)), up.Scale(cos).Add(back.Scale(sin))
	b := basis{right, up, back}
	m.addModel(models().pilot, pos, b, v(1, 1, 1), scratch)
	at := func(x, y, z float64) vec { return pos.Add(b.apply(v(x, y, z))) }
	red, white := rgb(0xe44c1f), rgb(0xfff9ee)
	if open <= 0 {
		return
	}
	shadow := func(a float64) vec { return v(pos.X+3.55*math.Cos(a)*open, -.37, pos.Z+1.4*math.Sin(a)*open) }
	for i := range 48 {
		a := float64(i) * math.Pi / 24
		m.tri(shadow(a), shadow(a+math.Pi/24), v(pos.X, -.37, pos.Z), rgb(0x567746))
	}
	// Inflated cells, paired suspension lines and a curved trailing edge.
	point := func(f, z float64, lower bool) vec {
		y := 4.2 - 1.63*f*f - .18*z*z + .14*z
		rib := math.Abs(math.Sin(f * 10 * math.Pi))
		if lower {
			y -= .19 + .037*rib
		} else {
			y += .075 * rib
		}
		return pos.Add(v(3.6*f, y, 1.18*z-.29*f*f).Scale(open))
	}
	for i := -40; i < 40; i++ {
		f := float64(i) / 40
		col := red
		if math.Abs(f+.0125) > .4 && math.Abs(f+.0125) < .6 {
			col = white
		}
		if math.Abs(f+.0125) > .90 {
			col = rgb(0x283646)
		}
		for j := -5; j <= 5; j++ {
			z := float64(j) / 5
			for _, lower := range []bool{true, false} {
				a, b := point(f, z, lower), point(f+.025, z, lower)
				if j < 5 {
					m.panel(a, b, point(f+.025, z+.2, lower), point(f, z+.2, lower), col, canopy)
				} else if lower {
					m.panel(a, b, point(f+.025, z, false), point(f, z, false), col, canopy)
				}
			}
		}
		if i%8 == 0 {
			for _, z := range []float64{-.7, .74} {
				a := point(f, z, true)
				anchor := at(math.Copysign(.18, f), 0, -.32)
				m.quad(a, a.Add(v(.014, 0, 0)), anchor.Add(v(.014, 0, 0)), anchor, white)
			}
		}
	}
}
