package demos

import (
	"embed"
	"image"
	"image/color"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"github.com/herlanai/omnigo/omniui/plugins/game/audio"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"github.com/herlanai/omnigo/omniui/plugins/game/scene3d/gltf"
	"github.com/herlanai/omnigo/omniui/plugins/game/ui"
)

type gameLab struct {
	json        *ui.TextBuffer
	tab         string
	assets      game.Assets[*s.Mesh]
	editor      gameui.SceneEditor
	tiles       gameui.MapEditor
	inventory   gameui.Inventory
	physics     s.Physics
	controller  s.CharacterController
	animation   s.Animator
	machine     *s.StateMachine
	route       []s.Vec3
	skin        s.Skinner
	weights     []s.Influence
	hero        *s.Mesh
	ring        *s.Mesh
	fixed       int
	supersample bool
	renderer    s.WorldRenderer
	loop        game.Loop
	stick       gameui.Stick
	profiler    game.Profiler
	particles   game.Particles
	trail       *game.Trail
	jump        bool
	mixer       gameaudio.Mixer
	output      gameaudio.Output
	sound       []float32
	music       []float32
	track       gameaudio.Voice
	tiles3D     [3]*s.Mesh
	message     string
}

func newLab(files embed.FS) (*gameLab, error) {
	l := &gameLab{json: ui.NewTextBuffer(""), tab: "Scene", trail: game.NewTrail(18)}
	l.assets = game.Assets[*s.Mesh]{FS: files, Load: gltf.Load}
	mesh, err := l.assets.Get("crystals.gltf")
	if err != nil {
		return nil, err
	}
	floor, err := s.Terrain(2, 2, 24, make([]float64, 4), color.NRGBA{16, 31, 55, 255})
	if err != nil {
		return nil, err
	}
	sky := color.NRGBA{72, 83, 145, 255}
	world := &s.World{Background: sky, Sun: &s.Light{Toward: s.Vec3{X: 3, Y: 5, Z: 2}, Ambient: .54, Diffuse: .7},
		Fog: &s.Fog{Near: 7, Far: 15, Color: sky}, Bloom: .7, Shadow: &s.Shadow{GroundY: .01, Color: color.NRGBA{13, 28, 52, 255}}}
	bounds, _ := mesh.Bounds()
	for _, x := range []float64{-2, 2} {
		tr := s.Identity()
		tr.Origin = s.Vec3{X: x, Y: 1}
		world.Objects = append(world.Objects, s.Object{Mesh: mesh, Transform: tr, CastShadow: true})
		l.editor.Bounds = append(l.editor.Bounds, bounds)
	}
	world.Objects = append(world.Objects, s.Object{Mesh: floor, Transform: s.Identity()})
	if err := grove(world); err != nil {
		return nil, err
	}
	l.fixed = len(world.Objects)
	l.ring, err = s.Torus(.47, .035, 24, 6, gold)
	if err != nil {
		return nil, err
	}
	l.editor.World = world
	l.editor.Camera = s.DefaultCamera()
	l.editor.Camera.Position = s.Vec3{Y: 4, Z: 6}
	l.editor.Camera.Target.Y = .6
	l.editor.Selected = 0
	l.physics = s.Physics{Gravity: s.Vec3{Y: -15}, Bodies: []s.RigidBody{
		{Collider: s.Collider{Half: s.Vec3{X: 20, Y: .5, Z: 20}}, Position: s.Vec3{Y: -.5}},
		{Collider: s.Collider{Half: s.Vec3{X: .32, Y: .4, Z: .32}}, Position: s.Vec3{Y: .4, Z: 1}, InverseMass: 1},
		{}, {},
	}}
	l.controller = s.CharacterController{Speed: 3, JumpSpeed: 6}
	l.hero = cubeMesh()
	l.weights = make([]s.Influence, l.hero.VertexCount())
	for i := range l.weights {
		l.weights[i].Weight[0] = 1
		if i%4 >= 2 {
			l.weights[i].Joint[0] = 1
		}
	}
	motion := func(angle float64) s.Motion {
		pose := func(a float64) []s.JointPose {
			return []s.JointPose{{}, {Rotation: [4]float64{0, 0, math.Sin(a / 2), math.Cos(a / 2)}}}
		}
		return s.Motion{Loop: true, Keys: []s.Keyframe{{At: 0, Pose: pose(-angle)}, {At: 220 * time.Millisecond, Pose: pose(angle)}, {At: 440 * time.Millisecond, Pose: pose(-angle)}}}
	}
	l.animation = s.Animator{Bones: []s.Bone{{Parent: -1, InverseBind: s.Identity()}, {Parent: 0, InverseBind: s.Identity()}}, States: map[string]s.Motion{"Idle": motion(.03), "Move": motion(.32)}}
	l.machine, err = s.NewStateMachine(&l.animation, "Idle", []s.Transition{
		{From: "Idle", Event: "walk", To: "Move", Fade: 120 * time.Millisecond},
		{From: "Move", Event: "rest", To: "Idle", Fade: 160 * time.Millisecond},
	})
	if err != nil {
		return nil, err
	}
	l.particles = game.Particles{Limit: 128, Gravity: game.Point{Y: 130}}
	l.inventory.Bag = []gameui.Item{{Name: "Sunstone", Slot: "Charm", Count: 1}, {Name: "Moonstone", Slot: "Charm", Count: 1}}
	atlas := image.NewNRGBA(image.Rect(0, 0, 48, 16))
	for i, c := range []color.NRGBA{{27, 73, 91, 255}, {54, 153, 153, 255}, {235, 168, 76, 255}} {
		l.tiles3D[i], err = s.Terrain(2, 2, .72, make([]float64, 4), c)
		if err != nil {
			return nil, err
		}
		for y := range 16 {
			for x := range 16 {
				atlas.SetNRGBA(16*i+x, y, c)
			}
		}
	}
	l.tiles.Sheet = game.SpriteSheet{Atlas: atlas, Cell: image.Pt(16, 16)}
	l.tiles.Map, err = game.NewTileMap(16, 8)
	if err != nil {
		return nil, err
	}
	for i := range l.tiles.Map.Tiles {
		x, y := i%16, i/16
		l.tiles.Map.Tiles[i] = 0
		if y == 3 || y == 4 || x == 7 || x == 8 {
			l.tiles.Map.Tiles[i] = 1
		}
		if (x == 5 || x == 10) && (y == 3 || y == 4) {
			l.tiles.Map.Tiles[i] = 2
		}
	}
	l.tiles.Brush = 1
	l.rebuild()
	l.music = make([]float32, gameaudio.SampleRate*4)
	for i := range l.music {
		t := float64(i) / gameaudio.SampleRate
		note := []float64{220, 330, 392, 294, 330, 440, 392, 330}[int(t*2)]
		beat := math.Mod(t, .5)
		l.music[i] = float32(.035 * math.Sin(2*math.Pi*note*t) * math.Sin(math.Pi*2*beat) * math.Exp(-3*beat))
	}
	l.sound = make([]float32, 7200)
	for i := range l.sound {
		t := float64(i) / gameaudio.SampleRate
		l.sound[i] = float32(.12 * math.Sin(2*math.Pi*(360+850*t)*t) * math.Exp(-24*t))
	}
	return l, nil
}

