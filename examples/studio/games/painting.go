package games

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Coordinates are in artwork units. Game boards use 48 units per tile;
// landscape scenes use 320 by 100.
type brush struct {
	p      *ui.Painter
	r      ui.Rect
	sx, sy float64
}

func ink(rgb uint32) color.NRGBA {
	return color.NRGBA{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 255}
}
func pen(p *ui.Painter, r ui.Rect, w, h float64) brush { return brush{p, r, r.W / w, r.H / h} }
func (b brush) box(x, y, w, h, r float64, c uint32) {
	b.p.Fill(ui.Rect{X: b.r.X + x*b.sx, Y: b.r.Y + y*b.sy, W: w * b.sx, H: h * b.sy}, ink(c), r*min(b.sx, b.sy))
}
func (b brush) line(x, y, u, v, width float64, c uint32) {
	b.p.Line(b.r.X+x*b.sx, b.r.Y+y*b.sy, b.r.X+u*b.sx, b.r.Y+v*b.sy, width*min(b.sx, b.sy), ink(c))
}
func (b brush) text(x, y, size float64, s string, c uint32) {
	b.p.StyledText(b.r.X+x*b.sx, b.r.Y+y*b.sy, s, ui.TextSpan{Bold: true}, size*min(b.sx, b.sy), ink(c))
}
func (b brush) star(x, y, size float64, c uint32) {
	b.line(x-size, y, x+size, y, 1, c)
	b.line(x, y-size, x, y+size, 1, c)
}
func (b brush) knight(x, y, k float64, armor uint32, facing float64) {
	// Feet at (x,y); horizontal mirroring puts the shield towards the opponent.
	tile := func(dx, dy, w, h float64, c uint32) {
		if facing < 0 {
			dx = -dx - w
		}
		b.box(x+dx*k, y+dy*k, w*k, h*k, 0, c)
	}
	tile(-8, -2, 17, 2, 0x262944)
	tile(-5, -19, 9, 14, 0x273248)
	tile(-5, -6, 3, 6, 0x303247)
	tile(1, -6, 3, 6, 0x303247)
	tile(-7, -14, 5, 10, armor)
	tile(-4, -15, 9, 7, armor)
	tile(-4, -9, 8, 2, 0xe3b467)
	tile(-4, -23, 9, 9, 0x435067)
	tile(-5, -23, 11, 3, 0xe9e4c9)
	tile(-3, -21, 7, 4, 0xa0bdd0)
	tile(0, -19, 5, 2, 0x252e42)
	tile(-2, -26, 6, 3, armor)
	tile(5, -15, 2, 12, 0xdfd5af)
	tile(3, -8, 6, 2, 0xdeb260)
}
func drawTile(style, label string, index int, b brush) {
	switch style {
	case "warehouse":
		b.box(0, 0, 48, 48, 0, 0x735746)
		b.box(1, 1, 46, 45, 1, 0xb6a17b)
		for j := 0; j < 3; j++ {
			y := float64(9 + j*14)
			b.line(3, y, 45, y, 1, 0xa38c69)
		}
		switch label {
		case "▪":
			b.box(0, 0, 48, 48, 0, 0x374452)
			for row := 0; row < 3; row++ {
				for col := -1; col < 3; col++ {
					x := float64(col*25 + row%2*12)
					left, right := max(0, x+1), min(48, x+24)
					if right > left {
						b.box(left, float64(row*16+1), right-left, 13, 1, 0x657789)
						b.box(left, float64(row*16+1), right-left, 2, 0, 0x91a1a6)
					}
				}
			}
		case "箱", "✓":
			wood := uint32(0xbf783b)
			if label == "✓" {
				wood = 0x458775
			}
			b.box(5, 7, 38, 37, 1, 0x624732)
			b.box(6, 4, 36, 36, 1, 0xf1c684)
			b.box(10, 8, 28, 28, 0, wood)
			b.line(10, 9, 37, 35, 4, 0xecd09a)
			b.line(10, 35, 37, 9, 4, 0xecd09a)
			for _, x := range []float64{8, 38} {
				for _, y := range []float64{6, 36} {
					b.box(x, y, 2, 2, 0, 0x514336)
				}
			}
		case "你":
			b.knight(24, 43, 1.45, 0x267c90, 1)
		case "◎":
			b.box(7, 7, 34, 34, 8, 0x518878)
			b.box(10, 10, 28, 28, 7, 0xafcab0)
			b.line(15, 24, 22, 31, 3, 0x40766c)
			b.line(22, 31, 33, 17, 3, 0x40766c)
		}
	case "lights":
		b.box(0, 0, 48, 48, 4, 0x14282f)
		b.line(0, 24, 48, 24, 2, 0x527069)
		b.line(24, 0, 24, 48, 2, 0x527069)
		b.box(8, 8, 32, 32, 16, 0x344b47)
		lit := label == "●"
		glass := uint32(0x465c58)
		core := uint32(0x72837b)
		if lit {
			glass = 0xd79240
			core = 0xffe998
		}
		b.box(12, 12, 24, 24, 12, glass)
		b.box(16, 16, 16, 16, 8, core)
	case "slider":
		b.box(0, 0, 48, 48, 1, 0x233f49)
		if label != "" {
			b.box(1, 1, 46, 45, 4, 0x437a80)
			b.box(2, 1, 44, 40, 4, 0xbce3cb)
			b.line(6, 5, 41, 5, 1, 0xe8f4dc)
			b.text(17, 31, 22, label, 0x174654)
		}
	case "line":
		b.box(0, 0, 48, 48, 0, 0xdfb67c)
		for j := range 4 {
			y := float64(5 + j*11 + index%3)
			b.line(2, y, 45, y+1, 1, 0xd4a973)
		}
		if label == "X" {
			b.line(12, 12, 36, 36, 5, 0x814642)
			b.line(36, 12, 12, 36, 5, 0x814642)
		} else if label == "O" {
			b.box(9, 9, 30, 30, 15, 0x296369)
			b.box(15, 15, 18, 18, 9, 0xdfb67c)
		}
	case "pairs":
		b.box(0, 0, 48, 48, 5, 0x192741)
		b.box(3, 3, 42, 42, 4, 0xceb18a)
		b.box(4, 4, 40, 40, 4, 0x223b59)
		if label == "?" {
			for j := range 9 {
				ang := float64(j) * math.Pi * 2 / 9
				b.star(24+12*math.Cos(ang), 24+12*math.Sin(ang), 1.4, 0xddc189)
			}
			b.star(24, 24, 6, 0xf2d799)
		} else {
			b.text(12, 32, 23, label, 0xffe1a1)
		}
	}
}
