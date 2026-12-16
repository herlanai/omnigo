package offroad

import "math"

func (g *Race) truck() {
	w := &g.world
	sin, cos := math.Sincos(g.heading)
	x, d := g.x, g.distance
	height := ground(x, d)
	pitch := (ground(x+sin*1.4, d+cos*1.4) - ground(x-sin*1.4, d-cos*1.4)) / 2.8
	roll := (ground(x+cos, d-sin) - ground(x-cos, d+sin)) / 2
	local := func(u, v, z float64) vector {
		return point(x+cos*u+sin*z, height+v+pitch*z+roll*u, d+cos*z-sin*u)
	}
	box := func(cx, cy, cz, width, h, length float64, tint uint32) {
		a, b := cx-width/2, cx+width/2
		l, r := cz-length/2, cz+length/2
		bot, top := cy-h/2, cy+h/2
		w.quad(local(a, top, l), local(b, top, l), local(b, top, r), local(a, top, r), tint)
		w.quad(local(a, bot, l), local(b, bot, l), local(b, top, l), local(a, top, l), tint-0x0c0c08)
		w.quad(local(a, bot, r), local(b, bot, r), local(b, top, r), local(a, top, r), tint-0x0c0c08)
		for _, u := range []float64{a, b} {
			w.quad(local(u, bot, l), local(u, bot, r), local(u, top, r), local(u, top, l), tint-0x10100c)
		}
	}
	// Follow the road grade with a short contact shadow beneath the chassis.
	shadow := func(u, z float64) vector {
		v := local(u, 0, z)
		v.Y = ground(v.X, -v.Z) + .09
		return v
	}
	for i := -2; !w.detailed && i <= 2; i++ {
		z := float64(i) * .9
		w.quad(shadow(-1.1, z-.45), shadow(1.45, z-.45), shadow(1.45, z+.45), shadow(-1.1, z+.45), 0x654a39)
	}
	const rubber, trim, enamel, glass = 0x25292d, 0x383f45, 0xf18a32, 0x294458
	// Join chamfered cross sections. The shoulders, pillars and roof taper
	// separately, so the window band is inset from the body on every side.
	type section struct{ y, width, back, front, bevel float64 }
	outline := func(s section) [8]vector {
		y, u, b, f, r := s.y, s.width, s.back, s.front, s.bevel
		return [8]vector{
			local(-u+r, y, b), local(u-r, y, b), local(u, y, b+r), local(u, y, f-r),
			local(u-r, y, f), local(-u+r, y, f), local(-u, y, f-r), local(-u, y, b+r),
		}
	}
	shell := func(low, high section, kind int, tint uint32) {
		a, b := outline(low), outline(high)
		for i := range a {
			j := (i + 1) % len(a)
			w.kind = kind
			color := tint
			if kind == window && i%2 == 1 {
				w.kind = paintwork
				color = trim
			}
			w.quad(a[i], a[j], b[j], b[i], color)
		}
		w.kind = kind
		for i := 1; i < 7; i++ {
			w.tri(b[0], b[i], b[i+1], tint)
		}
	}
	base := section{.59, .97, -2.15, 2.19, .18}
	belt := section{1.30, 1.045, -2.21, 2.23, .16}
	shoulder := section{1.41, .99, -2.15, 2.15, .15}
	lower := section{1.415, .984, -2.14, 1.3, .14}
	upper := section{2.03, .891, -1.98, .84, .13}
	roof := section{2.10, .92, -2.04, .92, .14}
	shell(base, belt, paintwork, enamel)
	shell(belt, shoulder, paintwork, 0xff9f40)
	shell(lower, upper, window, glass)
	shell(upper, roof, paintwork, rubber)
	shell(roof, section{2.15, .84, -1.95, .83, .18}, paintwork, trim)
	w.kind = tire
	box(0, .51, 0, 1.85, .32, 4.08, rubber)
	shell(section{.42, 1.005, -2.26, 2.24, .20}, section{.65, 1.08, -2.31, 2.27, .18}, tire, trim)
	box(0, .59, -2.31, 1.64, .045, .08, 0x63696e)
	box(0, .43, -2.31, 1.03, .19, .11, 0x9fabb0)
	for i := -3; i <= 3; i++ {
		box(.125*float64(i), .44, -2.37, .06, .09, .025, rubber)
	}
	// Rear glass seal, wiper, spoiler and high-mounted stop lamp.
	box(0, 1.435, -2.149, 1.7, .046, .035, rubber)
	box(-.26, 1.51, -2.145, .75, .024, .026, rubber)
	box(0, 2.055, -2.055, 1.72, .077, .23, trim)
	w.kind = lamp
	red := uint32(0xff3823)
	if g.brake {
		red = 0xff9780
	}
	box(0, 2.042, -2.177, .59, .034, .018, red)
	for _, side := range []float64{-1, 1} {
		w.kind = tire
		for _, z := range []float64{-.99, .02} {
			w.quad(local(side*.986, 1.42, z), local(side*.986, 1.42, z+.085), local(side*.894, 2.03, z+.085), local(side*.894, 2.03, z), rubber)
			box(side*1.05, 1.247, z+.19, .035, .047, .23, trim)
		}
		box(side*1.065, .66, 0, .17, .08, 3.65, trim)
		box(side*1.12, 1.60, .92, .25, .16, .17, rubber)
		w.kind = chrome
		box(side*1.14, 1.60, .828, .20, .11, .018, 0xb3c0c6)
		w.kind = tire
		box(side*.77, 1.06, -2.211, .255, .51, .09, rubber)
		box(side*.77, 1.06, -2.261, .212, .451, .021, 0x831d1a)
		w.kind = lamp
		for _, y := range []float64{.89, 1.19, 1.24} {
			box(side*.77, y, -2.279, .184, .031, .019, red)
		}
		box(side*.848, 1.06, -2.279, .032, .35, .019, red)
		box(side*.75, 1.035, -2.277, .115, .048, .024, 0xffe8c8)
		box(side*.79, .53, -2.316, .14, .04, .012, 0xef4028)
		w.kind = tire
		box(side*.61, 1.09, -2.214, .016, .56, .014, trim)
		box(side*.61, .83, -2.244, .137, .07, .047, rubber)
		box(side*.78, 2.197, -.545, .046, .065, 2.64, trim)
		for _, z := range []float64{-1.72, -.54, .59} {
			box(side*.78, 2.17, z, .076, .10, .14, rubber)
		}
		for _, z := range []float64{-1.38, 1.4} {
			for i := 0; i < 14; i++ {
				arch := func(j int, radius, u float64) vector {
					angle := math.Pi * float64(j) / 14
					return local(side*u, .49+radius*math.Sin(angle), z+radius*math.Cos(angle))
				}
				w.quad(arch(i, .66, 1.016), arch(i, .60, 1.18), arch(i+1, .60, 1.18), arch(i+1, .66, 1.016), trim)
				w.quad(arch(i, .60, 1.18), arch(i, .54, 1.18), arch(i+1, .54, 1.18), arch(i+1, .60, 1.18), rubber)
			}
			w.wheel(func(angle, radius, depth float64) vector {
				angle += g.wheelAngle
				return local(side*(1.01+depth), .5+radius*math.Cos(angle), z+radius*math.Sin(angle))
			})
		}
		w.kind = solid
		// Spray and dust stay tied to wheel travel, including when paused.
		for i := 0; i < int(min(14, g.speed*1.2)); i++ {
			phase := math.Mod(g.wheelAngle*.095+noise(i+9), 1)
			u := side * (1 + phase*(.3+noise(i+7)))
			y := .16 + phase*(.32+noise(i+17))
			z := -1.8 - phase*2.4
			size := .012 + .024*phase
			tint := uint32(0xf1c788)
			if stream(d - 1.4) {
				tint = 0xd8ffff
				y *= 1.65
			}
			w.tri(local(u-size, y, z), local(u+size, y, z), local(u, y+size, z), tint)
		}
	}
	w.kind = tire
	for _, z := range []float64{-1.6, .52} {
		box(0, 2.244, z, 1.72, .046, .065, trim)
	}
	// A low-profile rack leaves the reflected sky visible between the slats.
	for i := -3; i <= 3; i++ {
		box(float64(i)*.185, 2.16, -.52, .056, .024, 2.25, trim)
	}
	w.wheel(func(angle, radius, depth float64) vector {
		return local(radius*math.Cos(angle), 1.13+radius*math.Sin(angle), -2.37-depth)
	})
	w.kind = solid
}

