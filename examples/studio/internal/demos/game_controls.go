package demos

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/herlanai/omnigo/examples/marbledrop"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"github.com/herlanai/omnigo/omniui/plugins/game/gpu"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"github.com/herlanai/omnigo/omniui/plugins/game/scene3d/gltf"
	"github.com/herlanai/omnigo/omniui/plugins/game/ui"
)

// State is scoped to one Studio demo window, including native resources.
type controlPreview struct {
	board  *marbledrop.Board
	nav    navigationDemo
	lab    *gameLab
	viewer gameui.Viewer
	stick  gameui.Stick
	atlas  *image.NRGBA
	clip   *game.Clip
	frame  int
	paused bool
	hp     int
	now    time.Duration
	skills []gameui.Skill
	gpu    *gamegpu.Renderer
	mesh   *s.Mesh
	err    error
}

func newControlPreview(id string) *controlPreview {
	d := &controlPreview{}
	switch id {
	case "game-control/physics":
		d.board, d.err = marbledrop.New(marbledrop.Default, true)
	case "game-control/navigation":
		d.nav.reset()
	case "game-control/model", "game-control/metal":
		d.mesh, d.err = gltf.Load(crystals, "crystals.gltf")
		if d.err == nil && id == "game-control/model" {
			d.err = d.viewer.SetMesh(d.mesh)
		}
		if id == "game-control/metal" {
			d.atlas = gemAtlas()
		}
	case "game-control/stick":
	case "game-control/sprite":
		d.atlas = gemAtlas()
		var frames []game.Cel
		for i := range 8 {
			frames = append(frames, game.Cel{Source: image.Rect(i*24, 0, (i+1)*24, 24), Duration: 120 * time.Millisecond})
		}
		d.clip, d.err = game.NewClip(frames)
	case "game-control/hud":
		d.hp = 65
		d.skills = []gameui.Skill{{Name: "治疗 +25"}, {Name: "消耗 −15"}}
	default:
		d.lab, d.err = newLab(crystals)
		if d.err == nil {
			d.lab.tab = map[string]string{"game-control/scene": "Scene", "game-control/tiles": "Tiles", "game-control/gear": "Gear", "game-control/data": "Data", "game-control/play": "Play"}[id]
		}
	}
	return d
}
func (d *controlPreview) close() {
	if d.lab != nil {
		d.lab.quiet()
	}
	if d.gpu != nil {
		d.gpu.Close()
		d.gpu = nil
	}
}

