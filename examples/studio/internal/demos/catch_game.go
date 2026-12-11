package demos

import (
	"embed"
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/herlanai/omnigo/examples/studio/games/art"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"github.com/herlanai/omnigo/omniui/plugins/game/scene3d/gltf"
	"github.com/herlanai/omnigo/omniui/plugins/game/ui"
)

//go:embed crystals.gltf
var crystals embed.FS

// The simulation uses lane units in both presentations. Y increases toward the player.
type catchGame struct {
	lab            *gameLab
	showLab        bool
	preview        *gameui.Viewer
	inspecting     bool
	previewErr     error
	root           game.Node[game.Point]
	player, gem    *game.Node[game.Point]
	input          game.InputMap
	cooldown       time.Duration
	loop           game.Loop
	running        bool
	caught, missed int
	rotation       float64
	model          *scene3d.Mesh
	renderer       scene3d.Renderer
	triangles      []scene3d.Triangle
}

func newCatchGame() *catchGame {
	g := &catchGame{}
	for source, action := range map[string]string{"left": "left", "a": "left", "right": "right", "d": "right", "space": "expand", "button/left": "left", "button/right": "right", "button/expand": "expand"} {
		g.input.Bind(source, action)
	}
	g.player = g.root.Add(game.Point{X: 1, Y: 3.4})
	g.gem = g.root.Add(game.Point{})
	g.gem.Update = func(p *game.Point, dt time.Duration) { p.Y += dt.Seconds() * 1.65 }
	return g
}

func (g *catchGame) move(delta float64) { g.player.Local.X = max(0, min(2, g.player.Local.X+delta)) }

// All Studio controls issue discrete commands, including keyboard repeats.
func (g *catchGame) command(source string) bool {
	if !g.input.Set(source, true) {
		return false
	}
	g.input.Set(source, false)
	if g.input.State("left").JustPressed {
		g.move(-1)
	}
	if g.input.State("right").JustPressed {
		g.move(1)
	}
	if g.input.State("expand").JustPressed && g.running && g.cooldown == 0 {
		g.cooldown = 3 * time.Second
	}
	g.input.EndStep()
	return true
}

func (g *catchGame) paddle() game.Box {
	x := g.player.Local.X
	left, right := x, x+.85
	if g.cooldown > 2250*time.Millisecond {
		left = max(0, left-1)
		right = min(2.85, right+1)
	}
	return game.Box{Min: game.Point{X: left, Y: g.player.Local.Y}, Size: game.Point{X: right - left, Y: .22}}
}

func (g *catchGame) tick(dt time.Duration) {
	g.root.Step(dt)
	g.rotation = math.Mod(g.rotation+dt.Seconds()*2, 2*math.Pi)
	player := g.paddle()
	g.cooldown = max(0, g.cooldown-dt)
	drop := game.Box{Min: g.gem.Local.Add(game.Point{X: .24}), Size: game.Point{X: .36, Y: .36}}
	if player.Overlaps(drop) {
		g.caught++
	} else if drop.Min.Y > 4 {
		g.missed++
	} else {
		return
	}
	lanes := [...]float64{0, 2, 1, 0, 1, 2, 2, 0, 1}
	g.gem.Local = game.Point{X: lanes[(g.caught+g.missed)%len(lanes)]}
}

var (
	night     = color.NRGBA{18, 28, 48, 255}
	laneColor = color.NRGBA{56, 78, 108, 255}
	mint      = color.NRGBA{89, 226, 189, 255}
	gold      = color.NRGBA{255, 189, 79, 255}
)