// Non-interactive scenery stays outside the navigable rectangle. Instances
// reuse three low-poly meshes across both editing and play.
func grove(w *s.World) error {
	trunk, err := s.Cylinder(.14, .72, 6, color.NRGBA{69, 69, 99, 255})
	if err != nil {
		return err
	}
	lower, err := s.Cone(.85, 1.95, 7, color.NRGBA{31, 79, 113, 255})
	if err != nil {
		return err
	}
	upper, err := s.Cone(.64, 1.75, 7, color.NRGBA{46, 125, 145, 255})
	if err != nil {
		return err
	}
	tree := func(x, z, scale float64) {
		tr := s.RotationY(x)
		tr.X, tr.Y, tr.Z = tr.X.Scale(scale), tr.Y.Scale(scale), tr.Z.Scale(scale)
		add := func(mesh *s.Mesh, y float64) {
			tr.Origin = s.Vec3{X: x, Y: y * scale, Z: z}
			w.Objects = append(w.Objects, s.Object{Mesh: mesh, Transform: tr, CastShadow: true})
		}
		add(trunk, .36)
		add(lower, 1.47)
		add(upper, 2.18)
	}
	for i := -11; i <= 11; i++ {
		x := float64(i)
		tree(1.22*x, -4.5-.9*math.Cos(x*2), .88+.34*math.Sin(x*4+1))
	}
	for _, side := range []float64{-1, 1} {
		for i := range 5 {
			tree(side*(6.55+.5*math.Sin(float64(i))), float64(i)*1.27-2.5, .84+.27*math.Cos(float64(i)*2+side))
		}
	}
	return nil
}

