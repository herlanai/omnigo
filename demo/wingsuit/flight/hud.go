package flight

import (
	"fmt"
	"log"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/host"
)

func Window(services host.WindowServices) host.ContentWindowOptions {
	g := New()
	if err := g.EnableMetal(); err != nil {
		log.Printf("Sky Pass: using CPU rendering: %v", err)
	}
	return host.ContentWindowOptions{
		Title: Title, Width: 1120, Height: 700, MinWidth: 760, MinHeight: 480,
		View: g.View, Close: g.Close,
		// The window receives both key edges, including simultaneous arrows.
		HandleKey: func(e ui.KeyEvent) bool {
			if e.Command && e.Key == "W" && !e.Up && services.Close != nil {
				services.Close()
				return true
			}
			return g.Key(e)
		},
		AfterMount: func(s *ui.Surface) {
			if s.Focused() != "stage" {
				s.Focus("stage")
			}
		},
	}
}

func (g *Game) paint(p *ui.Painter, r ui.Rect) {
	if r.W < 1 || r.H < 1 {
		return
	}
	if g.phase == flying && !p.Focused() {
		g.pause()
	}
	if _, err := g.clock.Advance(p.Now(), g.phase != flying, g.tick); err != nil {
		g.pause()
	}
	scale := min(1, 1120/r.W, 760/r.H)
	if g.gpu != nil {
		scale = min(2, 2560/r.W, 1600/r.H)
	}
	img, err := g.render(max(1, int(r.W*scale)), max(1, int(r.H*scale)))
	if err != nil {
		p.Text(r.X+12, r.Y+24, err.Error(), p.Theme().Text)
		return
	}
	p.Image(r, img, 0)
	g.hud(p, r)
}