func (g *catchGame) view(spatial bool) *ui.Element {
	if spatial && g.showLab {
		return g.lab.view(func() { g.lab.quiet(); g.showLab = false })
	}
	if spatial && g.inspecting {
		back := ui.Button("model/back", "Back to game", func() { g.inspecting = false })
		if g.previewErr != nil {
			return ui.Column("plugin", back, ui.Text("model/error", g.previewErr.Error()).Wrap(true))
		}
		v := g.preview
		return ui.Column("plugin",
			ui.Text("model/help", "Drag to orbit the crystal cluster, or use arrow keys. Home resets the view.").Wrap(true),
			v.View("model/view", "Crystal cluster"),
			ui.Row("model/tools", back, ui.Button("model/out", "−", func() { v.Zoom(1 / 1.2) }), ui.Button("model/in", "+", func() { v.Zoom(1.2) }), ui.Button("model/reset", "Reset", v.Reset)).Gap(6)).Gap(10)
	}
	label := "Start"
	if g.running {
		label = "Pause"
	} else if g.loopStarted() {
		label = "Resume"
	}
	canvas := ui.Canvas("game", "Catch the falling crystals", func(p *ui.Painter, r ui.Rect) {
		if _, err := g.loop.Advance(p.Now(), !g.running, g.tick); err != nil {
			g.loop.Reset()
		}
		art.Draw(p, r, art.Cavern)
		if spatial {
			g.draw3D(p, r)
		} else {
			g.draw2D(p, r)
		}
		status := "Expand ready"
		if g.cooldown > 2250*time.Millisecond {
			status = "Expanded"
		} else if g.cooldown > 0 {
			status = fmt.Sprintf("Expand %.1fs", g.cooldown.Seconds())
		}
		p.Text(r.X+12, r.Y+21, fmt.Sprintf("Caught %d   ·   Missed %d   ·   %s", g.caught, g.missed, status), color.NRGBA{243, 248, 255, 255})
	}).Height(236).Animate(g.running).OnKey(func(ev ui.KeyEvent) bool {
		if ev.Up || ev.Command || ev.Alt || ev.Ctrl {
			return false
		}
		switch ev.Key {
		case "Left", "Right", "Space":
			return g.command(strings.ToLower(ev.Key))
		}
		return false
	}).OnTextInput(func(value string) {
		// The native host sends unmodified printable keys as committed text.
		switch key := strings.ToLower(value); key {
		case "a", "d":
			g.command(key)
		}
	})
	panel := ui.Column("plugin", ui.Text("game/help", "Catch the amber crystals. Use ←/→ or A/D to move. Press Space to widen the paddle briefly.").Wrap(true), canvas, ui.Row("game/actions",
		ui.Button("pause", label, func() { g.running = !g.running; g.loop.Reset() }),
		ui.Button("game/left", "Left", func() { g.command("button/left") }).Variant(ui.Outline),
		ui.Button("game/right", "Right", func() { g.command("button/right") }).Variant(ui.Outline),
		ui.Button("game/expand", "Expand", func() { g.command("button/expand") }).Variant(ui.Outline),
		ui.Button("game/reset", "Reset", func() {
			g.running = false
			g.cooldown = 0
			g.input.Reset()
			g.loop.Reset()
			g.caught, g.missed = 0, 0
			g.rotation = 0
			g.gem.Local = game.Point{}
			g.player.Local.X = 1
		}).Variant(ui.Outline)).Gap(6)).Gap(10)
	if !spatial {
		return panel
	}
	return ui.Column("spatial", panel, ui.Row("game/modes", ui.Button("model/open", "Inspect glTF model", func() {
		g.running = false
		g.loop.Reset()
		g.input.Reset()
		g.inspecting = true
		if g.preview == nil {
			g.preview = new(gameui.Viewer)
			mesh, err := gltf.Load(crystals, "crystals.gltf")
			if err == nil {
				err = g.preview.SetMesh(mesh)
			}
			g.previewErr = err
		}
	}).Variant(ui.Outline), ui.Button("lab/open", "Game Lab", func() {
		g.running = false
		g.loop.Reset()
		g.input.Reset()
		if g.lab == nil {
			lab, err := newLab(crystals)
			if err != nil {
				g.inspecting = true
				g.previewErr = err
				return
			}
			g.lab = lab
		}
		g.showLab = true
	})).Gap(6)).Gap(8)
}
func (g *catchGame) loopStarted() bool { return g.gem.Local.Y > 0 || g.caught+g.missed > 0 }

