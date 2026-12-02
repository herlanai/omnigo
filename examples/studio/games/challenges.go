package games

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func golf() Session {
	position, strokes := 0, 0
	start := 0
	flight := ui.AnimationTimeline{Duration: 600 * time.Millisecond, Paused: true}
	wind := []int{1, -1, 2, 0, -2, 1}
	return func() *ui.Element {
		done := position == 18 || strokes == len(wind)
		status := fmt.Sprintf("球位 %d · 洞口 18 · 已用 %d 杆", position, strokes)
		if position == 18 {
			status = "进洞！ " + status
		} else if done {
			status = "杆数用尽。 " + status
		}
		weather := fmt.Sprintf("本杆风力 %+d 格。越过洞口会往回滚动。", wind[strokes%len(wind)])
		var clubs []*ui.Element
		for _, club := range []int{2, 4, 7} {
			clubs = append(clubs, action(fmt.Sprintf("club/%d", club), fmt.Sprintf("%d 格杆", club), func() {
				start = position
				flight.Paused = false
				flight.Restart()
				position += club + wind[strokes%len(wind)]
				strokes++
				if position > 18 {
					position = 36 - position
				}
			}).Disabled(done))
		}
		return panel(status, golfScene(&flight, start, position), ui.Text("wind", weather).Wrap(true), ui.Row("clubs", clubs...).Gap(6))
	}
}

func defense() Session {
	gold, wall, towers, wave := 6, 8, 0, 0
	march := ui.AnimationTimeline{Duration: 850 * time.Millisecond, Paused: true}
	previousForce := 0
	pressure := []int{2, 4, 6, 9, 11}
	return func() *ui.Element {
		done := wave == len(pressure) || wall <= 0
		status := fmt.Sprintf("第 %d 波将至 · 敌方兵力 %d", min(wave+1, 5), pressure[min(wave, 4)])
		if wall <= 0 {
			status = "城门失守"
		} else if wave == 5 {
			status = "五波攻势已全部击退"
		}
		force := 0
		if !done {
			force = pressure[wave]
		}
		return panel(status, defenseScene(&march, wall, towers, force, previousForce), ui.Text("stores", fmt.Sprintf("城墙 %d / 8    箭塔 %d    金币 %d", max(0, wall), towers, gold)), ui.Row("actions",
			action("build", "建塔 4 金", func() { gold -= 4; towers++ }).Disabled(done || gold < 4),
			action("repair", "修墙 2 金", func() { gold -= 2; wall = min(8, wall+4) }).Disabled(done || gold < 2 || wall == 8),
			action("wave", "迎敌", func() {
				previousForce = pressure[wave]
				march.Paused = false
				march.Restart()
				wall -= max(0, pressure[wave]-2*towers)
				wave++
				gold += 3
			}).Disabled(done)).Gap(6))
	}
}

func letters() Session {
	words := []string{"COMET", "ORBIT", "LUNAR", "VENUS", "SOLAR", "EARTH", "SPACE"}
	word := words[rand.IntN(len(words))]
	var guessed [26]bool
	misses := 0
	return func() *ui.Element {
		visible := make([]string, len(word))
		complete := true
		for i, c := range word {
			visible[i] = "＿"
			if guessed[c-'A'] {
				visible[i] = string(c)
			} else {
				complete = false
			}
		}
		status := fmt.Sprintf("太空词汇 · 错误 %d / 6", misses)
		if complete {
			status = "解码成功"
		} else if misses == 6 {
			status = "解码结束 · " + word
		}
		alphabet := strings.Split("ABCDEFGHIJKLMNOPQRSTUVWXYZ", "")
		return panel(status, cipherScene(visible, misses), board("", alphabet, 6, func(i int) {
			guessed[i] = true
			if !strings.Contains(word, alphabet[i]) {
				misses++
			}
		}, func(i int) bool { return guessed[i] || complete || misses == 6 }))
	}
}
