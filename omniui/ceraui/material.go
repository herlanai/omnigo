package ceraui

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"image/color"
	"math"
)

type material uint8

const (
	panel material = iota
	keycap
	socket
	tinyInset
	floating
	actionFill
	progressFill
	flat
	transparent
	trackOff
	trackOn
	thumbOn
	rail
	actionDown
	actionFlat
	uploadBody
	uploadRim
	uploadWell
	uploadRing
	uploadCap
	browseKey
	dockRim
	dockWell
	dockAction
	dockSelection
)

func inset(r ui.Rect, n float64) ui.Rect {
	return ui.Rect{X: r.X + n, Y: r.Y + n, W: max(0, r.W-2*n), H: max(0, r.H-2*n)}
}

// Each layer is projected against the rounded outline. The normal integral
// models the coverage of a Gaussian-blurred edge. Only the narrow bands near
// the outline need shading, even when a panel spans the entire window.
type shadowLayer struct {
	x, y, blur, spread float64
	color              color.NRGBA
}

var normalTable = func() (v [1025]float64) {
	for i := range v {
		v[i] = .5 * math.Erfc((float64(i)/128-4)/math.Sqrt2)
	}
	return
}()

func (s shadowLayer) coverage(x, y, w, h, r, scale float64, inner bool) float64 {
	dx := math.Abs(x-s.x-w/2) - w/2 + r
	dy := math.Abs(y-s.y-h/2) - h/2 + r
	d := max(dx, dy)
	if dx > 0 && dy > 0 {
		d = math.Sqrt(dx*dx + dy*dy)
	}
	d -= r
	if inner {
		d = -d
	}
	d -= s.spread
	if s.blur == 0 {
		return max(0, min(1, .5-d*scale))
	}
	return normalTable[min(1024, max(0, int(512.5+d*256/s.blur)))]
}

type enamel struct {
	angle        float64
	a, b, c      color.NRGBA
	lo, mid, hi  float64
	inner, outer []shadowLayer
}