// wheel revolves the tire sidewall and a recessed alloy rim around the axle.
func (w *landscape) wheel(at func(angle, radius, depth float64) vector) {
	const steps = 64
	for j := 0; j < steps; j++ {
		a, b := float64(j)*2*math.Pi/steps, float64(j+1)*2*math.Pi/steps
		strip := func(r1, d1, r2, d2 float64, tint uint32) {
			w.quad(at(a, r1, d1), at(b, r1, d1), at(b, r2, d2), at(a, r2, d2), tint)
		}
		w.kind = tire
		radius := .50
		if j%2 == 0 {
			radius = .518
		}
		strip(.495, -.16, .495, .14, 0x21262a)
		if j%2 == 0 {
			strip(radius, -.16, radius, .14, 0x35393c)
			for _, angle := range []float64{a, b} {
				w.quad(at(angle, .495, -.16), at(angle, radius, -.16), at(angle, radius, .14), at(angle, .495, .14), 0x24292c)
			}
		}
		strip(radius, .14, .455, .192, 0x383a3e)
		strip(.455, .192, .409, .205, 0x27292c)
		strip(.409, .205, .395, .212, 0x434446)
		strip(.395, .212, .309, .206, 0x26282b)
		strip(.309, .206, .29, .18, 0x404243)
		strip(.29, .18, .29, .105, 0x22272b)
		w.tri(at(a, .29, .105), at(b, .29, .105), at(a, 0, .105), 0x14171c)
		w.kind = chrome
		strip(.297, .19, .272, .195, 0xd8d7cd)
		if j%8 < 3 {
			strip(.27, .194, .09, .215, 0x95a5aa)
		}
		strip(.105, .215, .067, .232, 0xd2d3ce)
		w.kind = tire
		w.tri(at(a, .067, .232), at(b, .067, .232), at(a, 0, .232), 0x292c31)
	}
}
