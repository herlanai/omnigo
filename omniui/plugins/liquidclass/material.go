// Package liquidclass implements the Frosted finish for native OmniUI controls.
// Elements share baseui's event, focus, animation and accessibility systems.
package liquidclass

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

// Theme returns an independent palette for a window or an offscreen Surface.
// The controls also work with an application's existing baseui theme.
func Theme(dark bool) ui.Theme {
	t := ui.NewTheme(dark)
	t.Background = rgb(0xf3f4f6)
	t.Surface = rgb(0xf9fbff)
	t.Text = rgb(0x293042)
	t.MutedText = rgb(0x535d74)
	t.Muted = rgb(0xe5eaf4)
	t.Border = rgb(0xc8d1e4)
	t.Accent = rgb(0x1469d5)
	t.AccentText = rgb(0xffffff)
	t.Focus = rgb(0x457ccd)
	t.Selection = rgb(0xcddfff)
	t.Hover = rgb(0xe0e8fa)
	t.Danger = rgb(0xbc2749)
	t.Scrollbar = alpha(rgb(0x546997), 127)
	t.Chart = [5]color.NRGBA{rgb(0x527bea), rgb(0x1ca99e), rgb(0xa279eb), rgb(0xf29c4a), rgb(0xe96988)}
	if dark {
		t.Background = rgb(0x131829)
		t.Surface = rgb(0x283047)
		t.Text = rgb(0xf2f6ff)
		t.MutedText = rgb(0xc8d2ea)
		t.Muted = rgb(0x333e57)
		t.Border = rgb(0x4d5b77)
		t.Accent = rgb(0x2d6ad2)
		t.Focus = rgb(0x96bbff)
		t.Selection = rgb(0x405983)
		t.Hover = rgb(0x3b4d6c)
		t.Danger = rgb(0xff90a3)
		t.Scrollbar = alpha(t.MutedText, 132)
		for i, c := range t.Chart {
			t.Chart[i] = mix(c, t.Text, .24)
		}
	}
	return t
}

func rgb(n uint32) color.NRGBA {
	return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}
}
func alpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }
func mix(a, b color.NRGBA, k float64) color.NRGBA {
	k = max(0, min(1, k))
	lerp := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k + .5) }
	return color.NRGBA{R: lerp(a.R, b.R), G: lerp(a.G, b.G), B: lerp(a.B, b.B), A: lerp(a.A, b.A)}
}
func darkTheme(t ui.Theme) bool { return t.Background.R < t.Text.R }
func milk(t ui.Theme) color.NRGBA {
	if darkTheme(t) {
		return alpha(rgb(0x1d1e22), 178)
	}
	return alpha(rgb(0xfafbff), 178)
}

// Frost applies the material to a baseui composition, including constructed
// descendants and floating panels. Explicit child painters keep precedence.
func Frost(e *ui.Element) *ui.Element {
	return e.AnimateSurface(true).WithSurfacePainter(paint, true)
}

// Material selects the amount of background transmission for a panel.
type Material uint8

const (
	Frosted Material = iota
	Clear
	Opaque
	// Thin makes a low-contrast pane for groups of controls.
	Thin
)
const Regular = Frosted

// Glass creates an unpadded glass surface for application content.
func Glass(id string, children ...*ui.Element) *ui.Element {
	return Card(id, children...).CornerRadius(32).Padding(0).Gap(0)
}

func Card(id string, children ...*ui.Element) *ui.Element {
	return PanelWithMaterial(id, Frosted, children...)
}

func Panel(id string, children ...*ui.Element) *ui.Element { return Card(id, children...) }
func PanelWithMaterial(id string, m Material, children ...*ui.Element) *ui.Element {
	if m > Thin {
		panic("liquidclass: invalid material")
	}
	e := ui.Card(id, children...).Padding(22).Gap(14).CornerRadius(22)
	if m == Frosted {
		return e.WithSurfacePainter(paint, false)
	}
	return e.WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
		if m == Thin {
			fill := alpha(rgb(0xffffff), 87)
			if darkTheme(p.Theme()) {
				fill = alpha(rgb(0x383f55), 63)
			}
			finish{fill: fill, radius: s.Radius, pane: true, shadow: 2}.draw(p, s.Bounds)
		} else if m == Opaque {
			p.Fill(s.Bounds, p.Theme().Surface, s.Radius)
			p.Stroke(s.Bounds, p.Theme().Border, s.Radius, 1)
		} else {
			optics.Lens{Radius: s.Radius, Blur: 2, Bend: 6, Tint: alpha(p.Theme().Surface, 55)}.Paint(p, s.Bounds)
		}
		return true
	}, false)
}

// LensOptions describes a custom optical layer in logical pixels. Zero radius
// and bend select the default curvature. Blur is clamped to 0..32.
type LensOptions struct {
	Radius, Bend, Magnification float64
	Blur                        int
	Tint                        color.NRGBA
}