func gradient3(angle float64, a, b, c color.NRGBA, mid float64) enamel {
	return enamel{angle: angle, a: a, b: b, c: c, mid: mid, hi: 1}
}
func gradient2(angle float64, a, b color.NRGBA) enamel {
	return gradient3(angle, a, mix(a, b, .5), b, .5)
}
func (t Theme) material(m material) enamel {
	p := t.Palette()
	body := p.Porcelain
	rim := []shadowLayer{{1.6, 1.6, 1.4, -.6, p.Light}, {-1.2, -1.3, 1.4, -.5, p.Bevel}, {2, 3, 6, -3, p.Light}}
	tiny := []shadowLayer{{.7, 1.2, 1.5, 0, p.Contact}, {1, 2, 4, -1, p.Shadow}}
	key := gradient3(148, mix(body, t.choose(0xffffff, 0x5f5b55), .77), mix(body, t.choose(0xffffff, 0x686158), .2), mix(body, t.choose(0x695d59, 0), .04), .45)
	key.lo, key.hi = .02, .92
	key.inner = rim
	key.outer = []shadowLayer{{.3, .6, 1, 0, p.Contact}, {1, 2, 3, -1, p.Contact}, {2, 5, 8, -3, p.Shadow}}
	well := gradient3(156, mix(p.Well, t.choose(0x847b75, 0), .16), p.Well, mix(p.Well, t.choose(0xfffef5, 0x34312d), .38), .59)
	well.inner = tiny
	well.outer = []shadowLayer{{0, -.4, .8, 1, p.Light}, {.6, .85, 1, .6, p.Bevel}}
	switch m {
	case panel, floating:
		face := gradient3(146, mix(body, t.choose(0xfffefc, 0x56534c), .52), body, mix(body, t.choose(0x827e71, 0x090806), .08), .52)
		face.inner = rim
		face.outer = []shadowLayer{{0, 0, 0, .6, p.Line}, {.5, 1.2, 1, 0, p.Bevel}, {1, 3, 7, -3, p.Contact}, {7, 15, 24, -10, p.Shadow}}
		if m == floating {
			face.outer = []shadowLayer{{1, 2, 3, -1, p.Contact}, {2, 6, 12, -4, p.Shadow}, {8, 22, 36, -11, p.Shadow}}
		}
		return face
	case socket:
		well.inner = []shadowLayer{{0, 0, 0, .8, p.Bevel}, {1.1, 1.6, 1.7, -.35, p.Contact}, {2.5, 3, 7, -2, p.Shadow}, {-1.5, -1.5, 4, -2, p.Light}}
		well.outer = []shadowLayer{{-1, -1, 1.3, 1, p.Light}, {.8, 1, 1, .65, p.Bevel}}
		return well
	case tinyInset:
		return well
	case trackOff, trackOn, rail:
		c := p.Track
		if m == trackOn {
			c = p.Accent
		}
		well.angle = 155
		well.a, well.b, well.c = mix(c, rgb(0), 1./15), c, mix(c, rgb(0xffffff), 2./15)
		well.mid = .45
		if m == rail {
			v := mix(p.Well, t.choose(0x877668, 0), .23)
			well.a, well.b, well.c = v, v, v
		}
		return well
	case thumbOn:
		l := gradient2(145, mix(body, t.choose(0xffffff, 0x4f4c45), .76), mix(body, t.choose(0xc3b9b2, 0), .18))
		l.inner = rim
		l.outer = []shadowLayer{{.5, 1, 1.2, 0, p.Contact}, {1, 2, 4, 0, p.Shadow}}
		return l
	case actionFill, actionFlat, actionDown:
		a := p.Accent
		l := gradient3(155, mix(a, rgb(0xffffff), .17), a, mix(a, rgb(0), .13), .57)
		if m == actionFlat {
			return l
		}
		if m == actionDown {
			l.a, l.c = a, a
			l.inner = []shadowLayer{{1, 2, 4, 0, p.Contact}, {-1, -1, 3, 0, rgba(0xffffff33)}}
			l.outer = []shadowLayer{{0, 1, 1, 0, p.Light}}
			return l
		}
		light := rgba(0xffffff61)
		if t.Dark {
			light.A = 236
		}
		l.inner = []shadowLayer{{.8, 1.1, 1.2, 0, light}, {-.8, -1.5, 1.8, 0, rgba(0x00000033)}}
		l.outer = []shadowLayer{{0, 1, 1, 0, p.Contact}, {.5, 2, 5, -1.5, p.Contact}, {3, 5, 10, -4, p.Shadow}}
		return l
	case progressFill:
		l := gradient2(180, mix(p.Accent, rgb(0), .1), mix(p.Accent, rgb(0xffffff), .12))
		l.inner = []shadowLayer{{0, 1, 1, 0, rgba(0x00000022)}, {0, -.5, 1, 0, rgba(0xffffff33)}}
		return l
	case uploadBody, uploadRim, uploadCap, browseKey:
		top := mix(body, t.choose(0xffffff, 0x5e5e5d), .27)
		base := mix(body, rgb(0x130c09), .05)
		l := gradient3(154, top, body, base, .56)
		switch m {
		case uploadBody:
			l = gradient2(145, top, base)
			l.inner = []shadowLayer{{1, 1, 1, .3, p.Light}, {3, 4, 5, -3, p.Light}, {-1, -1, 3, -1, p.Bevel}}
			l.outer = []shadowLayer{{0, 0, 0, .6, p.Line}, {.8, 1.3, 2, 0, p.Contact}, {4, 8, 14, -7, p.Shadow}, {14, 25, 36, -12, p.Shadow}, {12, 32, 33, -22, p.Bevel}}
		case uploadRim:
			l.inner = []shadowLayer{{1, 1, 1.4, .2, p.Light}, {-1, -1, 2, 0, p.Bevel}}
			l.outer = []shadowLayer{{.5, .75, 1.4, 0, p.Bevel}, {0, 0, .7, 0, p.Bevel}}
		default:
			if m == browseKey {
				l = key
			}
			l.inner = []shadowLayer{{1.5, 2, 2, -.5, p.Light}, {-1, -1, 2, -.5, p.Bevel}}
			l.outer = []shadowLayer{{1, 1.5, 2, 0, p.Contact}, {3, 6, 9, -3, p.Shadow}, {1, 2, 4, -2, p.Contact}, {2, 2, 3, -1, p.Bevel}}
		}
		return l
	case uploadWell, uploadRing:
		well.inner = []shadowLayer{{0, 0, 0, 1, p.Contact}, {1.8, 2, 3, -1, p.Contact}, {4, 7, 12, -5, p.Shadow}, {-2, -2, 6, -2, p.Light}}
		well.outer = []shadowLayer{{0, .7, .6, 0, p.Light}}
		return well
	case dockWell:
		well.inner = []shadowLayer{{0, 0, 0, .8, p.Contact}, {1, 2, 2, 0, p.Contact}, {2, 6, 10, -2, p.Bevel}, {-1, -2, 3, 0, p.Light}}
		well.outer = []shadowLayer{{0, 1, 1, 0, p.Light}}
		return well
	case dockRim:
		key.outer = []shadowLayer{{0, 0, 0, .65, p.Bevel}, {0, 1, 2, 0, p.Contact}, {2, 5, 7, -3, p.Bevel}, {5, 13, 20, -8, p.Contact}}
	case dockSelection:
		key.outer = []shadowLayer{{0, 0, 0, .65, p.Bevel}, {1, 2, 2, 0, p.Contact}, {2, 5, 7, -2, p.Contact}}
	case dockAction:
		key.outer = []shadowLayer{{0, 0, 0, .65, p.Bevel}, {0, 1, 1.5, 0, p.Contact}, {2, 4, 5, -1, p.Contact}, {3, 10, 13, -3, p.Bevel}}
	}
	return key
}

func (t Theme) paint(p *ui.Painter, r ui.Rect, m material, radius float64) {
	t.drawMaterial(p, r, m, radius, 1, 1)
}

