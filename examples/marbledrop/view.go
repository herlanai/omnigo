package marbledrop

import (
	"fmt"
	"image/color"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	gameui "github.com/herlanai/omnigo/omniui/plugins/game/ui"
)

// Board shares a single document between editing and preview. Launching
// creates an independent physics world and never writes back simulated poses.
type Board struct {
	level   *level
	editor  gameui.PlacementEditor
	active  *run
	data    *ui.TextBuffer
	message string
	editing bool
}

// NewPlayer is the application entry used by the standalone exporter.
func NewPlayer(data []byte) (func() *ui.Element, error) {
	b, err := New(data, false)
	if err != nil {
		return nil, err
	}
	return b.View, nil
}

func New(data []byte, editing bool) (*Board, error) {
	l, err := load(data)
	if err != nil {
		return nil, err
	}
	b := &Board{level: l, editing: editing}
	b.editor = gameui.PlacementEditor{Nodes: l.Nodes, Size: size, Snap: .1, Draw: b.draw, Hit: b.hit}
	for i, n := range l.Nodes {
		if n.ID == "ramp" {
			b.editor.Selected = i
		}
	}
	return b, nil
}

func (b *Board) hit(n game.Placement, p game.Point) bool {
	d := b.level.Resources[n.Resource].Shapes[0]
	x, y := p.X-n.Offset.X, p.Y-n.Offset.Y
	sin, cos := math.Sincos(n.Angle)
	if d.Radius > 0 {
		return math.Hypot(x, y) <= d.Radius+.12
	}
	return math.Abs(x*cos+y*sin) <= d.Half.X+.08 && math.Abs(y*cos-x*sin) <= d.Half.Y+.12
}
func (b *Board) draw(p *ui.Painter, r ui.Rect, nodes []game.Placement, selected int) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	k := r.W / size.X
	p = p.Clipped(r)
	col := func(v uint32) color.NRGBA {
		return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
	}
	disk := func(x, y, rad float64, v uint32) {
		p.Fill(ui.Rect{X: x - rad, Y: y - rad, W: rad * 2, H: rad * 2}, col(v), rad)
	}
	p.Fill(r, col(0x101c32), 12)
	for i := 1; i < 16; i++ {
		for j := 1; j < 8; j++ {
			disk(r.X+float64(i)*k, r.Y+float64(j)*k, 1.25, 0x344664)
		}
	}
	for i, n := range nodes {
		d := b.level.Resources[n.Resource].Shapes[0]
		if b.active != nil {
			body := b.active.world.Body(n.ID)
			pos := body.GetPosition()
			n.Offset, n.Angle = game.Point{X: pos.X, Y: pos.Y}, body.GetAngle()
		}
		x, y := r.X+n.Offset.X*k, r.Y+n.Offset.Y*k
		sn, cs := math.Sincos(n.Angle)
		if d.Radius > 0 {
			a := d.Radius * k
			if n.ID == "ball" {
				disk(x, y, a, 0xff9b37)
				disk(x-a*.24, y-a*.28, a*.52, 0xffcf60)
				disk(x+a*.62*cs, y+a*.62*sn, a*.18, 0xfff2bf)
			} else {
				disk(x, y, a, 0x6886b4)
				disk(x, y, a*.52, 0x293c5c)
			}
			if i == selected {
				p.Stroke(ui.Rect{X: x - a - 3, Y: y - a - 3, W: 2*a + 6, H: 2*a + 6}, col(0xffffff), a+3, 1)
			}
		} else {
			dx, dy := cs*k*d.Half.X, sn*k*d.Half.X
			thickness := 2 * k * d.Half.Y
			if d.Sensor {
				p.Line(x-dx, y-dy, x+dx, y+dy, thickness, col(0x4ae2bd))
				for _, side := range []float64{-1, 1} {
					a, c := x+side*dx, y+side*dy
					p.Line(a, c, a+.4*k*sn, c-.4*k*cs, 3, col(0x4ae2bd))
				}
			} else {
				p.Line(x-dx, y-dy, x+dx, y+dy, thickness+4, col(0x405888))
				p.Line(x-dx, y-dy, x+dx, y+dy, thickness, col(0x9fbaff))
			}
			if i == selected {
				for _, side := range []float64{-1, 1} {
					disk(x+side*dx, y+side*dy, 5, 0xffffff)
				}
			}
		}
	}
}

