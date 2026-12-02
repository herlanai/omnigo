package games

import (
	"fmt"
	"github.com/herlanai/omnigo/examples/studio/games/art"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"image/color"
	"time"
)

type intercept struct {
	lane, target, hits, misses, shotLane int
	height, shot                         float64
}

func (s *intercept) done() bool { return s.hits >= 6 || s.misses >= 3 }
func (s *intercept) fire() {
	if s.shot <= 0 {
		s.shot = .93
		s.shotLane = s.lane
	}
}
func (s *intercept) step(dt time.Duration) {
	if s.done() {
		return
	}
	before := s.shot
	s.height += dt.Seconds() * (.22 + .018*float64(s.hits))
	s.shot = max(0, s.shot-dt.Seconds()*1.65)
	hit := before > 0 && s.shotLane == s.target && before+.04 >= s.height && s.shot <= s.height+.05
	if hit {
		s.hits++
		s.shot = 0
	} else if s.height >= .94 {
		s.misses++
	} else {
		return
	}
	s.height = .04
	s.target = []int{2, 0, 4, 1, 3, 0, 2}[(s.hits+s.misses)%7]
}
func shooter() Session {
	s := intercept{lane: 2, target: 2, height: .04}
	var clock game.Loop
	running := false
	input := func(key string) bool {
		if !running || s.done() {
			return false
		}
		switch key {
		case "Left":
			s.lane = max(0, s.lane-1)
		case "Right":
			s.lane = min(4, s.lane+1)
		case "Space":
			s.fire()
		default:
			return false
		}
		return true
	}
	return func() *ui.Element {
		canvas := ui.Canvas("arena", "五条航道，从底部向目标射击", func(p *ui.Painter, r ui.Rect) {
			clock.Advance(p.Now(), !running || s.done(), s.step)
			art.Draw(p, r, art.Space)
			field := ui.Rect{X: r.X + 8, Y: r.Y + 32, W: r.W - 16, H: r.H - 44}
			draw := func(lane int, y, w, h float64, c color.NRGBA) {
				unit := field.W / 5
				p.Fill(ui.Rect{X: field.X + (float64(lane)+.5-w/2)*unit, Y: field.Y + y*field.H, W: unit * w, H: h}, c, 4)
			}
			for i := 1; i < 5; i++ {
				x := field.X + float64(i)*field.W/5
				p.Line(x, field.Y, x, field.Y+field.H, 1, color.NRGBA{112, 210, 255, 45})
			}
			ship := func(lane int, y float64, enemy bool) {
				w := min(field.W/5*.75, 52)
				x := field.X + (float64(lane)+.5)*field.W/5
				top := field.Y + y*field.H
				if !enemy {
					top -= 18
				}
				b := pen(p, ui.Rect{X: x - w/2, Y: top, W: w, H: w * .55}, 32, 18)
				base, trim := uint32(0xc9e4e0), uint32(0x388899)
				if enemy {
					base, trim = 0xe49469, 0x903e5c
				}
				b.box(2, 10, 28, 4, 0, trim)
				b.box(4, 7, 4, 9, 0, base)
				b.box(24, 7, 4, 9, 0, base)
				b.box(10, 6, 12, 8, 1, base)
				b.box(13, 2, 6, 12, 1, base)
				b.box(14, 5, 4, 5, 1, 0x5299c6)
				b.box(12, 14, 3, 3, 0, 0xffb668)
				b.box(18, 14, 3, 3, 0, 0xffb668)
			}
			ship(s.target, s.height, true)
			ship(s.lane, .94, false)
			if s.shot > 0 {
				draw(s.shotLane, s.shot, .09, 9, color.NRGBA{252, 228, 141, 255})
			}
			status := fmt.Sprintf("命中 %d / 6    漏过 %d / 3", s.hits, s.misses)
			if s.done() {
				if s.hits >= 6 {
					status = "任务完成"
				} else {
					status = "防线失守"
				}
			}
			p.Text(r.X+12, r.Y+21, status, color.NRGBA{246, 248, 251, 255})
		}).Height(248).Animate(running && !s.done()).OnKey(func(e ui.KeyEvent) bool { return !e.Up && input(e.Key) })
		label := "开始"
		if running {
			label = "暂停"
		}
		return ui.Column("play", canvas, ui.Row("actions", action("start", label, func() { running = !running; clock.Reset() }).Disabled(s.done()), action("left", "左移", func() { input("Left") }), action("fire", "射击", func() { input("Space") }), action("right", "右移", func() { input("Right") })).Gap(8)).Gap(12)
	}
}
