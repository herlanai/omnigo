package flight

import (
	"image"
	"image/color"
	"math"
	"math/rand"

	gpu "github.com/herlanai/omnigo/omniui/plugins/game/gpu"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

type vec = s.Vec3
type tint = color.NRGBA

func v(x, y, z float64) vec { return vec{X: x, Y: y, Z: z} }
func rgb(n uint32) tint     { return tint{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255} }
func mix(a, b tint, f float64) tint {
	inv := 1 - f
	return tint{R: uint8(float64(a.R)*inv + float64(b.R)*f), G: uint8(float64(a.G)*inv + float64(b.G)*f), B: uint8(float64(a.B)*inv + float64(b.B)*f), A: 255}
}
func shade(c tint, f float64) tint {
	if f > 1 {
		return mix(c, rgb(0xffe2af), min(1, f-1))
	}
	return mix(rgb(0x0e2638), c, max(0, f))
}
func opening(x, y float64) bool {
	// Match the radial sections of the Blender tunnel, leaving suit clearance.
	a := math.Atan2(y/78, x/46)
	rim := 1 + .085*math.Sin(3*a) + .051*math.Cos(5*a) + .039*math.Sin(11*a) + .019*math.Cos(23*a)
	return math.Hypot(x/46, y/78) < rim-.029
}
func ground(x, d float64) float64 {
	h := max(-.4, altitude(d)-155)
	width := 50 + 9*math.Sin(d*.018)
	wall := smooth((math.Abs(x) - width) / 94)
	return h + wall*(163+37*math.Sin(d*.024+x*.02)+13*math.Sin(.054*d+x*.056)+5*math.Cos(.124*x-d*.06))*(1-smooth((d-2050)/390))
}

type landscape struct {
	sections      [44]mesh
	visibleBlocks [44][]block
	frame         mesh
	suit          []point
	gpu           *gpu.Stream
	renderer      s.Renderer
	cpu           []s.Triangle
	sky           *image.NRGBA
}

func (l *landscape) bucket(d float64) *mesh {
	return &l.sections[min(len(l.sections)-1, max(0, int(d/100)))]
}

// A sprite is a transparent orthographic render of the Blender spruce.
// Crossed planes retain volume when passing a stand of trees at speed.
func tree(m *mesh, p vec, h, seed float64) {
	c := float4{float32(.69 + .42*seed), float32(.71 + .41*seed), float32(.78 + .21*seed), 1}
	for _, a := range []float64{seed - .5, seed + 1.07} {
		dx := v(math.Cos(a), 0, math.Sin(a)).Scale(h * .25)
		for _, uv := range [...][2]float32{{0, 0}, {0, 1}, {1, 1}, {0, 0}, {1, 1}, {1, 0}} {
			q := p.Add(dx.Scale(float64(uv[0]*2 - 1))).Add(v(0, h*(1-float64(uv[1])), 0))
			m.vertex(q, pine, c, float4{uv[0], uv[1]})
		}
	}
}
func (l *landscape) build() {
	rng := rand.New(rand.NewSource(621))
	identity := basis{v(1, 0, 0), v(0, 1, 0), v(0, 0, 1)}
	lib := models()
	l.suit = make([]point, len(lib.pilot.points))
	bridge := l.bucket(arch)
	at := v(0, altitude(arch), -arch)
	bridge.addModel(lib.bridge, at, identity, v(1, 1, 1), nil)
	for _, pt := range lib.bridge.points {
		if pt.p.Y > 104 && math.Abs(pt.n.Y) > .49 && rng.Float64() < .7 {
			tree(bridge, at.Add(pt.p).Sub(v(0, 2, 0)), 6+12*rng.Float64(), rng.Float64())
		}
	}
	for i := -6; i < 310; i++ {
		d := float64(i) * 10
		m := l.bucket(d)
		terrain := func(x, d float64) vec { return v(center(d)+x, ground(x, d), -d) }
		for j := -22; j < 22; j++ {
			x := float64(j) * 9
			tag := float32(limestone)
			if math.Abs(x+4) < 52 || d > 2160 {
				tag = meadow
			}
			for _, sample := range [6][2]float64{{0, 0}, {9, 0}, {9, 10}, {0, 0}, {9, 10}, {0, 10}} {
				u, z := x+sample[0], d+sample[1]
				a := terrain(u+3, z).Sub(terrain(u-3, z))
				b := terrain(u, z+3).Sub(terrain(u, z-3))
				n := unit(a.Cross(b))
				m.vertex(terrain(u, z), tag, float4{1, 1, 1, 1}, vector(n, 0))
			}
			if math.Abs(x) > 28 && math.Abs(x) < 185 && rng.Float64() < .94 {
				t, s := x+rng.Float64()*9, d+rng.Float64()*10
				tree(m, terrain(t, s).Sub(v(0, 2, 0)), 10+18*rng.Float64(), rng.Float64())
			}
		}
		if d < 2280 {
			water := func(z, side float64) vec {
				return v(center(z)+12*math.Sin(z*.019)+side*(10+3*math.Cos(.026*z)), max(-.4, altitude(z)-155)+.6, -z)
			}
			m.panel(water(d, -1), water(d, 1), water(d+10, 1), water(d+10, -1), rgb(0x408c91), river)
		}
	}
	scratch := make([]point, len(lib.spire.points))
	tower := func(x, d, top, r, h float64, near bool) {
		m := l.bucket(d)
		angle := rng.Float64() * math.Pi * 2
		sa, ca := math.Sincos(angle)
		b := basis{v(ca, 0, sa), v(0, 1, 0), v(-sa, 0, ca)}
		origin := v(x, top, -d)
		m.addModel(lib.spire, origin, b, v(r, h, r*.94), scratch)
		if near {
			for i := 0; i < 36; i++ {
				q := scratch[len(scratch)-84+rng.Intn(56)].p
				tree(m, q.Sub(v(0, 3, 0)), 8+rng.Float64()*14, rng.Float64())
			}
		}
	}
	for _, side := range []float64{-1, 1} {
		for i := range 32 {
			d := float64(i)*96 + rng.Float64()*60
			r := 39 + 47*rng.Float64()
			tower(center(d)+side*(139+r*1.24+rng.Float64()*65), d, altitude(d)+rng.Float64()*173-40, r, 575, true)
		}
		for i := range 44 {
			d := float64(i) * 83
			tower(side*(406+rng.Float64()*529), d, altitude(d)+rng.Float64()*428, 77+rng.Float64()*103, 880, false)
		}
	}
	for i := -9; i <= 9; i++ {
		tower(float64(i)*139, 3210+rng.Float64()*190, 83+243*rng.Float64(), 162, 711, false)
	}
	for j := range 4 {
		f := float64(j) * math.Pi / 2
		for i := range 18 {
			a := f + float64(i)*.075
			at := func(t, r float64) vec { return v(math.Cos(t)*r, .13, -length+math.Sin(t)*r) }
			l.bucket(length).quad(at(a, 10), at(a, 12), at(a+.075, 12), at(a+.075, 10), rgb(0xffefb2))
		}
	}
}

// Keep contiguous triangle runs, so only visible terrain needs to cross
// the CPU/Metal boundary each frame. Each run has a world-space AABB.
type block struct {
	center, extent vec
	vertices       mesh
}

func (l *landscape) indexTerrain() {
	for i, section := range l.sections {
		for len(section) > 0 {
			count := min(3*96, len(section))
			vertices := section[:count]
			section = section[count:]
			low, high := vertices[0].Position, vertices[0].Position
			for _, p := range vertices {
				for j := range 3 {
					low[j] = min(low[j], p.Position[j])
					high[j] = max(high[j], p.Position[j])
				}
			}
			lo := v(float64(low[0]), float64(low[1]), float64(low[2]))
			hi := v(float64(high[0]), float64(high[1]), float64(high[2]))
			l.visibleBlocks[i] = append(l.visibleBlocks[i], block{lo.Add(hi).Scale(.5), hi.Sub(lo).Scale(.5), vertices})
		}
	}
}

func (g *Game) collectVisible(cam s.Camera, aspect float64) {
	right, up, forward, tan, _ := cam.Basis()
	sides := forward.Scale(tan * aspect)
	vertical := forward.Scale(tan)
	planes := [...]vec{forward, sides.Add(right), sides.Sub(right), vertical.Add(up), vertical.Sub(up)}
	for i := max(0, int(g.d/100)-2); i < min(len(g.sections), int(g.d/100)+17); i++ {
	next:
		for _, b := range g.visibleBlocks[i] {
			d := b.center.Sub(cam.Position)
			for _, n := range planes {
				extent := math.Abs(n.X)*b.extent.X + math.Abs(n.Y)*b.extent.Y + math.Abs(n.Z)*b.extent.Z
				if n.Dot(d)+extent < 0 {
					continue next
				}
			}
			g.frame = append(g.frame, b.vertices...)
		}
	}
}
