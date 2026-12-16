package offroad

import (
	gamegpu "github.com/herlanai/omnigo/omniui/plugins/game/gpu"
	"image/color"
	"math"

	"github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

type vector = scene3d.Vec3
type landscape struct {
	scene3d.Scene
	detailed bool
	vertices []gamegpu.StreamVertex
	kind     int
	car      vector
	speed    float64
	sin, cos float64
}

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255}
}

// Course distance increases towards camera-space -Z.
func point(x, y, d float64) vector { return vector{X: x, Y: y, Z: -d} }

func (w *landscape) tri(a, b, c vector, tint uint32) {
	if w.detailed {
		w.triangle(a, b, c, tint)
		return
	}
	w.Triangles = append(w.Triangles, scene3d.Triangle{A: a, B: b, C: c, Color: rgb(tint)})
}

func (w *landscape) quad(a, b, c, d vector, tint uint32) {
	w.tri(a, b, c, tint)
	w.tri(a, c, d, tint)
}

func noise(i int) float64 {
	n := uint32(i) * 0x9e3779b9
	n ^= n >> 16
	n *= 0x7feb352d
	n ^= n >> 15
	return float64(n&65535) / 65536
}

func (g *Race) scene() scene3d.Camera {
	w := &g.world
	w.Triangles = w.Triangles[:0]
	w.vertices = w.vertices[:0]
	w.kind = solid
	w.car = point(g.x, 0, g.distance)
	w.speed = g.speed
	w.sin, w.cos = math.Sincos(g.heading)
	w.Background = rgb(0x59b3ef)
	d, x := g.distance, g.x
	h := ground(x, d)
	yaw := .36*g.heading + .4*slope(d)
	camera := scene3d.DefaultCamera()
	camera.Position = point(x-10.6*math.Sin(yaw)-3.9*math.Exp(-d/16), h+4.35, d-(10.6-2.25*math.Exp(-d/16))*math.Cos(yaw))
	camera.Target = point(x+10*math.Sin(yaw)+3.15*math.Exp(-d/16), h+1.08+.24*(elevation(d+10)-elevation(d)), d+10)
	camera.FOV = .94
	camera.Far = 420
	if !w.detailed {
		for i := 0; i < 56; i++ {
			y := float64(i) * 2
			tint := uint32(0xc9ebef) - uint32(i)*0x020100
			w.quad(point(-480, y, d+290), point(480, y, d+290), point(480, y+2, d+290), point(-480, y+2, d+290), tint)
		}
		w.peaks(d)
	}
	w.trail(d)
	for _, gate := range gates {
		if gate >= d-6 && gate < d+130 {
			w.gate(gate)
		}
	}
	g.truck()
	if w.detailed {
		w.kind = sky
		// Surround the horizontal field of view even on wide windows.
		for i := -10; i < 10; i++ {
			a, b := float64(i)*.18, float64(i+1)*.18
			far := func(angle, y float64) vector {
				return camera.Position.Add(point(260*math.Sin(angle), y, 260*math.Cos(angle)))
			}
			w.quad(far(a, -300), far(b, -300), far(b, 300), far(a, 300), 0xffffff)
		}
	}
	return camera
}

func (w *landscape) peaks(d float64) {
	// Distant ridges follow the camera to keep the skyline continuous.
	for i := -9; i <= 9; i++ {
		x := float64(i) * 39
		z := d + 235 + 35*noise(i+30)
		y := 34 + 46*noise(i+16)
		peak := point(x, y, z)
		a, b, c := point(x-74, -16, z-22), point(x+12, -12, z-47), point(x+76, -16, z-23)
		snow := func(v vector, amount float64) vector { return peak.Add(v.Sub(peak).Scale(amount)) }
		l, m, r := snow(a, .32), snow(b, .22+noise(i)*.19), snow(c, .29)
		w.tri(peak, l, m, 0xfff9e9)
		w.tri(peak, m, r, 0xcce2ed)
		w.quad(l, a, b, m, 0x8ba9b5)
		w.quad(m, b, c, r, 0x6486a1)
		w.tri(point(x-60, -15, d+160), point(x+9, 17+noise(i+58)*23, d+150), point(x+65, -15, d+161), 0x527e80)
	}
}