func Lens(id string, o LensOptions, children ...*ui.Element) *ui.Element {
	for _, n := range []float64{o.Radius, o.Bend, o.Magnification} {
		if math.IsNaN(n) || math.IsInf(n, 0) {
			panic("liquidclass: invalid lens geometry")
		}
	}
	if o.Radius < 0 || o.Magnification < 0 {
		panic("liquidclass: invalid lens geometry")
	}
	if o.Radius == 0 {
		o.Radius = 22
	}
	if o.Bend == 0 {
		o.Bend = 4.5
	}
	return ui.Column(id, children...).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		fill := o.Tint
		if fill.A == 0 {
			fill = milk(p.Theme())
		}
		optics.Lens{Radius: o.Radius, Bend: o.Bend, Blur: max(0, min(32, o.Blur)), Magnification: o.Magnification, Tint: fill}.Paint(p, r)
	})
}

// A stationary grain field is sampled in local DIP. Moving the pointer moves
// only the reflected light and the prism, never the texture.
func grain(x, y int) float64 {
	n := uint32(x)*0x85ebca6b + uint32(y)*0xc2b2ae35
	n ^= n >> 16
	n *= 0x7feb352d
	n ^= n >> 15
	return float64(n&255)/255 - .5
}

type finish struct {
	fill                                    color.NRGBA
	radius, shadow                          float64
	prism, lit, cap, indicator, pane, popup bool
	light                                   float64
}

// The coloured reflections are intentionally asymmetric. Composite them in
// premultiplied space so their soft edges remain clear of the button label.
func prismAt(u, v float64) (float64, float64, float64, float64) {
	var red, green, blue, opacity float64
	for _, spot := range [...]struct {
		x, y, rx, ry, amount float64
		color                uint32
	}{
		{.75, .24, .2112, .672, .80, 0x358ee4}, {.70, .53, .2185, .5985, .71, 0x6352d9},
		{.63, .78, .2522, .5238, .65, 0xff7776}, {.90, .40, .20, .62, .44, 0xffba66},
	} {
		x, y := (u-spot.x)/spot.rx, (v-spot.y)/spot.ry
		weight := (1 - opacity) * spot.amount * max(0, 1-math.Sqrt(x*x+y*y))
		c := rgb(spot.color)
		red += weight * float64(c.R)
		green += weight * float64(c.G)
		blue += weight * float64(c.B)
		opacity += weight
	}
	return red, green, blue, opacity
}

// roundDistance measures from the rounded rectangle's surface in DIP.
// Evaluate the offset interior and exterior shadows against the same shape.
func roundDistance(x, y, halfW, halfH, radius float64) float64 {
	dx, dy := math.Abs(x)-halfW+radius, math.Abs(y)-halfH+radius
	if dx <= 0 || dy <= 0 {
		return max(dx, dy) - radius
	}
	return math.Sqrt(dx*dx+dy*dy) - radius
}

// Approximate a blurred step with a smooth cubic over four standard deviations.
func softEdge(distance, sigma float64) float64 {
	t := max(0, min(1, .5-distance/(4*sigma)))
	return t * t * (3 - 2*t)
}

func (f finish) castShadow(p *ui.Painter, r ui.Rect, radius float64) {
	if f.shadow <= 0 {
		return
	}
	// Offset, blur and negative spread are separate. An even halo around
	// the top edge makes translucent controls appear to have a dark outline.
	sigma := min(10, max(4, f.shadow*1.6))
	offset, shrink, opacity := 1.15*sigma, .92*sigma, .15
	contact := .04
	switch {
	case f.pane:
		sigma, offset, shrink, opacity, contact = 10, 5, 0, .023, 0
	case f.popup:
		sigma, offset, shrink, opacity, contact = 19, 12, 8, .30, .07
	case f.indicator:
		sigma, offset, shrink, opacity, contact = 3, 2, 0, .125, 0
	case f.cap:
		sigma, offset, shrink, opacity, contact = 5, 4, 3, .11, .028
	}
	hw, hh := r.W/2, r.H/2
	p.ShadeShadow(r, radius, 2*sigma+offset, func(x, y float64) color.NRGBA {
		x -= hw
		y -= hh
		d := roundDistance(x, y-offset, hw, hh, radius)
		a := opacity * softEdge(d+shrink, sigma)
		if contact != 0 {
			a += contact * softEdge(roundDistance(x, y-1, hw, hh, radius), 1)
		}
		return color.NRGBA{R: 35, G: 48, B: 76, A: uint8(255*a + .5)}
	})
}

// A directional lip fades away along both side walls. This is the only
// exterior reflection on Frosted. The refractive Clear lens is independent.
func lip(k float64) float64 {
	switch {
	case k < .23:
		return 1 - .6*max(0, k-.02)/.21
	case k < .46:
		return .40 * (.46 - k) / .23
	case k < .68:
		return .20 * (k - .46) / .22
	default:
		return .20 + .667*min(1, (k-.68)/.28)
	}
}

