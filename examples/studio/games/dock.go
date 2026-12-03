package games

import (
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"time"

	"github.com/herlanai/omnigo/examples/studio/games/art"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
)

const dockWidth, dockHeight, beaconGoal = 9, 12, 5

type cargoCell struct {
	tint   uint32
	beacon bool
}
type shipment struct {
	tiles []image.Point
	x, y  int
	cargo cargoCell
}

func newShipment(kind int, beacon bool) shipment {
	shapes := [][]image.Point{
		{{-1, 0}, {0, 0}, {1, 0}},
		{{0, 0}, {1, 0}, {0, 1}},
		{{0, 0}, {1, 0}},
		{{0, 0}},
	}
	colors := [...]uint32{0xde9553, 0x68b9b6, 0x9b92c4, 0x87a681}
	return shipment{tiles: shapes[kind], x: dockWidth / 2, cargo: cargoCell{colors[kind], beacon}}
}

type dockState struct {
	deck                      [dockHeight][dockWidth]cargoCell
	active, next              shipment
	rows, beacons, deliveries int
	elapsed                   time.Duration
	closed                    bool
}

func newDock() *dockState {
	s := &dockState{active: newShipment(0, true), next: newShipment(1, false)}
	for x := range dockWidth {
		if x < 3 || x > 5 {
			s.deck[dockHeight-1][x] = cargoCell{tint: 0x748c94}
		}
	}
	return s
}
func (s *dockState) fits(piece shipment) bool {
	for _, offset := range piece.tiles {
		x, y := piece.x+offset.X, piece.y+offset.Y
		if x < 0 || x >= dockWidth || y < 0 || y >= dockHeight || s.deck[y][x].tint != 0 {
			return false
		}
	}
	return true
}
func (s *dockState) move(dx, dy int) bool {
	proposal := s.active
	proposal.x += dx
	proposal.y += dy
	if !s.fits(proposal) {
		return false
	}
	s.active = proposal
	return true
}
func (s *dockState) rotate() {
	piece := s.active
	piece.tiles = make([]image.Point, len(s.active.tiles))
	for i, p := range s.active.tiles {
		piece.tiles[i] = image.Pt(-p.Y, p.X)
	}
	for _, adjust := range [...]image.Point{{0, 0}, {-1, 0}, {1, 0}, {0, 1}, {0, -1}} {
		piece.x = s.active.x + adjust.X
		piece.y = s.active.y + adjust.Y
		if s.fits(piece) {
			s.active = piece
			return
		}
	}
}
func (s *dockState) landing() shipment {
	piece := s.active
	for {
		piece.y++
		if !s.fits(piece) {
			piece.y--
			return piece
		}
	}
}
func (s *dockState) lock() {
	for i, p := range s.active.tiles {
		cell := s.active.cargo
		cell.beacon = cell.beacon && i == 0
		s.deck[s.active.y+p.Y][s.active.x+p.X] = cell
	}
	write := dockHeight - 1
	for y := dockHeight - 1; y >= 0; y-- {
		full := true
		lights := 0
		for _, c := range s.deck[y] {
			if c.tint == 0 {
				full = false
				break
			}
			if c.beacon {
				lights++
			}
		}
		if full {
			s.rows++
			s.beacons += lights
			continue
		}
		s.deck[write] = s.deck[y]
		write--
	}
	for ; write >= 0; write-- {
		s.deck[write] = [dockWidth]cargoCell{}
	}
	s.deliveries++
	s.active = s.next
	s.next = newShipment(rand.IntN(4), s.deliveries%3 == 1)
	s.elapsed = 0
	s.closed = s.beacons >= beaconGoal || !s.fits(s.active)
}
func (s *dockState) descend() {
	if !s.move(0, 1) {
		s.lock()
	}
}
func (s *dockState) step(dt time.Duration) {
	if s.closed {
		return
	}
	s.elapsed += dt
	delay := max(230*time.Millisecond, 850*time.Millisecond-time.Duration(s.rows)*42*time.Millisecond)
	if s.elapsed >= delay {
		s.elapsed -= delay
		s.descend()
	}
}

