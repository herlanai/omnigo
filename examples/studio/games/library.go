// Package games contains playable native Studio examples. A factory owns one
// play session so opening another window or restarting creates fresh state.
package games

import (
	"fmt"
	"github.com/herlanai/omnigo/demo/wingsuit/flight"
	"github.com/herlanai/omnigo/examples/studio/games/art"
	"github.com/herlanai/omnigo/examples/studio/games/offroad"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type Session func() *ui.Element
type Entry struct {
	ID, Title, Genre, Rules string
	New                     func() Session
}

var Library = []Entry{
	{flight.ID, "穿云 · 翼装飞行", "3D 峡谷飞行", "空格起飞或暂停，方向键或拖动操控，V 切换视角，H 切换辅助。穿过山门和 8 道光环，在谷底着陆。", func() Session { return flight.New().View }},
	{offroad.ID, "松岭越野", "3D 越野计时赛", "穿过 8 道旗门，漏过每道加时 5 秒。↑ 加速，↓ 刹车，← → 转向，空格暂停，回车重赛。", func() Session { return offroad.New().View }},
	{"game/weiqi", "十九路围棋", "围棋 · 本地双人", "黑先白后，点击交叉点落子。双方连续停着后共同标记死子，按面积计分，白贴 7.5 点。", weiqi},
	{"game/tidal-dock", "潮汐码头", "落块消除", "填满一行卸下货箱，回收五枚金色信标。聚焦货舱后用 ← → 移动，↑ 旋转，↓ 加速，空格速降，回车暂停。", tidalDock},
	{"game/maze", "地下信标", "3D 第一人称探索", "在石廊中找到 (5, 5) 的金色出口。点击前进和转向，或聚焦画面后用方向键探索。", maze},
	{"game/golf", "海风果岭", "体育", "根据风力选择球杆，六杆内让球恰好停在第 18 格。", golf},
	{"game/defense", "五波围城", "塔防策略", "修墙、建塔并抵挡五波攻势。每座箭塔抵消两点兵力。", defense},
	{"game/letters", "深空密电", "文字猜谜", "逐个选择英文字母，六次猜错之前破解太空词汇。", letters},
	{"game/warehouse", "月港货仓", "推箱解谜", "点击相邻地格移动，把所有货箱推到标记处。", warehouse},
	{"game/slider", "八格拼图", "滑块拼图", "点击空位旁的数字，按 1 到 8 排列。", slider},
	{"game/lights", "熄灯时刻", "逻辑解谜", "每次切换一个灯及其上下左右邻灯，将灯全部熄灭。", lights},
	{"game/pairs", "星图档案", "记忆配对", "翻开两张卡，找出全部六对星图。", pairs},
	{"game/line", "三子连线", "棋盘对弈", "执 X 与电脑轮流落子，先连成三子获胜。", lineGame},
	{"game/cards", "二十一点", "纸牌", "要牌或停牌。尽量接近 21 点，并胜过庄家。", cards},
	{"game/duel", "哨塔守卫", "回合制战斗", "观察对手的攻击预告，选择出击、格挡或治疗。", duel},
	{"game/market", "七日集市", "模拟经营", "随每日价格买卖货物，七天内让资产达到 24 金币。", market},
	{"game/signal", "失联灯塔", "文字冒险", "探索灯塔，找到信号灯需要的零件并呼叫救援。", signal},
	{"game/orbit", "轨道截击", "街机射击", "移动炮台击落六个目标，三个目标突破防线即结束。", shooter},
}

func action(id, label string, fn func()) *ui.Element {
	return ui.Button(id, label, fn).Variant(ui.Outline)
}
func board(style string, labels []string, columns int, selectCell func(int), locked func(int) bool) *ui.Element {
	width := 56.0
	if columns >= 6 {
		width = 38
	}
	var rows []*ui.Element
	for start := 0; start < len(labels); start += columns {
		var cells []*ui.Element
		for i := start; i < min(start+columns, len(labels)); i++ {
			cell := action(fmt.Sprintf("cell/%d", i), labels[i], func() { selectCell(i) }).Width(width).Height(width)
			if style != "" {
				cell.PaintSurface(func(p *ui.Painter, r ui.Rect) { drawTile(style, labels[i], i, pen(p, r, 48, 48)) })
			}
			if locked != nil {
				cell.Disabled(locked(i))
			}
			cells = append(cells, cell)
		}
		rows = append(rows, ui.Row(fmt.Sprintf("row/%d", start), cells...).Gap(2))
	}
	grid := ui.Column("grid", rows...).Gap(2)
	if style == "" {
		return grid
	}
	grid.Width(float64(columns)*(width+2) - 2)
	return ui.Row("board", ui.Column("board/left").Grow(1), grid, ui.Column("board/right").Grow(1)).Padding(10).Gap(0).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		scene := art.Workshop
		switch style {
		case "pairs", "lights":
			scene = art.Space
		case "line", "slider":
			scene = art.Felt
		}
		art.Draw(p, r, scene)
	})
}

func panel(status string, children ...*ui.Element) *ui.Element {
	return ui.Column("play", append([]*ui.Element{ui.Text("score", status).FontWeight(600).Wrap(true)}, children...)...).Gap(14)
}

func adjacent(a, b, cols int) bool {
	return a/cols == b/cols && (a-b == 1 || b-a == 1) || a-b == cols || b-a == cols
}
