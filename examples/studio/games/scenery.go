package games

import (
	"github.com/herlanai/omnigo/examples/studio/games/art"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"math"
	"strings"
)

func panorama(label string, scene art.Scene, draw func(brush)) *ui.Element {
	return ui.Canvas("stage", label, func(p *ui.Painter, r ui.Rect) {
		art.Draw(p, r, scene)
		draw(pen(p, r, 320, 100))
	}).Height(190)
}
func golfScene(t *ui.AnimationTimeline, start, end int) *ui.Element {
	return ui.Timeline("stage", t, func(p *ui.Painter, r ui.Rect, progress float64) {
		art.Draw(p, r, art.Fairway)
		b := pen(p, r, 320, 100)
		x := 28 + (float64(start)+float64(end-start)*progress)*14.4
		h := math.Sin(progress*math.Pi) * 28
		b.box(281, 79, 12, 2, 1, 0x31452d)
		b.line(287, 79, 287, 56, 1.5, 0xffedd2)
		b.box(287, 55, 10, 5, 0, 0xe65a41)
		b.box(287, 60, 6, 2, 0, 0xe65a41)
		b.box(x-3, 81, 6, 1.8, .8, 0x536343)
		b.box(x-2, 76-h, 5, 5, 3, 0xfffaf0)
	}).Height(190)
}
func animatedScene(clock *ui.AnimationTimeline, label string, scene art.Scene, paint func(brush, float64)) *ui.Element {
	return ui.Timeline("stage", clock, func(p *ui.Painter, r ui.Rect, progress float64) {
		art.Draw(p, r, scene)
		paint(pen(p, r, 320, 100), progress)
	}).Label(label).Height(190)
}
func defenseScene(clock *ui.AnimationTimeline, wall, towers, force, previous int) *ui.Element {
	return animatedScene(clock, "敌军过桥，箭塔齐射", art.Citadel, func(b brush, t float64) {
		for i := 0; i < max(0, wall); i++ {
			x := float64(9 + i*4)
			b.box(x, 58, 4, 17, 0, 0x71778a)
			b.box(x, 55, 3, 4, 0, 0xb0a4a3)
		}
		for i := range towers {
			x := float64(42 + i*20)
			b.box(x, 51, 15, 26, 1, 0x515773)
			b.box(x+2, 53, 11, 22, 0, 0x92909b)
			b.box(x+6, 58, 3, 7, 1, 0x302b49)
			for j := range 3 {
				b.box(x+float64(j*6), 47, 4, 6, 0, 0xb1a4ac)
			}
		}
		count, advance := force, 0.0
		if !clock.Paused && t < 1 {
			count = previous
			advance = 115 * t
			for i := range towers {
				x := float64(50 + i*20)
				flight := math.Mod(t*2+float64(i)*.2, 1)
				tip := x + (255-advance-x)*flight
				y := 52 + 18*flight - 20*math.Sin(math.Pi*flight)
				b.line(tip-4, y+1, tip, y, 1, 0xffdf8d)
			}
		}
		for i := range count {
			b.knight(291-advance-float64(i%6)*14, 74+float64(i/6)*8, .65, 0xcf655e, -1)
		}
	})
}
func duelScene(clock *ui.AnimationTimeline, hp, enemy, turn int, strike bool) *ui.Element {
	return animatedScene(clock, "桥上对峙的骑士与守卫", art.Citadel, func(b brush, t float64) {
		lunge := 0.0
		if strike {
			lunge = math.Sin(t*math.Pi) * 75
		}
		if hp > 0 {
			b.knight(99+lunge, 80, 1.65, 0x37b4ad, 1)
		}
		if enemy > 0 {
			b.knight(217, 80, 1.85, 0xd56259, -1)
		}
		for i, h := range []int{hp, enemy} {
			x := float64(65 + i*121)
			b.box(x, 14, 63, 5, 2, 0x262037)
			b.box(x+1, 15, float64(max(h, 0))/float64([]int{14, 16}[i])*61, 3, 1, []uint32{0x77dec4, 0xea8978}[i])
		}
		if turn > 0 && strike && t > .35 && t < .68 {
			b.star(199, 49, 6, 0xffe49d)
		}
	})
}
func marketScene(day, stock, coins int) *ui.Element {
	return panorama("集市货摊上的库存与货币", art.Harbor, func(b brush) {
		for i := range stock {
			x := float64(86 + i*22)
			b.box(x, 66, 19, 14, 1, 0x795033)
			b.box(x+1, 66, 17, 3, 0, 0xe5ac6e)
			b.line(x+2, 78, x+16, 69, 2, 0xd49a62)
		}
		for i := 0; i < min(30, coins); i++ {
			b.box(212+float64(i/6)*6, 81-float64(i%6)*1.8, 7, 2.3, 1, 0xf3c367)
		}
		b.box(53, 57, 20, 18, 1, 0x533e32)
		b.text(57, 70, 9, []string{"I", "II", "III", "IV", "V", "VI", "VII"}[min(day, 6)], 0xffe2ac)
	})
}
func signalScene(room string, key, battery, won bool) *ui.Element {
	scene := art.Lighthouse
	if room == "仓房" {
		scene = art.Workshop
	}
	return panorama("灯塔当前场景和任务物件", scene, func(b brush) {
		switch room {
		case "仓房":
			if !key {
				b.box(100, 68, 6, 6, 3, 0xf4c664)
				b.line(104, 73, 115, 73, 2, 0xf4c664)
				b.line(113, 73, 113, 77, 2, 0xf4c664)
			}
			if !battery {
				b.box(151, 68, 20, 12, 1, 0x836347)
				b.box(151, 69, 20, 3, 0, 0xd6ac69)
			}
		case "塔顶":
			b.box(0, 81, 320, 19, 0, 0x243947)
			b.box(108, 73, 98, 20, 2, 0x355660)
			b.box(114, 76, 37, 12, 1, 0x152e39)
			b.line(119, 84, 128, 79, 1, 0x6fceba)
			b.line(128, 79, 139, 85, 1, 0x6fceba)
			b.box(167, 77, 6, 6, 3, 0xd2ac65)
			if won {
				b.line(276, 31, 143, 49, 4, 0xffdc84)
				b.star(276, 31, 5, 0xffecae)
			}
		}
	})
}
func cardScene(dealer, player []int, revealed bool) *ui.Element {
	return panorama("庄家和玩家在牌桌上的手牌", art.Felt, func(b brush) {
		for row, hand := range [][]int{dealer, player} {
			for i, rank := range hand {
				x := 160 - float64(len(hand))*12 + float64(i)*24
				y := float64(4 + row*48)
				b.box(x+1, y+2, 21, 40, 2, 0x173b36)
				b.box(x, y, 21, 39, 2, 0xfff5da)
				if row == 0 && i > 0 && !revealed {
					b.box(x+2, y+2, 17, 35, 1, 0x9a4c48)
					for n := range 5 {
						b.star(x+10, y+6+float64(n)*6, 2, 0xe9ad83)
					}
					continue
				}
				b.text(x+2, y+12, 9, handText([]int{rank}), 0x3d3141)
				suit := (rank - 1) / 13
				tint := uint32(0x354052)
				if suit == 1 || suit == 2 {
					tint = 0xab4146
				}
				b.text(x+4, y+30, 15, []string{"♠", "♥", "♦", "♣"}[suit], tint)
			}
		}
	})
}
func cipherScene(word []string, misses int) *ui.Element {
	return panorama("飞船通信频段与已破解的字母", art.Space, func(b brush) {
		b.box(90, 40, 146, 38, 4, 0x152936)
		b.box(94, 44, 138, 29, 3, 0x234657)
		b.text(103, 63, 14, strings.Join(word, " "), 0xbcf7de)
		for i := range 6 {
			c := uint32(0x66d7c5)
			if i < misses {
				c = 0xed7063
			}
			b.box(float64(115+i*15), 80, 11, 4, 1, c)
		}
	})
}