func (g *Game) hud(p *ui.Painter, r ui.Rect) {
	white, gold, dark := rgb(0xfffcf0), rgb(0xffcb49), rgb(0x102635)
	panel := dark
	panel.A = 214
	bold := ui.TextSpan{Bold: true}
	x, y, right, bottom, mid := r.X+24, r.Y+24, r.X+r.W-24, r.Y+r.H-22, r.X+r.W/2
	rect := func(x, y, w, h float64) ui.Rect { return ui.Rect{X: x, Y: y, W: w, H: h} }
	text := func(x, y, size float64, s string, col tint) { p.StyledText(x, y, s, bold, size, col) }
	mono := func(x, y, size float64, s string, col tint) { p.MonospaceText(x, y, s, "", true, size, col) }
	assist, cam, sound := "辅助", "跟随", "音效"
	if !g.assist {
		assist = "手动"
	}
	if g.first {
		cam = "第一人称"
	}
	if g.audio.muted || g.audio.err != nil {
		sound = "静音"
	}
	if g.phase == ready {
		p.Fill(rect(x, y, 225, 75), panel, 14)
		for _, sign := range []float64{-1, 1} {
			for i := range 3 {
				t := float64(i)
				p.Line(x+41+sign*4, y+26+t*6, x+41+sign*(25-6*t), y+13+t*9, 4, gold)
			}
		}
		text(x+78, y+34, 24, "SKY PASS", white)
		text(x+17, y+59, 14, "穿云  /  天门峡谷   ·   2.52 km", gold)
	} else {
		p.Fill(rect(x, y, 179, 70), panel, 13)
		mono(x+14, y+32, 24, fmt.Sprintf("%03.0f", g.speed*3.6), white)
		text(x+65, y+31, 13, "km/h", white)
		mono(x+14, y+55, 14, fmt.Sprintf("ALT %03.0f m", g.pos().Y), gold)
		if g.d >= deploy {
			text(x+107, y+54, 13, "自动开伞", white)
		}
		track := min(r.W*.32, 360.)
		left := mid - track*.5
		p.Fill(rect(left-16, y, track+32, 50), panel, 13)
		mono(left, y+21, 13, fmt.Sprintf("%04.0f / 2520 m", g.d), white)
		mono(left+track-54, y+21, 13, fmt.Sprintf("%05.1fs", g.elapsed), gold)
		p.Fill(rect(left, y+33, track, 3), white, 1)
		p.Fill(rect(left, y+33, track*g.d/length, 3), gold, 1)
		for i, t := range course {
			col := white
			if i < g.next {
				col = gold
				if g.rings[i] == 0 {
					col = rgb(0xfa613e)
				}
			}
			p.Fill(rect(left+t.d/length*track-3, y+31, 7, 7), col, 4)
		}
	}
	p.Fill(rect(right-165, y, 165, 70), panel, 13)
	if g.phase == ready {
		text(right-150, y+28, 16, "穿过 8 道光环", white)
		text(right-150, y+52, 13, "连续穿环 · 精准加分", gold)
	} else {
		text(right-149, y+28, 17, fmt.Sprintf("光环    %d  /  %d", g.hits, len(course)), white)
		mono(right-149, y+54, 17, fmt.Sprintf("%05d PTS", g.points), gold)
	}
	if g.phase == flying {
		if g.until > g.elapsed {
			label := g.feedback
			if score := g.rings[g.next-1]; score > 0 {
				label += fmt.Sprintf("   +%d", score)
			}
			p.Fill(rect(mid-70, y+70, 140, 36), panel, 18)
			text(mid-49, y+94, 16, label, gold)
		}
		p.Fill(rect(x, bottom-35, 354, 35), panel, 10)
		text(x+12, bottom-12, 13, "空格暂停    H "+assist+"    V "+cam+"    M "+sound+"    R 重置", white)
		if g.next < len(course) {
			target := course[g.next]
			// Compare offsets in the course frame. This stays useful when a
			// bend or the mountain obscures the next hoop.
			p.Fill(rect(right-197, bottom-68, 197, 68), panel, 12)
			text(right-181, bottom-39, 14, fmt.Sprintf("下一环   %03.0f m", target.d-g.d), gold)
			text(right-181, bottom-16, 12, "让白点进入金圈", white)
			cx, cy := right-39, bottom-34
			p.Stroke(rect(cx-radius, cy-radius, 2*radius, 2*radius), gold, radius, 2)
			ox, oy := clamp(g.x-target.x, -28, 28), clamp(target.y-g.y, -27, 27)
			p.Fill(rect(cx+ox-3, cy+oy-3, 6, 6), white, 3)
		}
		return
	}
	action := "空格起飞"
	if g.phase != ready {
		msg, detail := "飞行暂停", "按空格继续飞行"
		action = "继续飞行"
		switch g.phase {
		case crashed:
			msg = g.reason
			detail = fmt.Sprintf("已飞 %.0f m    ·    穿环 %d / 8", g.d, g.hits)
			action = "再飞一次"
		case landed:
			msg = "安全着陆"
			detail = fmt.Sprintf("得分 %d    ·    最佳 %d    ·    %.1f s", g.points, g.best, g.elapsed)
			action = "再飞一次"
		}
		p.Fill(rect(mid-142, r.Y+r.H*.36, 284, 90), panel, 16)
		text(mid-48, r.Y+r.H*.36+39, 24, msg, white)
		offset := 49.
		if g.phase == landed {
			offset = 109
		} else if g.phase == crashed {
			offset = 83
		}
		text(mid-offset, r.Y+r.H*.36+68, 14, detail, gold)
	}
	p.Fill(rect(mid-319, bottom-56, 638, 56), panel, 16)
	p.Fill(rect(mid-312, bottom-49, 120, 42), gold, 11)
	text(mid-285, bottom-22, 16, action, dark)
	text(mid-173, bottom-23, 14, "← → 转向    ↑ 俯冲    ↓ 抬升", white)
	text(mid+41, bottom-23, 14, "H "+assist+"    V "+cam+"    M "+sound+"    R 重置", white)
}
