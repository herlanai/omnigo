package demos

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
)

type navigationDemo struct {
	tiles   *game.TileMap
	space   game.Space2D
	body    game.CharacterBody2D
	exit    game.Area2D
	search  game.AStarGrid2D
	path    []image.Point
	pressed image.Point
	err     error
}

var gateCell = image.Pt(7, 3)
var exitCell = image.Pt(13, 3)

func (d *navigationDemo) reset() {
	m, err := game.NewTileMap(15, 7)
	if err != nil {
		d.err = err
		return
	}
	for y, row := range []string{
		"###############",
		"#.............#",
		"#..##..#..##..#",
		"#......#......#",
		"#..##..#..##..#",
		"#......#......#",
		"###############",
	} {
		for x, tile := range row {
			if tile == '#' {
				m.Set(x, y, 0)
			}
		}
	}
	unit := game.Point{X: 1, Y: 1}
	d.tiles = m
	d.space = game.Space2D{Tiles: []game.TileLayer2D{{Map: m, CellSize: unit, Layers: map[int]uint32{0: 1}}}}
	d.body = game.CharacterBody2D{Bounds: game.Box{Min: game.Point{X: 1, Y: 3}, Size: unit}, Mask: 1}
	d.exit = game.Area2D{Bounds: game.Box{Min: game.Point{X: float64(exitCell.X), Y: float64(exitCell.Y)}, Size: unit}, Mask: 2}
	d.err = nil
	d.pressed = image.Point{}
	d.plan()
}

func (d *navigationDemo) cell() image.Point {
	return image.Pt(int(d.body.Bounds.Min.X), int(d.body.Bounds.Min.Y))
}

func (d *navigationDemo) plan() {
	d.path = d.search.FindPath(d.tiles, d.cell(), exitCell, func(tile int) uint16 {
		if tile == 0 {
			return 0
		}
		return 1
	})
}

func (d *navigationDemo) toggle(p image.Point) {
	if p == d.cell() || p == exitCell || !p.In(image.Rect(1, 1, d.tiles.Cols-1, d.tiles.Rows-1)) {
		return
	}
	if d.tiles.At(p.X, p.Y) == 0 {
		d.tiles.Set(p.X, p.Y, -1)
	} else {
		d.tiles.Set(p.X, p.Y, 0)
	}
	d.plan()
}

// One input advances one fixed tick. The dash crosses several cells in
// one sweep, so a closed gate must stop it even at high velocity.
func (d *navigationDemo) move(delta image.Point) {
	if d.exit.Contains(1) {
		return
	}
	d.body.Velocity = game.Point{X: float64(delta.X) * 10, Y: float64(delta.Y) * 10}
	d.err = d.body.MoveAndSlide(d.space, 100*time.Millisecond)
	if d.err != nil {
		return
	}
	d.exit.Update([]game.Collider2D{{ID: 1, Bounds: d.body.Bounds, Layer: 2}})
	d.plan()
}

func (d *navigationDemo) layout(r ui.Rect) (float64, float64, float64) {
	cell := min(r.W/float64(d.tiles.Cols), r.H/float64(d.tiles.Rows))
	return r.X + (r.W-cell*float64(d.tiles.Cols))/2, r.Y + (r.H-cell*float64(d.tiles.Rows))/2, cell
}

