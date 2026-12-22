// Package playground builds the same native example in Studio and Avatar Lab.
package playground

import (
	"fmt"
	"image/color"
	"math/rand/v2"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	"github.com/herlanai/omnigo/omniui/plugins/bloub"
)

const (
	Width     = 1020
	Height    = 664
	MinWidth  = 926
	MinHeight = 470
)

var shapes = [...]string{"Ghost", "Circle", "Pebble", "Squircle", "Capsule", "Triangle", "Hexagon", "Cloud", "Droplet", "Square", "Diamond", "Pentagon", "Jellyfish", "Octopus"}
var expressions = [...]string{"Neutral", "Attentive", "Surprised", "Excited", "Happy", "Laughing", "Angry", "Sad", "Scared", "Wary", "Confused", "Curious", "Proud", "Shy", "Unimpressed", "Sleepy"}
var modes = [...]string{"Idle", "Thinking", "Wink", "Wide", "Notify", "Asleep", "Failed", "Orbit", "Burst"}
var colors = [...]struct {
	name string
	hex  uint32
}{
	{"Violet", 0x8057ed}, {"Blue", 0x4280f5}, {"Teal", 0x20b8b0}, {"Mint", 0x70d2a2}, {"Lime", 0xb8d957}, {"Butter", 0xffcb48},
	{"Orange", 0xff8741}, {"Coral", 0xf05265}, {"Pink", 0xf888bc}, {"Cocoa", 0x97644e}, {"Ink", 0x292741}, {"Cream", 0xffecc8},
}

func rgb(n uint32) color.NRGBA {
	return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}
}

type Lab struct {
	Dark                 bool
	shape                bloub.Shape
	expression           ui.SelectState
	palette              int
	size                 float64
	mode                 bloub.Mode
	follow, paused, loop bool
	flat, plush, mark    bloub.State
	silhouettes          [len(shapes)]bloub.State
	poses                [len(modes)]bloub.State
	scroll               ui.ScrollState
	applied              ui.Theme
}

func New(dark bool) *Lab {
	l := &Lab{Dark: dark}
	l.reset()
	return l
}
func (l *Lab) reset() {
	l.shape, l.palette, l.size = bloub.Ghost, 0, 228
	l.mode, l.follow, l.paused, l.loop = bloub.Idle, true, false, false
	l.expression = ui.SelectState{Value: "Curious"}
	l.flat, l.plush = bloub.State{}, bloub.State{}
}
func (l *Lab) shuffle() {
	l.shape = bloub.Shape((int(l.shape) + 1 + rand.IntN(len(shapes)-1)) % len(shapes))
	l.palette = (l.palette + 1 + rand.IntN(len(colors)-1)) % len(colors)
	l.expression.Value = expressions[rand.IntN(len(expressions))]
	l.mode, l.loop = bloub.Idle, false
}

func (l *Lab) Theme() ui.Theme {
	t := ui.ThemePreset(l.Dark, ui.StyleMaia, ui.AccentViolet, false)
	t.Background, t.Surface, t.Text, t.MutedText = rgb(0xf7f7fa), rgb(0xffffff), rgb(0x242335), rgb(0x666679)
	t.Border, t.Muted, t.Accent, t.Selection = rgb(0xe4e3ec), rgb(0xf4f4f8), rgb(0x6742d7), rgb(0xede9ff)
	if l.Dark {
		t.Background, t.Surface, t.Text, t.MutedText = rgb(0x15151c), rgb(0x20202a), rgb(0xf7f7fc), rgb(0xaaa9bc)
		t.Border, t.Muted, t.Accent, t.Selection = rgb(0x353541), rgb(0x2b2b37), rgb(0xb29bff), rgb(0x393050)
	}
	t.Focus = t.Accent
	return t
}
func (l *Lab) BeforeRender(s *ui.Surface) error {
	t := l.Theme()
	if l.applied == t {
		return nil
	}
	if err := s.SetTheme(t); err != nil {
		return err
	}
	l.applied = t
	return nil
}

func row(id string, children ...*ui.Element) *ui.Element {
	return ui.Row(id, children...).Gap(10).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
}
func caption(id, name, choice string) *ui.Element {
	return row(id, ui.Text(id+"/title", name).FontWeight(600).Grow(1), ui.Text(id+"/value", choice).Muted(true).FontSize(13))
}
func panel(id string, children ...*ui.Element) *ui.Element {
	return ui.Column(id, children...).Gap(12).Padding(18).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, p.Theme().Surface, 18)
		p.Stroke(r, p.Theme().Border, 18, 1)
	})
}

