package games

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"time"
)

func duel() Session {
	hp, enemy, potions, turn := 14, 16, 2, 0
	strike := false
	swing := ui.AnimationTimeline{Duration: 550 * time.Millisecond, Paused: true}
	attacks := []int{2, 6, 3}
	resolve := func(hit, block int) {
		swing.Paused = false
		swing.Restart()
		strike = hit > 0
		enemy -= hit
		if enemy > 0 {
			hp -= max(0, attacks[turn%3]-block)
		}
		turn++
	}
	return func() *ui.Element {
		status := fmt.Sprintf("守卫准备造成 %d 点伤害", attacks[turn%3])
		done := hp <= 0 || enemy <= 0
		if hp <= 0 {
			status = "你倒下了"
		} else if enemy <= 0 {
			status = "你夺回了哨塔"
		}
		return panel(status, duelScene(&swing, hp, enemy, turn, strike), ui.Text("health", fmt.Sprintf("你的生命 %d / 14    守卫生命 %d / 16", max(0, hp), max(0, enemy))), ui.Row("actions",
			action("attack", "出击 −4", func() { resolve(4, 0) }).Disabled(done),
			action("shield", "格挡反击 −2", func() { resolve(2, 5) }).Disabled(done),
			action("heal", fmt.Sprintf("药水 ×%d", potions), func() { potions--; hp = min(14, hp+7); resolve(0, 0) }).Disabled(done || potions == 0)).Gap(6))
	}
}

func market() Session {
	prices := []int{3, 5, 2, 4, 6, 3, 7}
	day, coins, stock := 0, 12, 0
	return func() *ui.Element {
		last := day == len(prices)
		price := prices[min(day, len(prices)-1)]
		status := fmt.Sprintf("第 %d / 7 天 · 今日单价 %d", day+1, price)
		if last {
			status = "七日结算 · 未达到目标"
			if coins >= 24 {
				status = "七日结算 · 盈利目标达成"
			}
		}
		return panel(status, marketScene(day, stock, coins), ui.Text("assets", fmt.Sprintf("金币 %d    库存 %d / 4    目标 24 金币", coins, stock)), ui.Row("actions",
			action("buy", "买入", func() { coins -= price; stock++ }).Disabled(last || coins < price || stock == 4),
			action("sell", "卖出", func() { coins += price; stock-- }).Disabled(last || stock == 0),
			action("next", "结束当天", func() {
				day++
				if day == len(prices) {
					coins += stock * price
					stock = 0
				}
			}).Disabled(last)).Gap(8))
	}
}

func signal() Session {
	room := "门厅"
	battery, key, won := false, false, false
	return func() *ui.Element {
		note := "风暴切断了通信。门厅通往仓房和塔顶。"
		var options []*ui.Element
		goTo := func(place string) { options = append(options, action("visit/"+place, place, func() { room = place })) }
		switch room {
		case "门厅":
			goTo("仓房")
			goTo("塔顶")
		case "仓房":
			note = "架上挂着钥匙，角落里有一只上锁的工具箱。"
			options = append(options, action("key", "取钥匙", func() { key = true }).Disabled(key), action("battery", "打开工具箱", func() { battery = true }).Disabled(!key || battery))
			goTo("门厅")
		case "塔顶":
			note = "信号机完好，电池槽空着。"
			if won {
				note = "海面传来三声回应。救援船正在靠岸。"
			} else {
				options = append(options, action("transmit", "装入电池并发报", func() { won = true }).Disabled(!battery))
				goTo("门厅")
			}
		}
		inventory := "背包为空"
		if key {
			inventory = "背包 · 钥匙"
		}
		if battery {
			inventory += "、电池"
		}
		if won {
			inventory = "救援成功"
		}
		return panel(room+"   ·   "+inventory, signalScene(room, key, battery, won), ui.Text("story", note).Wrap(true), ui.Row("choices", options...).Gap(8))
	}
}
