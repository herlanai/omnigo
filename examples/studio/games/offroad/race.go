// Package offroad implements a single timed mountain driving stage for Studio.
package offroad

import (
	"fmt"
	gamegpu "github.com/herlanai/omnigo/omniui/plugins/game/gpu"
	"image/color"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

const (
	ID        = "game/offroad"
	finish    = 960
	roadWidth = 4.2 // Half-width in metres.
)

var gates = [...]float64{42, 172, 300, 446, 582, 715, 840, finish}

type controls struct {
	throttle, brake, left, right, dragging bool
	steer                                  float64
}

type Race struct {
	gpu *gamegpu.Stream
	controls
	x, distance, speed, heading, wheelAngle float64
	elapsed                                 time.Duration
	passed, missed                          int
	running                                 bool
	clock                                   game.Loop
	renderer                                scene3d.Renderer
	world                                   landscape
}

func New() *Race {
	return &Race{heading: slope(0)}
}

func route(d float64) float64 {
	return 13*math.Sin(d/43) - 6*math.Sin(d/23) + 4*math.Sin(d/63)
}

func slope(d float64) float64 {
	return math.Atan((route(d+1) - route(d-1)) / 2)
}

func stream(d float64) bool {
	return math.Abs(d-222) < 7 || math.Abs(d-618) < 9
}

func elevation(d float64) float64 {
	return 2.6*math.Cos(d/30) + 1.4*math.Cos(d/17) + .13*math.Cos(d/3.8)
}

func ground(x, d float64) float64 {
	offset := math.Abs(x - route(d))
	bank := max(0, offset-roadWidth)
	return elevation(d) + bank*(.19+.13*math.Sin(d/9+x/7)) + .045*math.Sin(2*x+d)
}

func (g *Race) pause() {
	g.running = false
	g.controls = controls{}
	g.clock.Reset()
}

// Key receives both edges from the native window, including simultaneous arrows.
func (g *Race) Key(e ui.KeyEvent) bool {
	if !e.Up && (e.Command || e.Ctrl || e.Alt) {
		return false
	}
	switch e.Key {
	case "Enter":
		if !e.Up && !e.Repeat {
			*g = Race{heading: slope(0), gpu: g.gpu, world: g.world, renderer: g.renderer}
		}
	case "Space":
		if !e.Up && !e.Repeat && g.distance < finish {
			if g.running {
				g.pause()
			} else {
				g.running = true
			}
		}
	case "Up", "Down", "Left", "Right":
		if g.distance >= finish || !g.running && (e.Up || e.Repeat || e.Key != "Up") {
			return true
		}
		g.running = true
		switch e.Key {
		case "Up":
			g.throttle = !e.Up
		case "Down":
			g.brake = !e.Up
		case "Left":
			g.left = !e.Up
		case "Right":
			g.right = !e.Up
		}
	default:
		return false
	}
	return true
}

func (g *Race) pointer(e ui.PointerEvent, r ui.Rect) {
	if g.distance >= finish {
		return
	}
	switch e.Kind {
	case "down":
		g.running, g.dragging = true, true
	case "up", "cancel":
		g.dragging, g.steer = false, 0
	}
	if g.dragging {
		g.steer = max(-1, min(1, (e.X-r.X-r.W/2)/(r.W*.32)))
	}
}

func (g *Race) step(dt time.Duration) {
	if !g.running {
		return
	}
	g.elapsed += dt
	seconds := dt.Seconds()
	steer := g.steer
	if g.left {
		steer--
	}
	if g.right {
		steer++
	}
	off := math.Abs(g.x-route(g.distance)) > roadWidth
	drag := .011
	grip := 1.
	if off {
		drag, grip = .085, .65
	}
	if stream(g.distance) {
		drag, grip = .13, .52
	}
	accel := -1.6 - drag*g.speed*g.speed - 6*(elevation(g.distance+1)-elevation(g.distance))
	if g.throttle || g.dragging {
		accel += 10
	}
	if g.brake {
		accel -= 19
	}
	g.speed = max(0, min(31, g.speed+accel*seconds))
	// Ease towards the steering angle, reducing response on loose ground.
	target := .83 * max(-1, min(1, steer))
	g.heading += (target - g.heading) * min(1, seconds*grip*min(4, g.speed))
	travel := g.speed * seconds
	g.wheelAngle += travel / .5
	g.distance = min(finish, g.distance+travel*math.Cos(g.heading))
	g.x += travel * math.Sin(g.heading)
	center := route(g.distance)
	g.x = center + max(-7, min(7, g.x-center))
	if g.distance >= gates[g.passed] {
		if math.Abs(g.x-center) > roadWidth {
			g.missed++
		}
		g.passed++
	}
	if g.distance >= finish {
		g.pause()
	}
}

func (g *Race) View() *ui.Element {
	return ui.Canvas("stage", "山谷越野赛道", g.paint).Grow(1).Animate(g.running).OnKey(g.Key).OnPointer(g.pointer)
}

func (g *Race) paint(p *ui.Painter, r ui.Rect) {
	if r.W < 1 || r.H < 1 {
		return
	}
	if g.running && !p.Focused() {
		g.pause()
	}
	if _, err := g.clock.Advance(p.Now(), !g.running, g.step); err != nil {
		g.pause()
	}

	scale := min(1, 1120/r.W, 760/r.H)
	if g.gpu != nil {
		// Match Retina backing pixels at the default Studio window size.
		scale = min(2, 2304/r.W, 1536/r.H)
	}
	frame, err := g.render(max(1, int(r.W*scale)), max(1, int(r.H*scale)))
	if err != nil {
		p.Text(r.X+12, r.Y+24, err.Error(), p.Theme().Text)
		return
	}
	p.Image(r, frame, 0)
	g.hud(p, r)
}

func (g *Race) hud(p *ui.Painter, r ui.Rect) {
	white, gold := rgb(0xfffdf4), rgb(0xffcb56)
	bg := color.NRGBA{R: 12, G: 32, B: 38, A: 215}
	x, y := r.X+20, r.Y+20
	right, bottom := r.X+r.W-20, r.Y+r.H-20
	bold := ui.TextSpan{Bold: true}
	p.Fill(ui.Rect{X: x, Y: y, W: 164, H: 58}, bg, 12)
	p.StyledText(x+14, y+23, "PINE PASS", bold, 17, white)
	p.Text(x+14, y+44, fmt.Sprintf("旗门  %d / %d    +%d 秒", g.passed-g.missed, len(gates), g.missed*5), gold)
	t := (g.elapsed + time.Duration(g.missed)*5*time.Second).Milliseconds()
	p.Fill(ui.Rect{X: right - 139, Y: y, W: 139, H: 58}, bg, 12)
	p.MonospaceText(right-125, y+25, fmt.Sprintf("%02d:%02d.%02d", t/60000, t/1000%60, t/10%100), "", true, 21, white)
	p.Text(right-123, y+45, fmt.Sprintf("%03d / %d m", int(g.distance), finish), white)
	if r.W > 480 {
		start, end := x+184, right-159
		p.Line(start, y+27, end, y+27, 5, bg)
		at := func(d float64) float64 { return start + (end-start)*d/finish }
		p.Line(start, y+27, at(g.distance), y+27, 5, gold)
		for _, d := range gates {
			p.Fill(ui.Rect{X: at(d) - 3, Y: y + 24, W: 6, H: 6}, white, 3)
		}
		p.Fill(ui.Rect{X: at(g.distance) - 5, Y: y + 22, W: 10, H: 10}, gold, 5)
	}
	surface := "砂石路"
	if math.Abs(g.x-route(g.distance)) > roadWidth {
		surface = "草坡"
	}
	if stream(g.distance) {
		surface = "涉水"
	}
	p.Fill(ui.Rect{X: x, Y: bottom - 79, W: 137, H: 79}, bg, 12)
	p.MonospaceText(x+12, bottom-34, fmt.Sprintf("%03d", int(g.speed*3.6)), "", true, 39, white)
	p.StyledText(x+91, bottom-35, "km/h", bold, 13, white)
	p.Text(x+15, bottom-13, surface, gold)
	if !g.running && r.W >= 480 {
		message := "按 ↑ 出发，或按住画面左右拖动"
		if g.distance >= finish {
			message = fmt.Sprintf("完赛  ·  漏过 %d 道旗门  ·  回车重赛", g.missed)
		} else if g.elapsed > 0 {
			message = "已暂停  ·  按空格继续"
		}
		p.Fill(ui.Rect{X: right - 246, Y: bottom - 53, W: 246, H: 42}, bg, 21)
		p.Text(right-228, bottom-27, message, white)
	}
}
