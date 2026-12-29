package terminal

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Left, right, up and down, centered on the exact cell boundaries.
var boxArms = map[rune]uint8{'─': 3, '━': 3, '│': 12, '┃': 12, '┌': 10, '┐': 9, '└': 6, '┘': 5, '├': 14, '┤': 13, '┬': 11, '┴': 7, '┼': 15}

// Geometry is tied to the cell rather than the selected font's private-use
// glyph coverage. This covers common Powerline separators and box/block cells.
func paintTerminalSymbol(p *ui.Painter, b ui.Rect, r rune, c color.NRGBA) bool {
	if r < 0x2500 {
		return false
	}
	if r == 0xe0a0 {
		left, right := b.X+b.W*.28, b.X+b.W*.77
		top, bottom := b.Y+b.H*.22, b.Y+b.H*.79
		middle := b.Y + b.H*.53
		radius := max(1., min(b.W*.14, b.H*.07))
		p.Line(left, top+radius, left, bottom-radius, 1, c)
		p.Line(right, top+radius, right, middle-radius, 1, c)
		p.Line(right, middle-radius, left, middle+radius, 1, c)
		for _, point := range [][2]float64{{left, top}, {left, bottom}, {right, top}} {
			p.Stroke(ui.Rect{X: point[0] - radius, Y: point[1] - radius, W: radius * 2, H: radius * 2}, c, radius, 1)
		}
		return true
	}
	if r >= 0xe0b0 && r <= 0xe0b3 {
		right := r == 0xe0b0 || r == 0xe0b1
		solid := r == 0xe0b0 || r == 0xe0b2
		edge, tip := b.X, b.X+b.W
		if !right {
			edge, tip = tip, edge
		}
		if !solid {
			p.Line(edge, b.Y, tip, b.Y+b.H/2, 1, c)
			p.Line(tip, b.Y+b.H/2, edge, b.Y+b.H, 1, c)
			return true
		}
		p.ShadeRounded(b, 0, func(u, v, edgeDistance float64) color.NRGBA {
			if !right {
				u = 1 - u
			}
			coverage := max(0., min(1., (1-math.Abs(v*2-1)-u)*b.W+.5))
			ink := c
			ink.A = uint8(float64(c.A) * coverage)
			return ink
		})
		return true
	}
	if r == 0x2580 {
		p.Fill(ui.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H / 2}, c, 0)
		return true
	}
	if r >= 0x2581 && r <= 0x2588 {
		h := b.H * float64(r-0x2580) / 8
		p.Fill(ui.Rect{X: b.X, Y: b.Y + b.H - h, W: b.W, H: h}, c, 0)
		return true
	}
	if r >= 0x2589 && r <= 0x258f {
		w := b.W * float64(0x2590-r) / 8
		p.Fill(ui.Rect{X: b.X, Y: b.Y, W: w, H: b.H}, c, 0)
		return true
	}
	if r == 0x2590 {
		p.Fill(ui.Rect{X: b.X + b.W/2, Y: b.Y, W: b.W / 2, H: b.H}, c, 0)
		return true
	}
	arms := boxArms[r]
	if arms == 0 {
		return false
	}
	x, y := b.X+b.W/2, b.Y+b.H/2
	weight := 1.
	if r == '━' || r == '┃' {
		weight = 2
	}
	if arms&1 != 0 {
		p.Line(b.X, y, x, y, weight, c)
	}
	if arms&2 != 0 {
		p.Line(x, y, b.X+b.W, y, weight, c)
	}
	if arms&4 != 0 {
		p.Line(x, b.Y, x, y, weight, c)
	}
	if arms&8 != 0 {
		p.Line(x, y, x, b.Y+b.H, weight, c)
	}
	return true
}
