package games

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"math/rand/v2"
	"slices"
	"strings"
)

func lineGame() Session {
	cells := make([]string, 9)
	wins := func(mark string) bool {
		for _, l := range [][3]int{{0, 1, 2}, {3, 4, 5}, {6, 7, 8}, {0, 3, 6}, {1, 4, 7}, {2, 5, 8}, {0, 4, 8}, {2, 4, 6}} {
			if cells[l[0]] == mark && cells[l[1]] == mark && cells[l[2]] == mark {
				return true
			}
		}
		return false
	}
	pick := func() int {
		for _, mark := range []string{"O", "X"} {
			for i, v := range cells {
				if v != "" {
					continue
				}
				cells[i] = mark
				win := wins(mark)
				cells[i] = ""
				if win {
					return i
				}
			}
		}
		for _, i := range []int{4, 0, 2, 6, 8, 1, 3, 5, 7} {
			if cells[i] == "" {
				return i
			}
		}
		return -1
	}
	status := "轮到你落子"
	done := false
	return func() *ui.Element {
		return panel(status, board("line", cells, 3, func(i int) {
			cells[i] = "X"
			switch {
			case wins("X"):
				status = "你赢了"
				done = true
			case !slices.Contains(cells, ""):
				status = "平局"
				done = true
			default:
				cells[pick()] = "O"
				if wins("O") {
					status = "电脑获胜"
					done = true
				}
			}
		}, func(i int) bool { return done || cells[i] != "" }))
	}
}

func points(hand []int) int {
	total, aces := 0, 0
	for _, c := range hand {
		c = (c-1)%13 + 1
		total += min(c, 10)
		if c == 1 {
			aces++
		}
	}
	if aces > 0 && total <= 11 {
		total += 10
	}
	return total
}
func handText(hand []int) string {
	var names []string
	for _, rank := range hand {
		names = append(names, []string{"", "A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"}[(rank-1)%13+1])
	}
	return strings.Join(names, "   ")
}
func cards() Session {
	deck := rand.Perm(52)
	next := 0
	draw := func() int { c := deck[next] + 1; next++; return c }
	hand, dealer := []int{draw(), draw()}, []int{draw(), draw()}
	result := ""
	finish := func() {
		for points(dealer) < 17 {
			dealer = append(dealer, draw())
		}
		switch {
		case points(dealer) > 21 || points(hand) > points(dealer):
			result = "你赢了"
		case points(hand) == points(dealer):
			result = "平局"
		default:
			result = "庄家获胜"
		}
	}
	if points(hand) == 21 || points(dealer) == 21 {
		switch {
		case points(hand) == points(dealer):
			result = "双方都是 21 点，平局"
		case points(hand) == 21:
			result = "起手 21 点，你赢了"
		default:
			result = "庄家起手 21 点"
		}
	}
	return func() *ui.Element {
		shown, status := handText(dealer[:1])+"   ?", result
		if result != "" {
			shown = handText(dealer)
		} else {
			status = "要牌还是停牌？"
		}
		return panel(status, cardScene(dealer, hand, result != ""), ui.Text("dealer", "庄家   "+shown), ui.Text("hand", fmt.Sprintf("你的牌   %s   ·   %d 点", handText(hand), points(hand))), ui.Row("actions",
			action("hit", "要牌", func() {
				hand = append(hand, draw())
				if points(hand) > 21 {
					result = "爆牌，庄家获胜"
				} else if points(hand) == 21 {
					finish()
				}
			}).Disabled(result != ""),
			action("stand", "停牌", finish).Disabled(result != "")).Gap(8))
	}
}