// Eight frames of a turning faceted gem, shared by the CPU and Metal previews.
func gemAtlas() *image.NRGBA {
	atlas := image.NewNRGBA(image.Rect(0, 0, 24*8, 24))
	for i, half := range []int{9, 8, 6, 3, 2, 3, 6, 8} {
		for y := 1; y < 23; y++ {
			width := half * min(y, 24-y) / 11
			for x := -width; x <= width; x++ {
				c := color.NRGBA{R: 32, G: 138, B: 178, A: 255}
				if x < width*(i-4)/5 {
					c = mint
				}
				if y < 9 && x < 0 {
					c = color.NRGBA{R: 178, G: 246, B: 255, A: 255}
				}
				atlas.SetNRGBA(i*24+12+x, y, c)
			}
		}
	}
	return atlas
}
func (d *controlPreview) view(id string) *ui.Element {
	if d.err != nil {
		return ui.Text("control/error", d.err.Error()).Wrap(true)
	}
	switch id {
	case "game-control/physics":
		return d.board.View()
	case "game-control/navigation":
		return d.nav.view()
	case "game-control/model":
		v := &d.viewer
		return ui.Column("model", v.View("model/view", "水晶模型").Height(330),
			ui.Row("model/tools", ui.Button("model/out", "缩小", func() { v.Zoom(1 / 1.2) }), ui.Button("model/in", "放大", func() { v.Zoom(1.2) }), ui.Button("model/reset", "复位", v.Reset)).Gap(8)).Gap(12)
	case "game-control/stick":
		pos := d.stick.Value()
		return ui.Column("stick-demo",
			ui.Row("panels", d.stick.View("stick", "方向", nil), gameui.MiniMap("map", "摇杆位置", game.Box{Min: game.Point{X: -1, Y: -1}, Size: game.Point{X: 2, Y: 2}}, []gameui.Marker{{Position: pos, Color: color.NRGBA{R: 30, G: 148, B: 224, A: 255}}}).Width(112).Height(112)).Gap(16),
			ui.Text("axes", fmt.Sprintf("X  %+.2f     Y  %+.2f", pos.X, pos.Y))).Gap(16)
	case "game-control/sprite":
		var clock func() time.Duration
		label := "暂停"
		if d.paused {
			label = "播放"
			clock = func() time.Duration { return time.Duration(d.frame) * 120 * time.Millisecond }
		}
		return ui.Column("sprite-demo",
			gameui.Sprite("gem", "旋转水晶", d.atlas, d.clip, clock).Width(180).Height(180),
			ui.Canvas("sheet", "图集", func(p *ui.Painter, r ui.Rect) {
				p.Image(r, d.atlas, 0)
				if !d.paused && !p.Theme().ReduceMotion {
					d.frame = int(p.Now() / (120 * time.Millisecond) % 8)
				}
				x := r.X + float64(d.frame)*r.W/8
				p.Line(x, r.Y+r.H-1, x+r.W/8, r.Y+r.H-1, 2, p.Theme().Accent)
			}).Height(48).Width(384),
			ui.Row("sprite-tools", ui.Button("toggle", label, func() { d.paused = !d.paused }), ui.Button("step", "下一帧", func() { d.paused = true; d.frame = (d.frame + 1) % 8 })).Gap(8)).Gap(14)
	case "game-control/hud":
		return ui.Column("hud", gameui.HealthBar("health", d.hp, 100), gameui.SkillBar("skills", d.skills, d.now, func(i int) {
			d.hp = max(0, min(100, d.hp+[]int{25, -15}[i]))
			d.skills[i].ReadyAt = d.now + 2*time.Second
		}), ui.Button("advance", "推进 1 秒", func() { d.now += time.Second }), ui.Text("elapsed", fmt.Sprintf("模拟时间  %.0f s", d.now.Seconds()))).Gap(14)
	case "game-control/metal":
		return d.metalView()
	default:
		return d.lab.view(nil)
	}
}
func (d *controlPreview) metalView() *ui.Element {
	if d.gpu == nil {
		return ui.Button("gpu/start", "启动 Metal", func() { d.gpu, d.err = gamegpu.Open([]*s.Mesh{d.mesh}, d.atlas) })
	}
	return ui.Column("metal",
		ui.Canvas("metal/frame", "Metal 预览", func(p *ui.Painter, r ui.Rect) {
			if d.gpu == nil || d.err != nil {
				return
			}
			t := p.Now()
			if p.Theme().ReduceMotion {
				t = 0
			}
			angle := t.Seconds()
			left, right := s.RotationY(angle), s.RotationY(-angle)
			left.Origin.X, right.Origin.X = -1.3, 1.3
			camera := s.DefaultCamera()
			camera.Position.Z = 4
			i := int(t / (120 * time.Millisecond) % 8)
			frame, err := d.gpu.Render(gamegpu.Frame{Width: 640, Height: 320, Background: color.RGBA{R: 19, G: 32, B: 52, A: 255}, Camera: camera, Batches: []gamegpu.Batch{{Mesh: 0, Instances: []s.Transform{left, right}}}, Sprites: []gamegpu.Sprite{{Source: image.Rect(24*i, 0, 24*i+24, 24), X: 320, Y: 160, Width: 48, Height: 48}}})
			if err != nil {
				d.err = err
				return
			}
			p.Image(r, frame, 8)
		}).Height(320).Animate(true), ui.Button("gpu/stop", "停止并释放", d.close)).Gap(12)
}
