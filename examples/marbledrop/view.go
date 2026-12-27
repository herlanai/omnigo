package marbledrop

import (
	"fmt"
	"image"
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
	sky     *image.NRGBA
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
		b.draw(p, gameui.FitWorld(r, size), b.level.Nodes, -1)
	}).Height(324).AnimateWhile(func() bool { return b.active != nil && b.active.done == "" })
	if b.active != nil && b.active.done != "" {
		stage.Description(b.active.done)
	}
	if b.editing {
		return ui.Column("studio/preview", ui.Row("preview/actions", ui.Button("scene/stop", "返回编辑", func() { b.active = nil }), ui.Button("scene/replay", "重新试玩", b.start)).Gap(8), stage).Gap(12)
	}
	n := &b.level.Nodes[b.editor.Selected]
	angle := int(math.Round(n.Angle * 180 / math.Pi))
	turn := func(delta float64) { b.active = nil; n.Angle += delta * math.Pi / 36 }
	return ui.Column("player",
		ui.Row("header",
			ui.Canvas("mark", "弹珠", drawMark).Width(42).Height(42),
			ui.Heading("title", "Marble Drop", 1).FontWeight(700).Height(42).Grow(1),
			ui.Text("instructions", "调整轨道，让金色弹珠落入绿色接收槽。").Height(42).Muted(true),
		).Gap(12),
		stage.Height(360),
		ui.Row("actions",
			ui.Text("angle", fmt.Sprintf("轨道    %d°", angle)).FontWeight(600).Width(88).Height(40),
			ui.Button("less", "−5°", func() { turn(-1) }).Variant(ui.Outline).Size(ui.ControlLarge).Disabled(angle <= -45),
			ui.Button("more", "+5°", func() { turn(1) }).Variant(ui.Outline).Size(ui.ControlLarge).Disabled(angle >= 45),
			ui.Text("message", b.message).Height(40).Grow(1),
			ui.Button("reset", "收回", func() { b.active = nil }).Variant(ui.Ghost).Size(ui.ControlLarge),
			ui.Button("launch", "释放弹珠", b.start).Size(ui.ControlLarge).Width(132).Variant(ui.Outline).
				TextColor(rgb(0x332008)).WithSurfacePainter(launchButton, false),
		).Gap(12),
	).Gap(22).Padding(20)
}
