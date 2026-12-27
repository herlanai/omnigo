package marbledrop

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
)

// The player and editor share one immutable, logical-resolution backdrop.
// Generate it on first paint so validation and physics never need a bitmap.
func nightSky() *image.NRGBA {
	const w, h = 720, 360
	sky := image.NewNRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewPCG(17, 36))
	ridge := func(t float64) float64 {
		return .092*math.Sin(t) + .034*math.Sin(2.6*t) + .015*math.Sin(5.8*t) + .006*math.Sin(23*t)
	}
	mix := func(a, b color.NRGBA, coverage float64) color.NRGBA {
		if coverage <= 0 {
			return a
		}
		if coverage >= 1 {
			return b
		}
		channel := func(x, y byte) byte { return byte(float64(x)*(1-coverage) + float64(y)*coverage) }
		return color.NRGBA{R: channel(a.R, b.R), G: channel(a.G, b.G), B: channel(a.B, b.B), A: 255}
	}
	for x := range w {
		u := float64(x) / w
		far := .66 + ridge(u*12)
		middle := .78 + ridge(u*17+7)
		near := .88 + ridge(u*10+12)
		curtain := .34 + .1*math.Sin(7*u) + .035*math.Sin(16*u)
		intensity := (.56 + .44*math.Sin(u*9-4)) * (.9 + .1*rng.Float64())
		for y := range h {
			v := float64(y) / h
			noise := rng.Float64() * 2
			band := v - curtain
			glow := intensity * max(0, 1-band*band*15) * max(0, min(1, 1-band*11))
			r := 16 + 90*v*v + noise
			g := 24 + 70*v + 78*glow + noise
			b := 61 + 114*v + 32*glow + noise
			c := color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
			if v < .5 && rng.Float64() < .00085 {
				c = rgb(0xacc4e4)
			}
			if x > 540 && y < 137 {
				dx, dy := float64(x-610), float64(y-68)
				glow := max(0, 1-(dx*dx+dy*dy)/4100)
				c = mix(c, rgb(0x93c3ff), .17*glow*glow)
				c = mix(c, rgb(0xcce6ff), min(20-math.Hypot(dx, dy), math.Hypot(dx-7, dy+6)-19))
			}
			c = mix(c, rgb(0x32416f), .5+(v-far)*h)
			c = mix(c, rgb(0x1a294b), .5+(v-middle)*h)
			c = mix(c, rgb(0x0d1832), .5+(v-near)*h)
			sky.SetNRGBA(x, y, c)
		}
	}
	return sky
}