func (w *landscape) trail(d float64) {
	edges := [...]float64{-110, -36, -17, -9, -5, -roadWidth, -3.8, -1.65, -.78, .78, 1.65, 3.8, roadWidth, 5, 9, 17, 36, 110}
	bands := [...]uint32{0x668c58, 0x89a652, 0xb9bd62, 0xcbc367, 0xe7c378, 0xecc380, 0xdca465, 0xc08a57, 0xd99d5c, 0xc08a57, 0xdca465, 0xecc380, 0xe7c378, 0xcbc367, 0xb9bd62, 0x89a652, 0x668c58}
	var prev [len(edges)]vector
	start := int(math.Floor(d/2)) - 6
	for i := start; i <= start+82; i++ {
		z := float64(2 * i)
		w.kind = terrain
		var row [len(edges)]vector
		for j, offset := range edges {
			x := route(z) + offset
			height := ground(x, z)
			if w.detailed && math.Abs(offset) > 17 {
				height = min(height, elevation(z)+5)
			}
			row[j] = point(x, height, z)
			if i == start || j == 0 {
				continue
			}
			tint := bands[j-1]
			if stream(z-1) && math.Abs(offset) <= 9 {
				tint = 0x56b6bb
			}
			if noise(i*53+j) > .6 {
				tint -= 0x080604
			}
			w.quad(prev[j-1], prev[j], row[j], row[j-1], tint)
		}
		prev = row
		w.kind = solid
		for _, side := range []float64{-1, 1} {
			seed := i*19 + int(side)*7
			x := route(z) + side*(8.8+noise(seed)*21)
			if !stream(z) && (z > d || math.Abs(x-route(d)) > 13) {
				w.pine(x, z, 3.3+noise(seed+2)*6.3)
				if i%3 == 0 {
					w.pine(x+side*3, z+1, 3+noise(seed+3)*5)
				}
			}
			if z > d+70 {
				continue
			}
			if i%5 == 0 {
				x = route(z) + side*4.8
				h := ground(x, z)
				w.quad(point(x-.09, h, z), point(x+.09, h, z), point(x+.09, h+.86, z), point(x-.09, h+.86, z), 0xfff2d1)
				w.quad(point(x-.09, h+.56, z-.01), point(x+.09, h+.56, z-.01), point(x+.09, h+.78, z-.01), point(x-.09, h+.78, z-.01), 0xeb5226)
			}
			if w.detailed {
				if stream(z) {
					continue
				}
				for k := 0; k < 34; k++ {
					distance := z + noise(seed+k*3)*2
					x := route(distance) + side*(4.4+noise(seed+k*31)*9)
					y := ground(x, distance) - .09
					size := .12 + .23*noise(seed+k*7)
					for blade := -1; blade <= 1; blade++ {
						variation := noise(seed + k*9 + blade)
						u := x + float64(blade)*.052
						tip := u + float64(blade)*.075 + .13*variation
						tint := uint32(0x978536) + uint32(variation*45)*0x010101
						w.tri(point(u-.012, y, distance), point(u+.012, y, distance), point(tip, y+size*(.72+.5*variation), distance+.05), tint)
					}
				}
				continue
			}
			for k := 0; k < 5; k++ {
				x = route(z) + side*(5.1+noise(seed+29*k)*6)
				y := ground(x, z) - .12
				size := .25 + noise(seed+k+31)*.6
				w.tri(point(x-size, y, z), point(x, y+size, z), point(x+.1, y, z), 0x9d982e)
				w.tri(point(x, y, z), point(x+size*.7, y+size*.8, z), point(x+size*.4, y, z), 0xf6cf60)
			}
			for k := 0; k < 4; k++ {
				x = route(z) + side*noise(seed+11*k)*3.8
				y := ground(x, z) + .06
				size := .04 + noise(seed+k)*.15
				tint := uint32(0xab7449)
				if stream(z) {
					tint = 0xb6f4e7
					size *= 3
				}
				w.tri(point(x-size, y, z), point(x+size, y, z), point(x, y+.025, z+.14), tint)
			}
		}
	}
}

func (w *landscape) pine(x, d, size float64) {
	h := ground(x, d) - .4
	if w.detailed {
		w.evergreen(x, d, h, size)
		return
	}
	w.quad(point(x-.16, h, d), point(x+.16, h, d), point(x+.12, h+size*.45, d), point(x-.12, h+size*.45, d), 0x624432)
	for tier := 0; tier < 3; tier++ {
		base := h + size*(.15+.22*float64(tier))
		radius := size * (.23 - .047*float64(tier))
		tip := point(x, base+size*.48, d)
		left, right, front := point(x-radius, base, d), point(x+radius, base, d), point(x, base-.1, d-radius)
		w.tri(left, tip, front, 0x31725a+uint32(tier)*0x0c0c01)
		w.tri(front, tip, right, 0x154a43+uint32(tier)*0x060b04)
		w.tri(left, right, tip, 0x286653)
	}
}

func (w *landscape) gate(d float64) {
	x := route(d)
	h := elevation(d)
	for _, side := range []float64{-1, 1} {
		a := x + side*roadWidth
		b := a + side*.85
		w.quad(point(a-.06, h-.2, d), point(a+.06, h-.2, d), point(a+.06, h+3.6, d), point(a-.06, h+3.6, d), 0x24363c)
		w.quad(point(a, h+.7, d), point(b, h+1, d), point(b, h+3.6, d), point(a, h+3.6, d), 0xfa4b19)
		for j := 0; j < 2; j++ {
			y := h + 1.3 + float64(j)*.8
			w.quad(point(a, y, d-.02), point(b, y+.38, d-.02), point(b, y+.68, d-.02), point(a, y+.3, d-.02), 0xfffade)
		}
	}
	if d == finish {
		for i := 0; i < 20; i++ {
			for j := 0; j < 2; j++ {
				a := x - roadWidth + float64(i)*.42
				y := h + 2.8 + float64(j)*.42
				tint := uint32(0x1b2834)
				if (i+j)%2 == 0 {
					tint = 0xfff9ef
				}
				w.quad(point(a, y, d), point(a+.42, y, d), point(a+.42, y+.42, d), point(a, y+.42, d), tint)
			}
		}
	}
}
