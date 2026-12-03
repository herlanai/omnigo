package games

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"math"
)

const goSize = 19
const intersections = goSize * goSize
const blackStone byte = 1
const whiteStone byte = 2

type goBoard [intersections]byte
type goPosition struct {
	board        goBoard
	turn         byte
	last, passes int
	captures     [3]int
}
type goMatch struct {
	goPosition
	history  []goPosition
	dead     [intersections]bool
	finished bool
	note     string
}

func newGoMatch() *goMatch { return &goMatch{goPosition: goPosition{turn: blackStone, last: -1}} }
func neighbors(at int, visit func(int)) {
	if at%goSize > 0 {
		visit(at - 1)
	}
	if at%goSize < goSize-1 {
		visit(at + 1)
	}
	if at >= goSize {
		visit(at - goSize)
	}
	if at < intersections-goSize {
		visit(at + goSize)
	}
}

// region returns a connected component and a mask of the colors touching it.
// Bit zero denotes an empty intersection (a liberty for a stone group).
func (b *goBoard) region(at int) ([]int, byte) {
	var seen [intersections]bool
	queue := []int{at}
	seen[at] = true
	var border byte
	for i := 0; i < len(queue); i++ {
		neighbors(queue[i], func(n int) {
			if b[n] != b[at] {
				border |= 1 << b[n]
				return
			}
			if !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		})
	}
	return queue, border
}
func (m *goMatch) play(at int) {
	if m.finished {
		return
	}
	if m.passes == 2 {
		if m.board[at] != 0 {
			group, _ := m.board.region(at)
			mark := !m.dead[at]
			for _, p := range group {
				m.dead[p] = mark
			}
		}
		return
	}
	if m.board[at] != 0 {
		m.note = "此处已有棋子"
		return
	}
	next := m.board
	next[at] = m.turn
	taken := 0
	neighbors(at, func(n int) {
		if next[n] != 3-m.turn {
			return
		}
		group, border := next.region(n)
		if border&1 == 0 {
			for _, p := range group {
				next[p] = 0
			}
			taken += len(group)
		}
	})
	if _, border := next.region(at); border&1 == 0 {
		m.note = "此手无气"
		return
	}
	for i := len(m.history) - 1; i >= 0; i-- {
		if m.history[i].board == next {
			m.note = "此手会重复先前局面"
			return
		}
	}
	m.history = append(m.history, m.goPosition)
	m.board = next
	m.captures[m.turn] += taken
	m.turn = 3 - m.turn
	m.last = at
	m.passes = 0
	m.note = ""
}
func (m *goMatch) pass() {
	if m.passes >= 2 || m.finished {
		return
	}
	m.history = append(m.history, m.goPosition)
	m.turn = 3 - m.turn
	m.passes++
	m.note = ""
}
func (m *goMatch) undo() {
	if n := len(m.history); n > 0 {
		m.goPosition = m.history[n-1]
		m.history = m.history[:n-1]
		m.dead = [intersections]bool{}
		m.finished = false
		m.note = ""
	}
}
func (m *goMatch) area() (black, white float64) {
	b := m.board
	for i, dead := range m.dead {
		if dead {
			b[i] = 0
		}
	}
	var seen [intersections]bool
	for i, stone := range b {
		switch stone {
		case blackStone:
			black++
		case whiteStone:
			white++
		default:
			if seen[i] {
				continue
			}
			group, border := b.region(i)
			for _, p := range group {
				seen[p] = true
			}
			switch border {
			case 1 << blackStone:
				black += float64(len(group))
			case 1 << whiteStone:
				white += float64(len(group))
			}
		}
	}
	return black, white + 7.5
}

const goLetters = "ABCDEFGHJKLMNOPQRST"
const goPitch = 32
const goRim = 18
const goExtent = goPitch*goSize + 2*goRim

func goCoord(col, row int) string { return fmt.Sprintf("%c%d", goLetters[col], goSize-row) }
func goStar(n int) bool           { return n == 3 || n == 9 || n == 15 }

func woodCell(p *ui.Painter, r ui.Rect, col, row int) {
	p.Fill(r, ink(0xe2b977), 0)
	for i := range 3 {
		y := r.Y + r.H*(.17+.31*float64(i))
		phase := float64(row*5+i) * 1.6
		dy := func(x int) float64 { return 1.4 * math.Sin(phase+float64(x)*.58) }
		p.Line(r.X, y+dy(col), r.X+r.W, y+dy(col+1), .7, ink(0xdbb174))
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	left, right, top, bottom := r.X, r.X+r.W, r.Y, r.Y+r.H
	if col == 0 {
		left = cx
	}
	if col == goSize-1 {
		right = cx
	}
	if row == 0 {
		top = cy
	}
	if row == goSize-1 {
		bottom = cy
	}
	p.Line(left, cy, right, cy, 1, ink(0x6f4d2f))
	p.Line(cx, top, cx, bottom, 1, ink(0x6f4d2f))
	if goStar(col) && goStar(row) {
		p.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, ink(0x493420), 3)
	}
}