func (g *catchGame) draw2D(p *ui.Painter, r ui.Rect) {
	unit := min((r.W-12)/3, (r.H-35)/4.2)
	if unit <= 0 {
		return
	}
	x, y := r.X+(r.W-3*unit)/2, r.Y+30
	for i := range 3 {
		p.Fill(ui.Rect{X: x + float64(i)*unit, Y: y, W: .94 * unit, H: 4.1 * unit}, color.NRGBA{26, 56, 78, 125}, 6)
	}
	g.root.Walk(game.Point{}, game.Point.Add, func(n *game.Node[game.Point], pos game.Point) {
		switch n {
		case g.player:
			box := g.paddle()
			p.Fill(ui.Rect{X: x + box.Min.X*unit, Y: y + pos.Y*unit, W: box.Size.X * unit, H: .22 * unit}, mint, 4)
		case g.gem:
			cx, cy := x+(pos.X+.42)*unit, y+(pos.Y+.18)*unit
			sz := .18 * unit
			for row := 0; row < int(2*sz)+1; row++ {
				dy := float64(row) - sz
				half := max(0, sz-math.Abs(dy))
				p.Fill(ui.Rect{X: cx - half, Y: cy + dy, W: 2 * half, H: 1}, gold, 0)
				p.Fill(ui.Rect{X: cx, Y: cy + dy, W: half, H: 1}, color.NRGBA{253, 230, 158, 255}, 0)
			}
		}
	})
}

func cubeMesh() *scene3d.Mesh {
	v := []scene3d.Vec3{{X: -1, Y: -1, Z: -1}, {X: 1, Y: -1, Z: -1}, {X: 1, Y: 1, Z: -1}, {X: -1, Y: 1, Z: -1}, {X: -1, Y: -1, Z: 1}, {X: 1, Y: -1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: -1, Y: 1, Z: 1}}
	var faces []scene3d.Face
	for side, q := range [][4]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 4, 7, 3}, {1, 2, 6, 5}, {3, 7, 6, 2}, {0, 1, 5, 4}} {
		shade := uint8(145 + side*20)
		for _, ids := range [][3]int{{q[0], q[1], q[2]}, {q[0], q[2], q[3]}} {
			faces = append(faces, scene3d.Face{Vertices: ids, Color: color.NRGBA{shade, shade, shade, 255}})
		}
	}
	m, err := scene3d.NewMesh(v, faces)
	if err != nil {
		panic(err)
	}
	return m
}

func (g *catchGame) draw3D(p *ui.Painter, r ui.Rect) {
	if r.W < 1 || r.H < 1 {
		return
	}
	if g.model == nil {
		g.model = cubeMesh()
	}
	g.triangles = g.triangles[:0]
	add := func(pos, size scene3d.Vec3, yaw float64, c color.NRGBA) {
		t := scene3d.RotationY(yaw)
		t.Origin = pos
		scale := scene3d.Identity()
		scale.X.X, scale.Y.Y, scale.Z.Z = size.X, size.Y, size.Z
		start := len(g.triangles)
		g.triangles = g.model.AppendTo(g.triangles, t.Compose(scale))
		for i := start; i < len(g.triangles); i++ {
			f := &g.triangles[i]
			shade := uint16(f.Color.R)
			f.Color = color.NRGBA{uint8(uint16(c.R) * shade / 255), uint8(uint16(c.G) * shade / 255), uint8(uint16(c.B) * shade / 255), 255}
		}
	}
	for i := range 3 {
		add(scene3d.Vec3{X: float64(i) - 1, Y: -.18}, scene3d.Vec3{X: .47, Y: .1, Z: 2.1}, 0, laneColor)
	}
	g.root.Walk(game.Point{}, game.Point.Add, func(n *game.Node[game.Point], pos game.Point) {
		switch n {
		case g.player:
			box := g.paddle()
			add(scene3d.Vec3{X: box.Min.X + box.Size.X/2 - 1.425, Y: .04, Z: pos.Y - 2 + .11}, scene3d.Vec3{X: box.Size.X / 2, Y: .12, Z: .11}, 0, mint)
		case g.gem:
			add(scene3d.Vec3{X: pos.X - 1, Y: .19, Z: pos.Y - 2 + .18}, scene3d.Vec3{X: .18, Y: .18, Z: .18}, g.rotation, gold)
		}
	})
	cam := scene3d.DefaultCamera()
	cam.FOV = .77
	cam.Position = scene3d.Vec3{X: 2, Y: 4.2, Z: 4.7}
	scale := min(1, 640/r.W, 320/r.H)
	img, _, err := g.renderer.Render(scene3d.Scene{Triangles: g.triangles, Background: color.NRGBA{}}, cam, max(1, int(r.W*scale)), max(1, int(r.H*scale)))
	if err == nil {
		p.Image(r, img, 8)
	}
}