func (l *Lab) config() bloub.Options {
	o := bloub.Options{Size: l.size, Shape: l.shape, Color: rgb(colors[l.palette].hex), Follow: l.follow, Paused: l.paused, Mode: l.mode}
	for i, name := range expressions {
		if l.expression.Value == name {
			o.Expression = bloub.Expression(i)
		}
	}
	if l.loop {
		for i := range modes {
			o.Cycle = append(o.Cycle, bloub.Step{Mode: bloub.Mode(i), Duration: 2200 * time.Millisecond})
		}
	}
	return o
}
func (l *Lab) header() *ui.Element {
	symbol := "moon"
	if l.Dark {
		symbol = "sun"
	}
	return row("header",
		ui.Canvas("brand", "", func(p *ui.Painter, r ui.Rect) {
			l.mark.Preview(p, r, bloub.Flat, bloub.Options{Expression: bloub.Curious}, 0)
		}).Width(38).Height(38),
		ui.Text("heading", "Avatar Lab").FontWeight(700).FontSize(24).Grow(1),
		ui.MenuButton("shuffle", "Shuffle", lucide.Must("shuffle"), l.shuffle).Variant(ui.Outline).Width(112),
		ui.MenuButton("reset", "Reset", lucide.Must("rotate-ccw"), l.reset).Variant(ui.Outline).Width(98),
		ui.IconButton("theme", "Switch appearance", lucide.Must(symbol), func() { l.Dark = !l.Dark }).Variant(ui.Outline),
	).Height(40)
}

func (l *Lab) previews() *ui.Element {
	o := l.config()
	name := shapes[l.shape] + " · " + modes[l.mode]
	if l.loop {
		name = shapes[l.shape] + " · Loop"
	}
	flat := bloub.BloubBot("flat", "Flat "+name, &l.flat, o)
	plush := bloub.PlushBot("plush", "Plush "+name, &l.plush, o)
	for i, e := range []*ui.Element{flat, plush} {
		e.Width(0).Height(302).Grow(1).FontWeight(600).WithSurfacePainter(stage(i == 1), false)
	}
	action, icon := "Pause", "pause"
	if l.paused {
		action, icon = "Play", "play"
	}
	controls := row("playback",
		ui.MenuButton("pause", action, lucide.Must(icon), func() { l.paused = !l.paused }).Variant(ui.Primary).Width(100),
		ui.Separator("playback/line", true).Height(24),
		ui.Text("size/caption", "Size").Width(32),
		ui.Slider("size", "Avatar size", l.size, 40, 260, 4, func(x float64) { l.size = x }).Grow(1),
		ui.Text("size/value", fmt.Sprintf("%.0f px", l.size)).FontSize(13).Muted(true).Width(51),
		ui.Switch("follow", "Follow pointer", l.follow, func(v bool) { l.follow = v }).Width(148),
	).Gap(14)
	return ui.Column("compare",
		ui.Row("avatars", flat, plush).Gap(14).Height(302),
		panel("transport", controls).Padding(15).Height(68),
	).Gap(14).Grow(1)
}

func stage(plush bool) ui.SurfacePainter {
	return func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r, t := a.Bounds, p.Theme()
		title, bg := "Flat", rgb(0xeceafa)
		if plush {
			title, bg = "Plush", rgb(0xffede4)
		}
		if t.Background.R < 128 {
			bg = rgb(0x242039)
			if plush {
				bg = rgb(0x36262d)
			}
		}
		p.Fill(r, bg, 19)
		spot := t.Text
		spot.A = 22
		for x := r.X + 15; x < r.X+r.W-10; x += 17 {
			for y := r.Y + 16; y < r.Y+r.H-9; y += 17 {
				if x < r.X+90 && y < r.Y+48 {
					continue
				}
				p.Fill(ui.Rect{X: x, Y: y, W: 1.6, H: 1.6}, spot, .8)
			}
		}
		p.Text(r.X+19, r.Y+30, title, t.Text)
		return true
	}
}

// View builds a new tree while retaining both clocks and their texture caches.
func (l *Lab) View() *ui.Element {
	top := ui.Row("editor", l.previews(), l.inspector()).Gap(18).Height(384)
	return ui.Column("root", l.header(), ui.ScrollArea("viewport", &l.scroll, ui.Column("content", top, l.animations()).Gap(18)).Grow(1)).Padding(24).Gap(18)
}
