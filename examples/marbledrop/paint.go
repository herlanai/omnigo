package marbledrop

import (
	"fmt"
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

func disk(x, y, radius float64) ui.Rect {
	return ui.Rect{X: x - radius, Y: y - radius, W: radius * 2, H: radius * 2}
}

func drawMark(p *ui.Painter, r ui.Rect) {
	p.Fill(r, rgb(0x172953), 12)
	p.Line(r.X+8, r.Y+24, r.X+34, r.Y+30, 4, rgb(0xacccff))
	marble(p, r.X+17, r.Y+15, 7, 0)
}

func launchButton(p *ui.Painter, s ui.SurfaceAppearance) bool {
	if s.Disabled {
		return false
	}
	fill := rgb(0xffbe50)
	if s.Pressed {
		fill = rgb(0xffac36)
	} else if s.Hovered {
		fill = rgb(0xffce70)
	}
	p.Fill(s.Bounds, fill, s.Radius)
	return true
}

func (b *Board) draw(p *ui.Painter, r ui.Rect, nodes []game.Placement, selected int) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	k := r.W / size.X
	p = p.Clipped(r)
	if b.sky == nil {
		b.sky = nightSky()
	}
	p.Image(r, b.sky, 16)
	if b.editing && b.active == nil {
		for i := 1; i < 16; i++ {
			for j := 1; j < 8; j++ {
				p.Fill(disk(r.X+float64(i)*k, r.Y+float64(j)*k, 1.2), color.NRGBA{R: 182, G: 219, B: 255, A: 135}, 2)
			}
		}
	}
	a := b.active
	won := a != nil && a.done == hitGoal
	if a != nil {
		a.trail.Segments(func(_, point game.Point, strength float64) {
			c := rgb(0xffd480)
			c.A = uint8(80 + 130*strength)
			p.Fill(disk(r.X+k*point.X, r.Y+k*point.Y, k*(.02+.04*strength)), c, k)
		})
	}
	for i, n := range nodes {
		d := b.level.Resources[n.Resource].Shapes[0]
		x, y := r.X+n.Offset.X*k, r.Y+n.Offset.Y*k
		if n.ID == "ball" && a != nil {
			continue
		}
		if d.Radius > 0 {
			radius := k * d.Radius
			if n.ID == "ball" {
				marble(p, x, y, radius, n.Angle)
			} else {
				p.Fill(disk(x, y+2, radius+2), rgb(0x141835), k)
				p.Fill(disk(x, y, radius), rgb(0x96b2f0), k)
				p.Fill(disk(x, y-1, radius*.81), rgb(0xd8ecff), k)
				p.Fill(disk(x, y, radius*.55), rgb(0x36436a), k)
				p.Fill(disk(x, y+1, radius*.38), rgb(0x6f84b2), k)
			}
			if i == selected {
				p.Stroke(disk(x, y, radius+4), rgb(0xffffff), k+4, 2)
			}
			continue
		}
		sn, cs := math.Sincos(n.Angle)
		dx, dy := cs*k*d.Half.X, sn*k*d.Half.X
		h := d.Half.Y * k
		// Offsets follow the rotated local Y axis of each rail.
		line := func(offset, width float64, v uint32) {
			p.Line(x-dx-sn*offset, y-dy+cs*offset, x+dx-sn*offset, y+dy+cs*offset, width, rgb(v))
		}
		line(2, 2*h+4, 0x111932)
		if d.Sensor {
			line(0, 2*h, 0x159b94)
			line(-.28*h, 1.5*h, 0x49eecc)
			line(-.7*h, .5*h, 0xd0fff3)
			for _, side := range []float64{-1, 1} {
				tx, ty := x+side*dx, y+side*dy
				p.Line(tx, ty, tx+.47*k*sn, ty-.47*k*cs, 5, rgb(0x62ffda))
			}
			if won {
				for j := range 12 {
					s, c := math.Sincos(float64(j) * math.Pi / 6)
					p.Line(x+.87*k*c, y+.87*k*s, x+k*c, y+k*s, 2, rgb(0x71ffdd))
				}
			} else {
				for _, side := range []float64{-1, 1} {
					p.Line(x+.82*k*sn+side*.13*k*cs, y-.82*k*cs+side*.13*k*sn, x+.7*k*sn, y-.7*k*cs, 3, rgb(0x76ffde))
				}
			}
		} else {
			line(0, 2*h+1, 0x6283cc)
			line(-.25*h, 1.5*h, 0xabcaff)
			line(-.74*h, .46*h, 0xf5fbff)
			for _, side := range []float64{-1, 1} {
				p.Fill(disk(x+side*dx, y+side*dy, h*.55), rgb(0x415580), h)
			}
		}
		if i == selected {
			for _, side := range []float64{-1, 1} {
				p.Fill(disk(x+side*dx, y+side*dy, 6), rgb(0x222d52), 6)
				p.Fill(disk(x+side*dx, y+side*dy, 4), rgb(0xffffff), 4)
			}
		}
	}
	if a == nil {
		return
	}
	body := a.world.Body("ball")
	pos := body.GetPosition()
	marble(p, r.X+pos.X*k, r.Y+pos.Y*k, k*b.level.Resources["marble"].Shapes[0].Radius, body.GetAngle())
	if a.done != "" {
		message, tint, width := a.done, rgb(0xffda93), 198.
		if won {
			message, tint, width = fmt.Sprintf("命中！  %.2f 秒", a.elapsed.Seconds()), rgb(0x72ffdf), 148
		}
		width = min(width, r.W)
		box := ui.Rect{X: r.X + (r.W-width)/2, Y: r.Y + 14, W: width, H: 34}
		p.Fill(box, rgb(0x0a1633), 17)
		p.Stroke(box, tint, 17, 1)
		p.CenteredText(box, message, tint)
	}
}

func marble(p *ui.Painter, x, y, radius, angle float64) {
	r := disk(x, y, radius)
	p.Shadow(r, radius, .54*radius, 0, color.NRGBA{R: 255, G: 139, B: 23, A: 95})
	p.ShadeRounded(r, radius, func(u, v, _ float64) color.NRGBA {
		dx, dy := u-.30, v-.25
		f := max(0, 1-1.6*(dx*dx+dy*dy))
		return color.NRGBA{R: 255, G: uint8(92 + 132*f), B: uint8(28 + 69*f*f), A: 255}
	})
	p.Stroke(r, rgb(0xffdc80), radius, 1)
	p.Fill(disk(x-.35*radius, y-.39*radius, .24*radius), rgb(0xfffbe3), radius)
	s, c := math.Sincos(angle)
	p.Fill(disk(x+.59*radius*c, y+.59*radius*s, .12*radius), rgb(0xfff6cb), radius)
}