func (b *Board) start() {
	r, err := launch(b.level)
	if err != nil {
		b.message = err.Error()
		return
	}
	b.active = r
	b.message = ""
}

func (b *Board) View() *ui.Element {
	if b.data != nil {
		return ui.Column("scene/data", ui.Text("scene/help", "复制场景 JSON 保存为关卡文件，或粘贴已有场景后导入。"),
			ui.Textarea("scene/json", "场景 JSON", b.data).Height(248),
			ui.Row("scene/io", ui.Button("scene/import", "导入场景", func() {
				if err := b.replace([]byte(b.data.String())); err != nil {
					b.message = err.Error()
				}
			}), ui.Button("scene/back", "返回", func() { b.data = nil; b.message = "" })).Gap(8), ui.Text("scene/error", b.message).Wrap(true)).Gap(10)
	}
	if b.editing && b.active == nil {
		return ui.Column("studio/board", ui.Row("studio/actions", ui.Button("scene/play", "试玩", b.start),
			ui.Button("scene/open", "打开", func() { b.dialog(false) }),
			ui.Button("scene/save", "另存为", func() { b.dialog(true) }),
			ui.Button("scene/data-button", "场景 JSON", func() {
				raw, err := b.level.Encode()
				if err != nil {
					b.message = err.Error()
					return
				}
				b.data = ui.NewTextBuffer(string(raw))
			})).Gap(8).Disabled(b.editor.Editing()), b.editor.View("scene/edit"), ui.Text("scene/message", b.message).Wrap(true)).Gap(8)
	}
	stage := ui.Canvas("play/field", "弹珠轨道", func(p *ui.Painter, r ui.Rect) {
		if a := b.active; a != nil && a.done == "" {
			if p.Theme().ReduceMotion {
				for a.done == "" {
					a.tick(time.Second / 60)
				}
			} else if _, err := a.loop.Advance(p.Now(), false, a.tick); err != nil {
				a.done = err.Error()
			}
		}
		box := gameui.FitWorld(r, size)
		b.draw(p, box, b.level.Nodes, -1)
		if a := b.active; a != nil && a.done != "" {
			p.Text(box.X+16, box.Y+26, a.done, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}).Height(324).Animate(b.active != nil && b.active.done == "")
	if b.editing {
		return ui.Column("studio/preview", ui.Row("preview/actions", ui.Button("scene/stop", "返回编辑", func() { b.active = nil }), ui.Button("scene/replay", "重新试玩", b.start)).Gap(8), stage).Gap(12)
	}
	n := &b.level.Nodes[b.editor.Selected]
	angle := int(math.Round(n.Angle * 180 / math.Pi))
	turn := func(delta float64) { b.active = nil; n.Angle += delta * math.Pi / 36 }
	return ui.Column("player",
		ui.Heading("title", "Marble Drop", 1),
		ui.Text("instructions", "调整轨道，让金色弹珠落入绿色接收槽。"),
		stage, ui.Row("actions", ui.Button("less", "−5°", func() { turn(-1) }).Disabled(angle <= -45),
			ui.Text("angle", fmt.Sprintf("轨道   %d°", angle)), ui.Button("more", "+5°", func() { turn(1) }).Disabled(angle >= 45),
			ui.Button("launch", "释放弹珠", b.start), ui.Button("reset", "收回", func() { b.active = nil })).Gap(12),
		ui.Text("message", b.message)).Gap(12).Padding(20)
}
