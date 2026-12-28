// Package ceraui implements Cera UI's ceramic controls as native Go baseui
// elements. A Theme is an immutable-by-convention provider. Copy it to change
// a subtree's finish or glaze without changing any global state.
package ceraui

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type Glaze string

const (
	Ivory   Glaze = "ivory"
	Celadon Glaze = "celadon"
	Mist    Glaze = "mist"
	Rose    Glaze = "rose"
	Lilac   Glaze = "lilac"
)

type Finish string

const (
	Raised Finish = "raised"
	Inset  Finish = "inset"
	Flat   Finish = "flat"
)

// The zero Theme uses light ivory with raised panels and keys.
type Theme struct {
	Dark   bool
	Glaze  Glaze
	Finish Finish
}

// CeraProvider constructs a theme. Reuse it for the window theme (Base) and
// the controls built in View. A child can override any field on a copy.
func CeraProvider(dark bool, glaze Glaze, finish Finish) Theme {
	return Theme{Dark: dark, Glaze: glaze, Finish: finish}
}

type Palette struct {
	Porcelain, Page, Well, Ink, Muted, Line, Recess, Accent, AccentInk, OnAccent, Error color.NRGBA
	Light, Shadow, Contact, Bevel, Positive, Track                                      color.NRGBA
	Chart                                                                               [6]color.NRGBA
}

func rgb(v uint32) color.NRGBA { return rgba(v<<8 | 255) }
func rgba(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}
}
func (t Theme) choose(light, dark uint32) color.NRGBA {
	if t.Dark {
		return rgb(dark)
	}
	return rgb(light)
}
func mix(a, b color.NRGBA, amount float64) color.NRGBA {
	if amount <= 0 {
		return a
	}
	if amount >= 1 {
		return b
	}
	blend := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*amount + .5) }
	return color.NRGBA{R: blend(a.R, b.R), G: blend(a.G, b.G), B: blend(a.B, b.B), A: blend(a.A, b.A)}
}
func alpha(c color.NRGBA, factor float64) color.NRGBA {
	c.A = uint8(math.Round(float64(c.A) * max(0, min(1, factor))))
	return c
}

func (t Theme) Palette() Palette {
	body := t.choose(0xe9e4df, 0x363332)
	switch t.Glaze {
	case Celadon:
		body = t.choose(0xccded6, 0x2a3f38)
	case Mist:
		body = t.choose(0xcedbea, 0x30394a)
	case Rose:
		body = t.choose(0xe9d4cd, 0x473533)
	case Lilac:
		body = t.choose(0xdcd5e8, 0x3c3549)
	}
	p := Palette{
		Porcelain: body, Page: mix(body, t.choose(0xe1e2e1, 0x1a1b18), .5), Well: mix(body, t.choose(0xfffaec, 0x030201), .3),
		Ink: t.choose(0x302d29, 0xf6f2eb), Muted: t.choose(0x645f59, 0xc1bcb4),
		Line: rgba(0x4b40342d), Recess: rgba(0x43332312),
		Accent: t.choose(0x403c38, 0xf0eade), AccentInk: t.choose(0x211e1b, 0xfffdf9), OnAccent: t.choose(0xfffdfb, 0x23201d),
		Error: t.choose(0x9c3d36, 0xffaaa2), Positive: t.choose(0x415d4b, 0xbbd5c2),
		Light: rgb(0xfffefa), Shadow: rgba(0x60544852), Contact: rgba(0x463b3059), Bevel: rgba(0x71625340),
		Track: mix(body, t.choose(0x806f63, 0x040303), .22),
	}
	if t.Dark {
		p.Line = rgba(0xfff5df27)
		p.Recess = rgba(0x00000033)
		p.Light = rgba(0xfffbf04a)
		p.Shadow = rgba(0x060504ad)
		p.Contact = rgba(0x070603d4)
		p.Bevel = rgba(0x0e0b0978)
	}
	p.Chart = [6]color.NRGBA{p.Accent, t.choose(0x958470, 0xc4af98), t.choose(0x5c7078, 0x98b5bd), t.choose(0xc1ae96, 0xaa9e87), t.choose(0x73656f, 0xbea6b8), t.choose(0x7d8c82, 0x9eae98)}
	return p
}

// Base supplies the corresponding window palette, focus and text colors.
func (t Theme) Base() ui.Theme {
	b := ui.NewTheme(t.Dark)
	p := t.Palette()
	b.Background, b.Surface, b.Muted = p.Page, p.Porcelain, p.Well
	b.Text, b.MutedText, b.Border = p.Ink, p.Muted, p.Line
	b.Accent, b.AccentText, b.Focus, b.Danger = p.Accent, p.OnAccent, p.AccentInk, p.Error
	b.Hover, b.Selection, b.Scrollbar = p.Recess, p.Track, alpha(p.Muted, .58)
	copy(b.Chart[:], p.Chart[:])
	b.FontSize, b.Radius, b.Height = 14, 18, 42
	return b
}

func (t Theme) finish(m material) material {
	switch t.Finish {
	case Flat:
		return flat
	case Inset:
		return socket
	}
	return m
}

// Surface creates an unpadded panel. Use CornerRadius to override its 26 DIP radius.
func (t Theme) Surface(id string, children ...*ui.Element) *ui.Element {
	return ui.Column(id, children...).Padding(0).Gap(0).CornerRadius(26).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		t.paint(p, a.Bounds, t.finish(panel), a.Radius)
		return true
	}, false)
}