func paintGoStone(p *ui.Painter, r ui.Rect, stone byte, last, dead bool) {
	d := min(r.W, r.H) * .89
	x, y := r.X+(r.W-d)/2, r.Y+(r.H-d)/2
	disc := func(dx, dy, diam float64, c uint32) {
		p.Fill(ui.Rect{X: x + dx, Y: y + dy, W: diam, H: diam}, ink(c), diam/2)
	}
	disc(1, 2, d, 0xab8656)
	if stone == blackStone {
		disc(0, 0, d, 0x181e22)
		disc(.06*d, .04*d, .83*d, 0x292f32)
		disc(.17*d, .12*d, .48*d, 0x373c3d)
	} else {
		disc(0, 0, d, 0xc5c2b4)
		disc(.03*d, 0, .92*d, 0xe9e6dc)
		disc(.11*d, .05*d, .73*d, 0xfaf8ee)
	}
	if last {
		disc(.40*d, .40*d, .20*d, 0xc77a4d)
	}
	if dead {
		p.Line(x+d*.27, y+d*.27, x+d*.73, y+d*.73, 2, ink(0xc9563b))
		p.Line(x+d*.73, y+d*.27, x+d*.27, y+d*.73, 2, ink(0xc9563b))
	}
}

func (m *goMatch) field() *ui.Element {
	var rows []*ui.Element
	for row := range goSize {
		var cells []*ui.Element
		for col := range goSize {
			at := row*goSize + col
			coord := goCoord(col, row)
			label := coord + " " + []string{"空点", "黑子", "白子"}[m.board[at]]
			cell := ui.Button("go/"+coord, "", func() { m.play(at) }).Label(label).Width(goPitch).Height(goPitch).Padding(0).PaintSurface(func(p *ui.Painter, r ui.Rect) {
				woodCell(p, r, col, row)
				if stone := m.board[at]; stone != 0 {
					paintGoStone(p, r, stone, m.last == at, m.dead[at])
				}
			})
			cells = append(cells, cell)
		}
		rows = append(rows, ui.Row(fmt.Sprintf("go/row/%d", row), cells...).Gap(0).Height(goPitch))
	}
	return ui.Column("board", rows...).Width(goExtent).Height(goExtent).Gap(0).Padding(goRim).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, ink(0xe2b977), 6)
		for n := range goSize {
			offset := float64(goRim + n*goPitch + goPitch/2)
			p.StyledText(r.X+offset-4, r.Y+13, string(goLetters[n]), ui.TextSpan{}, 10, ink(0x684a32))
			p.StyledText(r.X+3, r.Y+offset+4, fmt.Sprint(goSize-n), ui.TextSpan{}, 10, ink(0x684a32))
		}
	})
}
func weiqi() Session {
	m := newGoMatch()
	return func() *ui.Element {
		turn := []string{"", "黑", "白"}[m.turn]
		status := fmt.Sprintf("轮到%s棋　·　黑提 %d　白提 %d", turn, m.captures[blackStone], m.captures[whiteStone])
		if m.passes == 1 {
			status += "　·　上一手停着"
		}
		if m.note != "" {
			status += "　·　" + m.note
		}
		controls := []*ui.Element{action("undo", "悔棋", m.undo).Disabled(len(m.history) == 0)}
		if m.passes == 2 {
			black, white := m.area()
			status = fmt.Sprintf("黑 %.0f 点　白 %.1f 点（含贴点）", black, white)
			if m.finished {
				winner := "白"
				if black > white {
					winner = "黑"
				}
				status += fmt.Sprintf("　·　%s胜 %.1f 点", winner, math.Abs(black-white))
			} else {
				status += "　·　点击棋串标记或取消死子"
				controls = append(controls, action("settle", "确认结算", func() { m.finished = true }), action("resume", "继续对弈", func() { m.undo(); m.undo() }))
			}
		} else {
			controls = append(controls, action("pass", "停一手", m.pass))
		}
		return ui.Column("play", ui.Text("score", status).Wrap(true), ui.Row("go/actions", controls...).Gap(8), m.field()).Gap(8)
	}
}