func (d *navigationDemo) draw(p *ui.Painter, r ui.Rect) {
	x, y, size := d.layout(r)
	if size <= 0 {
		return
	}
	rect := func(at image.Point, inset float64) ui.Rect {
		return ui.Rect{X: x + (float64(at.X)+inset)*size, Y: y + (float64(at.Y)+inset)*size, W: size * (1 - 2*inset), H: size * (1 - 2*inset)}
	}
	teal := color.NRGBA{76, 226, 195, 255}
	gold := color.NRGBA{255, 192, 92, 255}
	p.Fill(ui.Rect{X: x, Y: y, W: size * float64(d.tiles.Cols), H: size * float64(d.tiles.Rows)}, color.NRGBA{16, 27, 43, 255}, 9)
	for j := range d.tiles.Rows {
		for i := range d.tiles.Cols {
			at := image.Pt(i, j)
			col := color.NRGBA{26, 43, 62, 255}
			if d.tiles.At(i, j) == 0 {
				col = color.NRGBA{62, 83, 108, 255}
			}
			p.Fill(rect(at, .035), col, 4)
		}
	}
	p.Stroke(rect(gateCell, .09), gold, 4, 2)
	if d.tiles.At(gateCell.X, gateCell.Y) == 0 {
		g := rect(gateCell, .2)
		for i := range 3 {
			a := g.X + g.W*float64(i)/2
			p.Line(a, g.Y, a, g.Y+g.H, 3, gold)
		}
	}
	for _, cell := range d.path {
		p.Fill(rect(cell, .425), teal, size)
	}
	p.Stroke(rect(exitCell, .16), teal, size, 3)
	p.Fill(rect(exitCell, .36), teal, size)
	avatar := rect(d.cell(), .17)
	p.Fill(avatar, color.NRGBA{239, 247, 255, 255}, size*.2)
	p.Fill(ui.Rect{X: avatar.X + .23*avatar.W, Y: avatar.Y + .26*avatar.H, W: avatar.W * .68, H: avatar.H * .36}, color.NRGBA{21, 104, 166, 255}, size)
}

func (d *navigationDemo) view() *ui.Element {
	if d.err != nil {
		return ui.Text("control/error", d.err.Error())
	}
	won := d.exit.Contains(1)
	status := "没有可通行的路线"
	if won {
		status = "已进入终点区域"
	} else if len(d.path) > 0 {
		visibility := "视线畅通"
		half := game.Point{X: .5, Y: .5}
		if _, blocked := d.space.Raycast(d.body.Bounds.Min.Add(half), d.exit.Bounds.Min.Add(half), 1); blocked {
			visibility = "视线受阻"
		}
		status = fmt.Sprintf("最短路线还剩 %d 步    ·    %s", len(d.path)-1, visibility)
	}
	gate := "打开闸门"
	if d.tiles.At(gateCell.X, gateCell.Y) < 0 {
		gate = "关闭闸门"
	}
	board := ui.Canvas("nav/map", "方向键移动，点击格子切换障碍", d.draw).Height(304).OnPointer(func(e ui.PointerEvent, r ui.Rect) {
		if e.Kind == "cancel" {
			d.pressed = image.Point{}
			return
		}
		if won || (e.Kind != "down" && e.Kind != "up") {
			return
		}
		x, y, size := d.layout(r)
		if size <= 0 {
			return
		}
		cell := image.Pt(int(math.Floor((e.X-x)/size)), int(math.Floor((e.Y-y)/size)))
		if e.Kind == "down" {
			d.pressed = cell
			return
		}
		if cell == d.pressed {
			d.toggle(cell)
		}
		d.pressed = image.Point{}
	}).OnKey(func(e ui.KeyEvent) bool {
		if e.Up || won {
			return false
		}
		switch e.Key {
		case "Left":
			d.move(image.Pt(-1, 0))
		case "Right":
			d.move(image.Pt(1, 0))
		case "Up":
			d.move(image.Pt(0, -1))
		case "Down":
			d.move(image.Pt(0, 1))
		default:
			return false
		}
		return true
	})
	return ui.Column("nav", ui.Row("nav/actions",
		ui.Button("nav/next", "沿路线走一步", func() {
			if len(d.path) > 1 {
				d.move(d.path[1].Sub(d.cell()))
			}
		}).Disabled(len(d.path) < 2),
		ui.Button("nav/dash", "向右冲刺", func() { d.move(image.Pt(d.tiles.Cols, 0)) }).Disabled(won),
		ui.Button("nav/gate", gate, func() { d.toggle(gateCell) }).Disabled(won || d.cell() == gateCell),
		ui.Button("nav/reset", "复位", d.reset)).Gap(8),
		board, ui.Text("nav/status", status)).Gap(12)
}
