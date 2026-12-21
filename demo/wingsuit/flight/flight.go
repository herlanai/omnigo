// Package flight implements Sky Pass, an arcade wingsuit run in a fictional
// mountain valley. The flight model is for gameplay only.
package flight

import (
	"math"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

const (
	ID     = "game/wingsuit"
	Title  = "Sky Pass"
	length = 2520.
	deploy = 2300.
	arch   = 355.
	radius = 17.
)

type gate struct{ d, x, y float64 }

var course = [...]gate{
	{210, 0, 0}, {arch, 0, 0}, {647, 22, 2}, {905, -18, -11},
	{1205, 0, 13}, {1500, 23, -8}, {1810, -21, 6}, {2130, 9, 0},
}

type phase int

const (
	ready phase = iota
	flying
	paused
	crashed
	landed
)

type controls struct {
	left, right, dive, climb, drag bool
	startX, startY, steer, pitch   float64
}
type pilot struct {
	phase phase
	controls
	d, x, y, bank, diveAngle, forward, speed, elapsed float64
	dx, dy                                            float64
	next, hits, points, streak                        int
	rings                                             [len(course)]int
	feedback                                          string
	until                                             float64
	reason                                            string
	assist, first                                     bool
}
type Game struct {
	pilot
	clock game.Loop
	landscape
	audio sound
	best  int
}

func New() *Game {
	g := &Game{}
	g.assist = true
	g.reset()
	g.build()
	g.indexTerrain()
	return g
}
func (g *Game) reset() {
	g.pilot = pilot{assist: g.assist, first: g.first, forward: 49}
	g.clock.Reset()
	g.audio.stop()
}
func (g *Game) Close() {
	g.audio.close()
	if g.gpu != nil {
		g.gpu.Close()
		g.gpu = nil
	}
}
func (g *Game) pause() {
	if g.phase == flying {
		g.phase = paused
		g.controls = controls{}
		g.clock.Reset()
		g.audio.stop()
	}
}
func (g *Game) toggle() {
	if g.phase == flying {
		g.pause()
		return
	}
	if g.phase == landed || g.phase == crashed {
		g.reset()
	}
	g.phase = flying
	g.clock.Reset()
	g.audio.start()
}

func clamp(x, low, high float64) float64 { return min(high, max(low, x)) }
func smooth(t float64) float64           { t = clamp(t, 0, 1); return t * t * (3 - 2*t) }
func center(d float64) float64 {
	a := (d - arch) * .0055
	return smooth((d-arch)/250) * smooth((deploy-d)/300) * (64*math.Sin(a) + 19*math.Sin(1.63*a))
}
func altitude(d float64) float64 {
	if d > deploy {
		return 1.05 + 68.95*(length-d)/(length-deploy)
	}
	return 70 + (deploy-d)*.244
}
func (p *pilot) pos() s.Vec3        { return v(center(p.d)+p.x, altitude(p.d)+p.y, -p.d) }
func (p *pilot) chute() float64     { return smooth((p.d - deploy) / 44) }
func (p *pilot) fail(reason string) { p.phase = crashed; p.reason = reason; p.controls = controls{} }
func flag(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// Fixed-step steering uses damped lateral and vertical velocities relative
// to the course. Steering authority fades as the canopy takes the load.
func (p *pilot) step(seconds float64) {
	if p.phase != flying {
		return
	}
	old := p.pos()
	p.elapsed += seconds
	turn := clamp(flag(p.right)-flag(p.left)+p.steer, -1, 1)
	pitch := clamp(flag(p.dive)-flag(p.climb)+p.pitch, -1, 1)
	if p.d >= deploy {
		turn, pitch = 0, 0
	}
	ease := 1 - math.Exp(-seconds*5.6)
	p.bank += (turn - p.bank) * ease
	p.diveAngle += (pitch - p.diveAngle) * ease
	correction := 0.
	if p.assist {
		correction = 1.15
	}
	if p.d >= deploy {
		correction = 1.8
	}
	// Countersteer is stronger when the stick is released.
	p.dx += ((32*p.bank - clamp(p.x*correction*(1-.68*math.Abs(turn)), -28, 28)) - p.dx) * ease
	p.dy += ((-23*p.diveAngle - clamp(p.y*correction*(1-.68*math.Abs(pitch)), -24, 24)) - p.dy) * ease
	p.x += p.dx * seconds
	p.y += p.dy * seconds
	p.forward += (54 + 13*p.diveAngle - p.forward) * (1 - math.Exp(-1.5*seconds))
	p.d = min(length, p.d+seconds*(p.forward*(1-p.chute())+14*p.chute()))
	if p.d >= deploy {
		// Keep off-course approaches above the landing field while the chute opens.
		p.y = max(p.y, -.65*(altitude(p.d)-1))
	}
	pos := p.pos()
	travel := pos.Sub(old)
	p.speed = math.Sqrt(travel.Dot(travel)) / seconds
	if p.d < deploy && (math.Abs(p.x) > 105 || math.Abs(p.y) > 105) {
		p.fail("偏离航线")
		return
	}
	if math.Abs(p.d-arch) <= 30 && !opening(p.x, pos.Y-altitude(arch)) {
		p.fail("撞上山门")
		return
	}
	if p.d < deploy && pos.Y <= ground(p.x, p.d)+1 {
		p.fail("触碰山壁")
		return
	}
	if p.next < len(course) && p.d >= course[p.next].d {
		target := course[p.next]
		dist := math.Hypot(p.x-target.x, p.y-target.y)
		reward := 0
		p.feedback = "错过光环"
		if dist <= radius {
			p.streak++
			p.hits++
			reward = 100 + 25*(p.streak-1)
			p.feedback = "穿环"
			if dist < radius*.38 {
				reward += 75
				p.feedback = "精准穿环"
			}
		} else {
			p.streak = 0
		}
		p.rings[p.next] = reward
		p.points += reward
		p.next++
		p.until = p.elapsed + 1.25
	}
	if p.d == length {
		p.phase = landed
		p.speed = 0
		p.points += 300
		p.controls = controls{}
	}
}

func (g *Game) tick(dt time.Duration) {
	old, next := g.phase, g.next
	g.step(dt.Seconds())
	if g.phase != old {
		g.audio.stop()
		if g.phase == landed {
			g.best = max(g.best, g.points)
			g.audio.chime(true)
		}
	} else if g.next != next && g.rings[next] > 0 {
		g.audio.chime(false)
	}
}

func (g *Game) Key(e ui.KeyEvent) bool {
	if !e.Up && (e.Command || e.Ctrl || e.Alt) {
		return false
	}
	down := !e.Up
	switch strings.ToLower(e.Key) {
	case "space", " ", "enter", "r", "v", "h", "m", "escape":
		if !down || e.Repeat {
			return true
		}
		switch strings.ToLower(e.Key) {
		case "space", " ", "enter":
			g.toggle()
		case "r":
			g.reset()
		case "escape":
			g.pause()
		case "v":
			g.first = !g.first
		case "h":
			g.assist = !g.assist
		case "m":
			g.audio.toggle(g.phase == flying)
		}
	case "left":
		g.left = down && g.phase == flying
	case "right":
		g.right = down && g.phase == flying
	case "up":
		g.dive = down && g.phase == flying
	case "down":
		g.climb = down && g.phase == flying
	default:
		return false
	}
	return true
}

func (g *Game) pointer(ev ui.PointerEvent, r ui.Rect) {
	switch ev.Kind {
	case "down":
		if g.phase != flying {
			g.toggle()
		}
		g.drag = true
		g.startX, g.startY = ev.X, ev.Y
	case "move":
		if g.drag {
			g.steer = clamp((ev.X-g.startX)/85, -1, 1)
			g.pitch = clamp((ev.Y-g.startY)/70, -1, 1)
		}
	case "up", "cancel":
		g.drag = false
		g.steer, g.pitch = 0, 0
	}
}
func (g *Game) View() *ui.Element {
	return ui.Canvas("stage", "翼装飞行，空格起飞或暂停，方向键控制", g.paint).Grow(1).Animate(g.phase == flying).OnKey(g.Key).OnPointer(g.pointer).OnTextInput(g.text)
}

// The native macOS host delivers unmodified letters as committed text.
// Space also emits text, so only the four letter shortcuts belong here.
func (g *Game) text(s string) {
	switch strings.ToLower(s) {
	case "r", "v", "m", "h":
		g.Key(ui.KeyEvent{Key: s})
	}
}