func (f finish) draw(p *ui.Painter, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 || p.Clip().W <= 0 || p.Clip().H <= 0 {
		return
	}
	hw, hh := r.W/2, r.H/2
	radius := max(0, min(f.radius, hw, hh))
	dark := darkTheme(p.Theme())
	// Capture before drawing shadows. A rounded-rect snapshot of an already
	// shadowed face feeds the dark corners back into the blur.
	src := p.Snapshot(r)
	f.castShadow(p, r, radius)
	if src == nil {
		p.Fill(r, f.fill, radius)
		return
	}
	blur := 18
	switch {
	case f.cap || f.prism:
		blur = 2
	case f.pane:
		blur = 6
	case f.popup:
		blur = 9
	}
	if f.fill.A < 255 {
		src = optics.BlurPasses(src, blur-1, blur, blur)
	}
	if src == nil {
		p.Fill(r, f.fill, radius)
		return
	}
	// Light is evaluated in local coordinates, independent of scroll offset.
	// Compose the grain, lighting and tint in a single logical-pixel layer.
	// Only the silhouette and its subpixel lip are rasterized at output DPI.
	tint := .06
	if f.cap || f.popup || f.fill.A > 232 {
		tint = .025
	}
	fill := float64(f.fill.A) / 255
	rim := 255.
	if dark {
		rim = 132
	}
	em := max(12, min(18, r.H*.32))
	if f.prism {
		em = max(15, min(18, r.H*.32))
	}
	for y := 0; y < src.Rect.Dy(); y++ {
		row := src.Pix[y*src.Stride:]
		dy := float64(y) + .5 - hh
		for x := 0; x < src.Rect.Dx(); x++ {
			c := row[x*4:][:4]
			if c[3] == 0 && f.fill.A < 255 {
				c[0], c[1], c[2], c[3] = f.fill.R, f.fill.G, f.fill.B, f.fill.A
				continue
			}
			dx := float64(x) + .5 - hw
			u, v := (dx+hw)/r.W, (dy+hh)/r.H
			k := .5 + (.342*dx+.940*dy)/(.342*r.W+.940*r.H)
			sheen := .0667*max(0, min(1, (.52-k)/.48)) + .208*max(0, (k-.52)/.48)
			var red, green, blue, reflection, shade float64
			if f.prism {
				red, green, blue, reflection = prismAt(u-(f.light-.5)*.22, v)
				k = .5 + (.139*dx+.990*dy)/(.139*r.W+.990*r.H)
				shade = .047 * min(1, max(0, (.43-k)/.27))
				sheen = .133*max(0, min(1, (k-.43)/.36)) + .267*max(0, (k-.79)/.21)
			}
			if f.lit {
				light := (u - f.light) * r.W / 90
				sheen += .288 * max(0, 1-math.Sqrt(light*light+(dy+hh)*(dy+hh)/8100))
			}
			// Insets have an offset and a negative spread. Neither side
			// should look like a second outline around a pill.
			upper, lower, glow := 0., 0., 0.
			if !f.pane {
				if f.indicator {
					glow = .66 * softEdge(-roundDistance(dx, dy-1, hw, hh, radius), 1)
				} else {
					glow = .58 * softEdge(-roundDistance(dx, dy-1, hw, hh, radius), .55)
					if f.popup {
						lower = .102 * softEdge(-roundDistance(dx, dy, hw, hh, radius), 9)
					} else {
						upper = .122 * softEdge(.3*em-roundDistance(dx, dy-.38*em, hw, hh, radius), .425*em)
						lower = .278 * softEdge(.1*em-roundDistance(dx, dy+.32*em, hw, hh, radius), .4*em)
					}
				}
			}
			luma := .213*float64(c[0]) + .715*float64(c[1]) + .072*float64(c[2])
			noise := 6.5 + grain(x, y)*6
			channel := func(i int, base uint8, prism, ink float64) uint8 {
				back := luma + 1.15*(float64(c[i])-luma)
				b := back + (float64(base)-back)*fill
				b = prism + (b+(255-b)*tint)*(1-reflection)
				b += (110 - b) * shade
				b += (255 - b) * sheen
				b = b*.949 + noise
				b += (255 - b) * lower
				b += (ink - b) * upper
				b += (rim - b) * glow
				return uint8(max(0, min(255, b+.5)))
			}
			c[0], c[1], c[2], c[3] = channel(0, f.fill.R, red, 59), channel(1, f.fill.G, green, 67), channel(2, f.fill.B, blue, 80), 255
		}
	}
	p.Image(r, src, radius)
	p.ShadeStroke(r, radius, .8, func(u, v float64) color.NRGBA {
		k := (.559*r.W*u + .829*r.H*v) / (.559*r.W + .829*r.H)
		a := .43 * lip(k)
		if f.pane {
			base := .80
			if dark {
				base = .07
			}
			a += base * (1 - a)
		}
		return alpha(rgb(0xffffff), uint8(255*a+.5))
	})
}