func paintDock(p *ui.Painter, r ui.Rect, s *dockState, paused bool) {
	art.Draw(p, r, art.Harbor)
	unit := min((r.W-24)/(dockWidth+4), (r.H-20)/dockHeight)
	if unit <= 0 {
		return
	}
	x := r.X + (r.W-float64(dockWidth+4)*unit)/2
	y := r.Y + (r.H-float64(dockHeight)*unit)/2
	field := ui.Rect{X: x, Y: y, W: dockWidth * unit, H: dockHeight * unit}
	p.Fill(field, color.NRGBA{13, 34, 42, 236}, 3)
	for i := 1; i < dockHeight; i++ {
		py := y + float64(i)*unit
		p.Line(x, py, x+field.W, py, 1, ink(0x29444a))
	}
	for i := 1; i < dockWidth; i++ {
		px := x + float64(i)*unit
		p.Line(px, y, px, y+field.H, 1, ink(0x29444a))
	}
	tile := func(col, row int, size, ox, oy float64, c cargoCell, ghost bool) {
		rect := ui.Rect{X: ox + float64(col)*size + 1, Y: oy + float64(row)*size + 1, W: size - 2, H: size - 2}
		if ghost {
			p.Stroke(rect, ink(0x88b6ae), 2, 1)
			return
		}
		b := pen(p, rect, 16, 16)
		b.box(0, 0, 16, 16, 1, 0x513d31)
		b.box(1, 1, 14, 13, 1, c.tint)
		b.line(3, 3, 12, 11, 1.4, 0xf0d6ad)
		b.line(3, 12, 12, 3, 1.4, 0xf0d6ad)
		if c.beacon {
			b.box(4, 4, 8, 8, 4, 0x785435)
			b.box(5, 5, 6, 6, 3, 0xffed81)
		}
	}
	for row, line := range s.deck {
		for col, c := range line {
			if c.tint != 0 {
				tile(col, row, unit, x, y, c, false)
			}
		}
	}
	drawPiece := func(piece shipment, size, ox, oy float64, ghost bool) {
		for i, off := range piece.tiles {
			c := piece.cargo
			c.beacon = c.beacon && i == 0
			tile(piece.x+off.X, piece.y+off.Y, size, ox, oy, c, ghost)
		}
	}
	if !s.closed {
		drawPiece(s.landing(), unit, x, y, true)
		drawPiece(s.active, unit, x, y, false)
	}
	side := x + field.W + 3
	p.Fill(ui.Rect{X: side, Y: y, W: unit * 4, H: unit * 7.4}, ink(0x1d3d44), 3)
	b := pen(p, ui.Rect{X: side, Y: y, W: unit * 4, H: unit * 7.4}, 64, 118)
	b.text(5, 14, 10, "下一批", 0xd9e6db)
	preview := s.next
	preview.x, preview.y = 0, 0
	drawPiece(preview, unit*.63, side+1.4*unit, y+1.3*unit, false)
	b.text(5, 59, 10, "信标", 0xe6d995)
	b.text(5, 77, 16, fmt.Sprintf("%d / %d", s.beacons, beaconGoal), 0xffe098)
	b.text(5, 97, 10, "消行", 0xb5cccb)
	b.text(5, 113, 13, fmt.Sprint(s.rows), 0xe5ede4)
	message := ""
	switch {
	case s.beacons >= beaconGoal:
		message = "信标已收齐"
	case s.closed:
		message = "码头已满"
	case paused:
		message = "已暂停"
	}
	if message != "" {
		p.Fill(ui.Rect{X: x, Y: y + field.H*.42, W: field.W, H: 34}, ink(0x18373d), 3)
		p.Text(x+10, y+field.H*.42+22, message, ink(0xffe3b3))
	}
}

func tidalDock() Session {
	state := newDock()
	var loop game.Loop
	// Park the timeline on pause and at either ending.
	animation := ui.AnimationTimeline{Duration: time.Second, Repeat: -1}
	command := func(key string) bool {
		if state.closed {
			return false
		}
		if key == "Enter" {
			animation.Paused = !animation.Paused
			loop.Reset()
			return true
		}
		if animation.Paused {
			return false
		}
		switch key {
		case "Left":
			state.move(-1, 0)
		case "Right":
			state.move(1, 0)
		case "Up":
			state.rotate()
		case "Down":
			state.descend()
		case "Space":
			state.active = state.landing()
			state.lock()
		default:
			return false
		}
		if state.closed {
			animation.Paused = true
		}
		return true
	}
	return func() *ui.Element {
		field := ui.Timeline("stage", &animation, func(p *ui.Painter, r ui.Rect, _ float64) {
			loop.Advance(p.Now(), animation.Paused, state.step)
			if state.closed {
				animation.Paused = true
			}
			paintDock(p, r, state, animation.Paused)
		}).Label("潮汐码头货舱").Height(315).OnKey(func(e ui.KeyEvent) bool {
			if e.Up || e.Command || e.Ctrl || e.Alt || e.Repeat && (e.Key == "Space" || e.Key == "Enter") {
				return false
			}
			return command(e.Key)
		})
		pause := "暂停"
		if animation.Paused {
			pause = "继续"
		}
		controls := ui.Row("dock/actions", action("left", "左移", func() { command("Left") }), action("right", "右移", func() { command("Right") }), action("rotate", "旋转", func() { command("Up") }), action("drop", "速降", func() { command("Space") })).Gap(6).Disabled(animation.Paused || state.closed)
		return ui.Column("play", field, controls, action("pause", pause, func() { command("Enter") }).Width(86).Disabled(state.closed)).Gap(8)
	}
}
