package flight

import (
	"image"
	"math"

	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

// Sky coordinates are slopes in camera space, so the sun stays pinned to
// the landscape when changing pitch or banking.
func makeSky() *image.NRGBA {
	sky := image.NewNRGBA(image.Rect(0, 0, 1600, 540))
	for y := range 540 {
		h := float64(370-y) / 600
		for x := range 1600 {
			u := float64(x-800) / 600
			r := math.Hypot(u-.19, h-.215)
			c := mix(rgb(0xffe5bb), rgb(0x108fc1), smooth((h+.04)/.41))
			c = mix(c, rgb(0xffcd85), .83*math.Exp(-r*5))
			c = mix(c, rgb(0xfffada), 1-smooth((r-.041)/.036))
			sky.SetNRGBA(x, y, c)
		}
	}
	return sky
}

func (p *pilot) camera() s.Camera {
	c := s.DefaultCamera()
	open := p.chute()
	c.Far = 2200
	c.Near = .32
	c.FOV = .95 + .045*p.diveAngle
	yaw := (center(p.d+90)-center(p.d))/90 + p.bank*.16
	c.Up = v(.07*p.bank, 1, 0)
	c.Position = p.pos()
	if !p.first {
		c.Position = c.Position.Add(v(-yaw*4.88, 2.10+1.93*open, 4.88+6.12*open))
	}
	c.Target = c.Position.Add(v(yaw, -.211-.1*p.diveAngle-.01*open, -1))
	return c
}

func (m *mesh) hoop(t gate, active bool) {
	at := func(i int, r float64) vec {
		a := float64(i) * math.Pi / 64
		return v(center(t.d)+t.x+math.Cos(a)*r, altitude(t.d)+t.y+math.Sin(a)*r, -t.d)
	}
	for i := range 128 {
		col := rgb(0xffbe26)
		if !active {
			col = rgb(0x6affef)
		}
		outer := radius + 1.5
		if (i+2)%32 < 4 {
			outer += 1.2
			col = rgb(0xfff8dc)
		}
		m.quad(at(i, radius), at(i, outer), at(i+1, outer), at(i+1, radius), col)
		m.quad(at(i, outer), at(i, outer+.52), at(i+1, outer+.52), at(i+1, outer), rgb(0xef5119))
		if i%8 < 6 {
			m.quad(at(i, radius-.39), at(i, radius), at(i+1, radius), at(i+1, radius-.39), rgb(0xffffdc))
		}
	}
}

func (g *Game) render(w, h int) (*image.NRGBA, error) {
	cam := g.camera()
	g.frame = g.frame[:0]
	g.collectVisible(cam, float64(w)/float64(h))
	for j := g.next; j < len(course) && course[j].d-g.d < 520; j++ {
		g.frame.hoop(course[j], j == g.next)
	}
	if !g.first {
		g.frame.flier(&g.pilot, g.suit)
	}
	if g.gpu != nil {
		right, up, forward, tan, _ := cam.Basis()
		at := func(x, y float64) vec {
			return cam.Position.Add(forward.Add(right.Scale(x * tan * float64(w) / float64(h))).Add(up.Scale(y * tan)).Scale(cam.Far * .89))
		}
		g.frame.panel(at(-1, -1), at(-1, 1), at(1, 1), at(1, -1), rgb(0xffffff), atmosphere)
		return g.gpu.Render(cam, w, h, g.frame)
	}
	return g.fallback(cam, w, h)
}

// Headless and non-Metal hosts retain the Blender meshes and the same
// collision geometry. Their flat CPU renderer has no texture sampler.
func (g *Game) fallback(cam s.Camera, w, h int) (*image.NRGBA, error) {
	g.cpu = g.cpu[:0]
	if g.sky == nil {
		g.sky = makeSky()
	}
	pos := func(p float4) vec { return v(float64(p[0]), float64(p[1]), float64(p[2])) }
	for i := 0; i < len(g.frame); i += 3 {
		a, b, c := g.frame[i], g.frame[i+1], g.frame[i+2]
		tag := int(a.Position[3])
		if tag == pine {
			continue
		}
		p, q, r := pos(a.Position), pos(b.Position), pos(c.Position)
		depth := cam.Position.Z - (p.Z+q.Z+r.Z)/3
		if depth < -130 || depth > 1740 {
			continue
		}
		col := tint{R: uint8(255 * a.Color[0]), G: uint8(255 * a.Color[1]), B: uint8(255 * a.Color[2]), A: 255}
		if tag == meadow {
			col = rgb(0x689456)
		}
		if tag == limestone {
			col = rgb(0x66736a)
		}
		if tag != solid {
			n := pos(a.Data)
			if n.Dot(cam.Position.Sub(p)) < 0 {
				n = n.Scale(-1)
			}
			col = shade(col, .72+.48*n.Dot(v(.61, .75, -.27)))
			col = mix(col, rgb(0xffe5bb), clamp((depth-45)/1390, 0, 1))
		}
		g.cpu = append(g.cpu, s.Triangle{A: p, B: q, C: r, Color: col})
	}
	img, _, err := g.renderer.Render(s.Scene{Triangles: g.cpu}, cam, w, h)
	if err != nil {
		return nil, err
	}
	right, up, forward, tan, _ := cam.Basis()
	step := right.Scale(2 * tan / float64(h))
	for y := range h {
		row := forward.Add(up.Scale((1 - 2*float64(y)/float64(h)) * tan)).Sub(step.Scale(float64(w) / 2))
		for x := range w {
			j := y*img.Stride + 4*x
			if img.Pix[j+3] != 0 {
				continue
			}
			dir := row.Add(step.Scale(float64(x)))
			k := 600 / max(.1, -dir.Z)
			u := min(1599, max(0, int(800+k*dir.X)))
			v := min(539, max(0, int(370-k*dir.Y)))
			i := v*g.sky.Stride + 4*u
			copy(img.Pix[j:j+4], g.sky.Pix[i:i+4])
		}
	}
	return img, nil
}