func (t Theme) drawMaterial(p *ui.Painter, r ui.Rect, m material, radius, opacity, brightness float64) {
	if m == transparent || r.W <= 0 || r.H <= 0 || opacity <= 0 {
		return
	}
	if radius < 0 {
		radius = min(r.W, r.H) / 2
	}
	radius = min(radius, r.W/2, r.H/2)
	if m == flat {
		p.Fill(r, alpha(t.Palette().Page, opacity), radius)
		return
	}
	e := t.material(m)
	scale := p.Scale()
	extent := func(layers []shadowLayer) float64 {
		var edge float64
		for _, s := range layers {
			edge = max(edge, max(math.Abs(s.x), math.Abs(s.y))+s.spread+2*s.blur)
		}
		return edge + 1/scale
	}
	if len(e.outer) > 0 {
		p.ShadeShadow(r, radius, extent(e.outer), func(x, y float64) color.NRGBA {
			var a, red, green, blue float64
			for _, s := range e.outer {
				k := s.coverage(x, y, r.W, r.H, radius, scale, false) * float64(s.color.A) / 255 * (1 - a)
				red += k * float64(s.color.R)
				green += k * float64(s.color.G)
				blue += k * float64(s.color.B)
				a += k
			}
			if a <= 0 {
				return color.NRGBA{}
			}
			return color.NRGBA{R: uint8(red/a + .5), G: uint8(green/a + .5), B: uint8(blue/a + .5), A: uint8(a*255*opacity + .5)}
		})
	}
	band := extent(e.inner)
	angle := e.angle * math.Pi / 180
	dx, dy := r.W*math.Sin(angle), -r.H*math.Cos(angle)
	length := math.Abs(dx) + math.Abs(dy)
	dx /= length
	dy /= length
	tint := t.choose(0x544d48, 0)
	p.ShadeRounded(r, radius, func(u, v, edge float64) color.NRGBA {
		d := .5 + (u-.5)*dx + (v-.5)*dy
		var c color.NRGBA
		if d < e.mid {
			c = mix(e.a, e.b, (d-e.lo)/(e.mid-e.lo))
		} else {
			c = mix(e.b, e.c, (d-e.mid)/(e.hi-e.mid))
		}
		if m == uploadWell {
			c = mix(c, tint, max(0, 1-(.43*u+.57*v)/.74)*2/15)
		}
		if edge >= -band {
			for i := len(e.inner) - 1; i >= 0; i-- {
				s := e.inner[i]
				k := s.coverage(u*r.W, v*r.H, r.W, r.H, radius, scale, true) * float64(s.color.A) / 255
				if k > 0 {
					c = mix(c, s.color, k)
				}
			}
		}
		if brightness != 1 {
			c.R = uint8(min(255, float64(c.R)*brightness))
			c.G = uint8(min(255, float64(c.G)*brightness))
			c.B = uint8(min(255, float64(c.B)*brightness))
		}
		c.A = uint8(255*opacity + .5)
		return c
	})
}

func (t Theme) skin(e *ui.Element, m material, radius float64) *ui.Element {
	return e.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		opacity := 1.
		if a.Disabled {
			opacity = .52
		}
		t.drawMaterial(p, a.Bounds, m, radius, opacity, 1)
		if a.Invalid {
			p.Stroke(a.Bounds, t.Palette().Error, radius, 2)
		}
		return true
	}, false)
}

// style handles the built-in children of a composite. Explicit child painters
// take precedence over the inherited painter.
func (t Theme) style(e *ui.Element) *ui.Element {
	return e.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		m, rad := keycap, a.Radius
		switch a.Kind {
		case ui.CardKind:
			m = t.finish(panel)
			rad = 26
		case ui.ModalKind, ui.PopupKind:
			m = floating
			rad = 26
		case ui.InputKind, ui.TextareaKind:
			m = socket
			rad = 18
		case ui.ButtonKind, ui.BadgeKind:
			rad = -1
			if a.Variant == ui.Ghost && !a.Selected && !a.Pressed {
				if a.Hovered {
					p.Fill(a.Bounds, t.Palette().Recess, a.Radius)
				}
				return true
			}
			if a.Pressed {
				m = socket
			}
		case ui.CheckboxKind, ui.RadioKind, ui.SwitchKind:
			if a.Part == ui.SurfaceThumb {
				m = keycap
			} else if !a.Checked {
				m = trackOff
			} else if a.Kind != ui.RadioKind {
				m = actionFill
			}
		case ui.ProgressKind, ui.SliderKind:
			if a.Part == ui.SurfaceValue {
				m = progressFill
			} else if a.Part == ui.SurfaceTrack {
				m = rail
			}
		default:
			return false
		}
		opacity := 1.
		if a.Disabled {
			opacity = .52
		}
		t.drawMaterial(p, a.Bounds, m, rad, opacity, 1)
		if a.Invalid {
			p.Stroke(a.Bounds, t.Palette().Error, rad, 2)
		}
		return true
	}, true)
}