func (l *gameLab) rebuild() {
	w := l.editor.World
	w.Objects = w.Objects[:l.fixed]
	l.tiles.Map.Visit(image.Rect(0, 0, 16, 8), func(x, y, t int) {
		tr := s.Identity()
		tr.Origin = s.Vec3{X: (float64(x) - 7.5) * .75, Y: .01, Z: (float64(y) - 3.5) * .75}
		w.Objects = append(w.Objects, s.Object{Mesh: l.tiles3D[t], Transform: tr})
	})
}
func (l *gameLab) quiet() {
	if l.output != nil {
		if err := l.output.Close(); err != nil {
			l.message = err.Error()
		}
		l.output = nil
		l.mixer.Stop(l.track)
	}
}
func (l *gameLab) navigate(goal s.Vec3) {
	l.route = nil
	// Rebuild from the edited obstacles only when a new target is chosen.
	floor, err := s.Terrain(33, 25, .25, make([]float64, 33*25), color.NRGBA{})
	if err != nil {
		l.message = err.Error()
		return
	}
	var obstacles []s.Bounds
	for i, b := range l.editor.Bounds {
		obstacles = append(obstacles, b.Transformed(l.editor.World.Objects[i].Transform))
	}
	nav, err := s.NewNavMesh(floor, func(a, b, c s.Vec3) bool {
		for _, box := range obstacles {
			if min(a.X, b.X, c.X) < box.Max.X+.32 && max(a.X, b.X, c.X) > box.Min.X-.32 &&
				min(a.Z, b.Z, c.Z) < box.Max.Z+.32 && max(a.Z, b.Z, c.Z) > box.Min.Z-.32 {
				return false
			}
		}
		return true
	})
	if err != nil {
		l.message = err.Error()
		return
	}
	start := l.physics.Bodies[1].Position
	start.Y = 0
	l.route = nav.Path(start, goal, .36)
	l.message = ""
	if len(l.route) == 0 {
		l.message = "No route to that point"
	}
}
func (l *gameLab) tick(dt time.Duration) error {
	b := &l.physics.Bodies[1]
	move := l.stick.Value()
	if move != (game.Point{}) {
		l.route = nil
	}
	for len(l.route) > 0 {
		d := l.route[0].Sub(b.Position)
		dist := math.Hypot(d.X, d.Z)
		if dist < .025 {
			l.route = l.route[1:]
			continue
		}
		scale := 1 / max(dist, l.controller.Speed*dt.Seconds())
		move = game.Point{X: d.X * scale, Y: d.Z * scale}
		break
	}
	event := "rest"
	if move != (game.Point{}) {
		event = "walk"
	}
	if _, err := l.machine.Send(event); err != nil {
		return err
	}
	for i, bounds := range l.editor.Bounds {
		a := bounds.Transformed(l.editor.World.Objects[i].Transform)
		l.physics.Bodies[i+2] = s.RigidBody{Position: a.Min.Add(a.Max).Scale(.5), Collider: s.Collider{Half: a.Max.Sub(a.Min).Scale(.5)}}
	}
	if l.jump && b.Grounded {
		if l.output != nil {
			if _, err := l.mixer.Play(gameaudio.Sound{Samples: l.sound, Gain: 1, Spatial: true, Position: b.Position}); err != nil {
				return err
			}
		}
		for i := -5; i <= 5; i++ {
			l.particles.Emit(game.Particle{Velocity: game.Point{X: float64(i) * 10, Y: -45}, Life: time.Second / 2, Radius: 2, Color: gold})
		}
	}
	l.controller.Drive(b, move.X, move.Y, l.jump)
	l.jump = false
	if err := l.physics.Step(dt); err != nil {
		return err
	}
	b.Position.X = max(-4, min(4, b.Position.X))
	b.Position.Z = max(-3, min(3, b.Position.Z))
	_, err := l.machine.Advance(dt)
	l.particles.Step(dt)
	return err
}
func (l *gameLab) draw(p *ui.Painter, r ui.Rect) {
	start := time.Now()
	var failure error
	_, err := l.loop.Advance(p.Now(), false, func(dt time.Duration) {
		if failure == nil {
			failure = l.tick(dt)
		}
	})
	if err != nil {
		l.loop.Reset()
		l.message = err.Error()
		return
	}
	if failure != nil {
		l.message = failure.Error()
		return
	}
	palette, err := l.machine.Advance(0)
	if err != nil {
		l.message = err.Error()
		return
	}
	m, err := l.skin.Deform(l.hero, l.weights, palette)
	if err != nil {
		l.message = err.Error()
		return
	}
	world := *l.editor.World
	tr := s.Identity()
	tr.X.X = .32
	tr.Y.Y = .4
	tr.Z.Z = .32
	tr.Origin = l.physics.Bodies[1].Position
	world.Objects = append(world.Objects, s.Object{Mesh: m, Transform: tr, CastShadow: true})
	marker := s.Identity()
	marker.Origin = tr.Origin
	marker.Origin.Y = .05
	world.Objects = append(world.Objects, s.Object{Mesh: l.ring, Transform: marker})
	camera := l.editor.Camera
	w, h := max(1, min(1024, int(r.W))), max(1, min(1024, int(r.H)))
	submit := time.Now()
	render := l.renderer.Render
	if l.supersample {
		render = l.renderer.RenderSupersampled
	}
	frame, stats, err := render(world, camera, w, h)
	if err != nil {
		l.message = err.Error()
		return
	}
	p.Image(r, frame, 6)
	for _, point := range l.route {
		if pt, ok := camera.Project(point, w, h); ok {
			p.Fill(ui.Rect{X: r.X + pt.X*r.W/float64(w) - 2, Y: r.Y + pt.Y*r.H/float64(h) - 2, W: 4, H: 4}, mint, 2)
		}
	}
	if pt, ok := camera.Project(tr.Origin, w, h); ok {
		pos := game.Point{X: pt.X * r.W / float64(w), Y: pt.Y * r.H / float64(h)}
		l.trail.Push(pos)
		gameui.DrawEffects(p, game.Point{X: r.X, Y: r.Y}, nil, l.trail, mint)
		gameui.DrawEffects(p, game.Point{X: r.X + pos.X, Y: r.Y + pos.Y}, &l.particles, nil, gold)
	}
	end := time.Now()
	l.profiler.Record(game.Sample{Frame: end.Sub(start), Update: submit.Sub(start), Render: end.Sub(submit), Triangles: stats.InputTriangles})
}
func (l *gameLab) view(back func()) *ui.Element {
	var buttons []*ui.Element
	if back != nil {
		buttons = append(buttons, ui.Button("lab/back", "Back", back))
	}
	for _, name := range []string{"Scene", "Tiles", "Play", "Gear", "Data"} {
		buttons = append(buttons, ui.Button("lab/"+name, name, func() {
			l.quiet()
			if l.tab == "Tiles" {
				l.rebuild()
			}
			l.message = ""
			l.tab = name
			l.loop.Reset()
			l.jump = false
			l.route = nil
		}).Disabled(l.tab == name))
	}
	var body *ui.Element
	switch l.tab {
	case "Tiles":
		body = l.tiles.View("lab/map")
	case "Data":
		level := gameui.Level{Scene: &l.editor, Tiles: &l.tiles}
		body = ui.Column("lab/data",
			ui.Text("lab/iohelp", "Export the current layout, or paste a saved level and import it.").Wrap(true),
			ui.Textarea("lab/json", "Level JSON", l.json).Height(150),
			ui.Row("lab/io", ui.Button("lab/export", "Export JSON", func() {
				data, err := level.Encode()
				if err != nil {
					l.message = err.Error()
					return
				}
				l.json.Set(string(data))
				l.message = "Layout ready to copy"
			}), ui.Button("lab/import", "Import JSON", func() {
				if err := level.Restore([]byte(l.json.String())); err != nil {
					l.message = err.Error()
					return
				}
				l.rebuild()
				l.message = "Layout restored"
			})).Gap(8)).Gap(8)
	case "Gear":
		body = ui.Column("lab/gear", gameui.HealthBar("lab/hp", 86, 100), l.inventory.EquipmentBar("lab/equip", []string{"Charm"}), l.inventory.Backpack("lab/bag"), gameui.AssetList("lab/assets", &l.assets, func(string) { l.tab = "Scene" })).Gap(10)
	case "Play":
		position := l.physics.Bodies[1].Position
		markers := []gameui.Marker{{Position: game.Point{X: position.X, Y: position.Z}, Color: mint}}
		for i := range l.editor.Bounds {
			pos := l.editor.World.Objects[i].Transform.Origin
			markers = append(markers, gameui.Marker{Position: game.Point{X: pos.X, Y: pos.Z}, Color: gold})
		}
		sound := "Enable sound"
		if l.output != nil {
			sound = "Mute"
		}
		body = ui.Column("lab/play",
			ui.Canvas("lab/world", "Crystal garden", l.draw).Height(190).Animate(true).OnPointer(func(e ui.PointerEvent, r ui.Rect) {
				if e.Kind != "up" || !r.Contains(e.X, e.Y) {
					return
				}
				w, h := max(1, min(1024, int(r.W))), max(1, min(1024, int(r.H)))
				ray, ok := l.editor.Camera.ScreenRay((e.X-r.X)*float64(w)/r.W, (e.Y-r.Y)*float64(h)/r.H, w, h)
				if point, hit := ray.AtY(0); ok && hit {
					l.navigate(point)
				}
			}),
			ui.Row("lab/actions", l.stick.View("lab/stick", "Move", nil).Width(78).Height(78),
				gameui.SkillBar("lab/skills", []gameui.Skill{{Name: "Jump"}}, 0, func(int) { l.jump = true }),
				ui.Button("lab/sound", sound, func() {
					if l.output != nil {
						l.quiet()
						return
					}
					if err := l.mixer.Listen(l.editor.Camera); err != nil {
						l.message = err.Error()
						return
					}
					out, err := gameaudio.Open(&l.mixer)
					if err != nil {
						l.message = err.Error()
						return
					}
					l.output = out
					l.track, err = l.mixer.Play(gameaudio.Sound{Samples: l.music, Gain: 1, Loop: true})
					if err != nil {
						l.message = err.Error()
						l.quiet()
						return
					}
					l.message = ""
				}),
				ui.Checkbox("lab/ssaa", "4× SSAA", l.supersample, func(on bool) {
					l.supersample = on
					l.profiler = game.Profiler{}
				}),
				gameui.MiniMap("lab/mini", "Position", game.Box{Min: game.Point{X: -4, Y: -3}, Size: game.Point{X: 8, Y: 6}}, markers).Width(92).Height(70)).Gap(8),
			gameui.Profile("lab/stats", &l.profiler, time.Second/60)).Gap(6)
	default:
		body = ui.Column("lab/scene", ui.Text("lab/help", "Drag a crystal to move it. Rotate the selection, then choose Play.").Wrap(true), l.editor.View("lab/editor")).Gap(6)
	}
	return ui.Column("lab", ui.Row("lab/tabs", buttons...).Gap(5), body, ui.Text("lab/message", l.message).Wrap(true)).Gap(6)
}
