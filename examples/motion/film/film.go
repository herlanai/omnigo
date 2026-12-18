// Package film is the shared Motion example for the CLI and Studio.
package film

import (
	"context"
	"fmt"
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/scene3d"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
	"github.com/herlanai/omnigo/omniui/plugins/motion/transition"
)

var (
	ink   = color.NRGBA{12, 13, 23, 255}
	white = color.NRGBA{245, 245, 255, 255}
	mint  = color.NRGBA{99, 247, 209, 255}
	dim   = color.NRGBA{156, 161, 186, 255}
)

func New(ctx context.Context) (timeline.Composition, error) {
	music, err := audio.Render(ctx, audio.Composition{
		Tempo: 120, Bars: 4,
		Tracks: []audio.Track{{Instrument: audio.Bell, Gain: .22, Pan: -.25}, {Instrument: audio.Pluck, Gain: .2, Pan: .3}, {Instrument: audio.Bass, Gain: .16}, {Instrument: audio.Kick, Gain: .22}},
		Compose: func(bar int, add func(int, audio.Note)) {
			chord := [][4]int{{62, 65, 69, 76}, {58, 62, 65, 72}, {60, 64, 67, 74}, {57, 60, 64, 69}}[bar]
			for j := range 8 {
				beat := float64(j) / 2
				add(1, audio.Note{Beat: beat, Beats: .48, MIDI: chord[[]int{0, 2, 1, 3, 0, 2, 3, 1}[j]], Velocity: .62})
				if j%2 == 0 {
					add(3, audio.Note{Beat: beat, Beats: .47, MIDI: 36, Velocity: .8})
				}
			}
			add(2, audio.Note{Beats: 3.9, MIDI: chord[0] - 24, Velocity: .8})
			add(0, audio.Note{Beats: 2, MIDI: chord[2] + 12, Velocity: .74})
			add(0, audio.Note{Beat: 2, Beats: 1.96, MIDI: chord[3] + 12, Velocity: .56})
		},
	})
	if err != nil {
		return timeline.Composition{}, err
	}
	return timeline.Composition{Width: 640, Height: 360, FPS: 30, Frames: 240, Background: ink, Sound: music,
		Scenes: []timeline.Scene{{Frames: 126, Draw: visual}, {Frames: 126, Overlap: 12, Transition: transition.Fade, Draw: sonic}}}, nil
}

func labels(p *ui.Painter, f animation.Frame, part int, title, subtitle string, accent color.NRGBA) {
	bold := ui.TextSpan{Bold: true}
	mono := ui.TextSpan{Monospace: true}
	p.Fill(ui.Rect{X: 32, Y: 28, W: 8, H: 8}, accent, 4)
	p.StyledText(50, 36, "OMNI   /   MOTION", bold, 11, white)
	p.StyledText(526, 36, fmt.Sprintf("0%d   /   02", part), mono, 11, dim)
	y := 16 * (1 - f.Spring(animation.SpringConfig{Damping: 14}))
	p.StyledText(29, 192+y, title, bold, 65, white)
	p.StyledText(33, 222+y, subtitle, mono, 12, accent)
	start := f.Index + (part-1)*114
	p.StyledText(32, 324, fmt.Sprintf("00:0%d.%02d", start/30, start%30), mono, 11, dim)
	p.Fill(ui.Rect{X: 115, Y: 319, W: 493, H: 2}, color.NRGBA{48, 50, 70, 255}, 1)
	p.Fill(ui.Rect{X: 115, Y: 319, W: 493 * float64(start+1) / 240, H: 2}, accent, 1)
}

func trefoil(f animation.Frame) (scene3d.Scene, error) {
	t := f.Position / float64(f.FPS)
	const rings = 180
	center := func(a float64) scene3d.Vec3 {
		x, y, z := (math.Sin(a)+2*math.Sin(2*a))*.225, (math.Cos(a)-2*math.Cos(2*a))*.225, -.25*math.Sin(3*a)
		b := t * 1.3
		return scene3d.Vec3{X: x*math.Cos(b) - z*math.Sin(b), Y: y, Z: x*math.Sin(b) + z*math.Cos(b)}
	}
	triangles, err := scene3d.Tube(rings, 12, .117, center, func(i int, n scene3d.Vec3) color.NRGBA {
		light := .29 + .71*math.Abs(n.Dot(scene3d.Vec3{X: -.38, Y: .62, Z: .68}))
		hue := .5 + .5*math.Cos(float64(i)*math.Pi*4/rings+t*3)
		return color.NRGBA{uint8((78 + 88*hue) * light), uint8((240 - 145*hue) * light), uint8(255 * light), 255}
	})
	return scene3d.Scene{Background: ink, Triangles: triangles}, err
}

func visual(p *ui.Painter, f animation.Frame) {
	shot := scene3d.Shot{Width: 600, Height: 600, Scene: trefoil, Camera: func(f animation.Frame) scene3d.Camera {
		cam := scene3d.DefaultCamera()
		cam.Position.Z = 1.82 + .09*math.Cos(f.Position/float64(f.FPS)*math.Pi)
		return cam
	}}
	img, err := shot.Render(f)
	if err != nil {
		panic(err)
	}
	p.Image(ui.Rect{X: 306, Y: 30, W: 300, H: 300}, img, 0)
	labels(p, f, 1, "Motion", "01   /   GEOMETRY", mint)
}

func sonic(p *ui.Painter, f animation.Frame) {
	t := (f.Position + 114) / 30
	for j := range 48 {
		u := float64(j) / 47
		pulse := math.Exp(-5 * math.Mod(t, .5))
		h := 9 + math.Sin(math.Pi*u)*(95+54*math.Sin(18*u-5*t)+40*math.Cos(28*u+8*t)+54*pulse)
		col := color.NRGBA{uint8(140 + 115*u), uint8(95 + 69*u), uint8(250 - 140*u), 255}
		p.Fill(ui.Rect{X: 315 + 6*float64(j), Y: 180 - h/2, W: 4, H: h}, col, 2)
	}
	labels(p, f, 2, "Sound", "02   /   HARMONICS", color.NRGBA{255, 155, 126, 255})
}
