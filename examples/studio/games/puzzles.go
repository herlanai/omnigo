package games

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"math/rand/v2"
	"slices"
	"strconv"
)

func warehouse() Session {
	const cols = 5
	const layout = "#####" + "#   #" + "#   #" + "# ..#" + "#####"
	player := 6
	boxes := map[int]bool{12: true, 13: true}
	moves := 0
	return func() *ui.Element {
		won := boxes[17] && boxes[18]
		labels := make([]string, len(layout))
		for i := range labels {
			switch {
			case i == player:
				labels[i] = "你"
			case boxes[i] && layout[i] == '.':
				labels[i] = "✓"
			case boxes[i]:
				labels[i] = "箱"
			case layout[i] == '.':
				labels[i] = "◎"
			case layout[i] == '#':
				labels[i] = "▪"
			default:
				labels[i] = "·"
			}
		}
		blocked := func(i int) bool {
			if won || layout[i] == '#' || !adjacent(i, player, cols) {
				return true
			}
			next := i + (i - player)
			return boxes[i] && (layout[next] == '#' || boxes[next])
		}
		status := fmt.Sprintf("已走 %d 步", moves)
		if won {
			status = "货箱已归位"
		}
		return panel(status, board("warehouse", labels, cols, func(i int) {
			if blocked(i) {
				return
			}
			if boxes[i] {
				delete(boxes, i)
				boxes[i+(i-player)] = true
			}
			player = i
			moves++
		}, blocked))
	}
}

func slider() Session {
	solved := []int{1, 2, 3, 4, 5, 6, 7, 8, 0}
	values := slices.Clone(solved)
	blank := 8
	for n := 0; n < 64 || slices.Equal(values, solved); n++ {
		var options []int
		for i := range values {
			if adjacent(i, blank, 3) {
				options = append(options, i)
			}
		}
		i := options[rand.IntN(len(options))]
		values[blank], values[i] = values[i], 0
		blank = i
	}
	moves := 0
	return func() *ui.Element {
		won := slices.Equal(values, solved)
		status := fmt.Sprintf("移动 %d 次", moves)
		if won {
			status = "拼图完成"
		}
		labels := make([]string, 9)
		for i, v := range values {
			if v != 0 {
				labels[i] = strconv.Itoa(v)
			}
		}
		return panel(status, board("slider", labels, 3, func(i int) { values[blank], values[i] = values[i], 0; blank = i; moves++ }, func(i int) bool { return won || !adjacent(i, blank, 3) }))
	}
}

func lights() Session {
	var lit [16]bool
	toggle := func(index int) {
		for i := range lit {
			if i == index || adjacent(index, i, 4) {
				lit[i] = !lit[i]
			}
		}
	}
	for _, i := range []int{0, 6, 11, 13} {
		toggle(i)
	}
	count := 0
	return func() *ui.Element {
		active := 0
		labels := make([]string, len(lit))
		for i, v := range lit {
			labels[i] = "○"
			if v {
				labels[i] = "●"
				active++
			}
		}
		status := fmt.Sprintf("还亮着 %d 盏灯 · 已切换 %d 次", active, count)
		if active == 0 {
			status = "全部熄灭"
		}
		return panel(status, board("lights", labels, 4, func(i int) { toggle(i); count++ }, func(int) bool { return active == 0 }))
	}
}

func pairs() Session {
	cards := []string{"日", "月", "水", "火", "木", "金", "日", "月", "水", "火", "木", "金"}
	rand.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	matched := make([]bool, len(cards))
	first, second, found, turns := -1, -1, 0, 0
	return func() *ui.Element {
		labels := make([]string, len(cards))
		for i, v := range cards {
			labels[i] = "?"
			if matched[i] || first == i || second == i {
				labels[i] = v
			}
		}
		status := fmt.Sprintf("配对 %d / 6 · 翻牌 %d 轮", found, turns)
		if found == 6 {
			status = fmt.Sprintf("全部配对，共 %d 轮", turns)
		} else if second >= 0 {
			status = "这两张不同。选择下一张继续。"
		}
		return panel(status, board("pairs", labels, 4, func(i int) {
			if second >= 0 {
				first, second = -1, -1
			}
			if first < 0 {
				first = i
				return
			}
			second = i
			turns++
			if cards[first] == cards[i] {
				matched[first], matched[i] = true, true
				found++
				first, second = -1, -1
			}
		}, func(i int) bool { return matched[i] || first == i && second < 0 }))
	}
}
