// Package film is the shared Motion example for the CLI and Studio.
package film

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"time"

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
		Scenes: []timeline.Scene{{Frames: 126, Draw: visual}, {Frames: 126, Overlap: 12, Transition: transition.Fade, Draw: Spectrum(music)}}}, nil
}

// Resize uses an integral render scale where possible. The templates also
// lay themselves out in frame coordinates for non-divisible custom sizes.
func Resize(c timeline.Composition, size timeline.VideoSize) (timeline.Composition, error) {
	if err := size.Validate(); err != nil {
		return c, err
	}
	c.Width, c.Height, c.Scale = size.Width, size.Height, 1
	for scale := 2; scale <= 8 && min(c.Width, c.Height)/scale >= 360; scale++ {
		if c.Width%scale == 0 && c.Height%scale == 0 {
			c.Scale = scale
		}
	}
	return c, nil
}

// Unit is the scale of a layout point. Narrow canvases stack the artwork and title.
func Unit(f animation.Frame) float64 {
	w, h := float64(f.Width), float64(f.Height)
	if w >= 1.2*h {
		return min(w/560, h/360)
	}
	return min(w/360, h/480)
}

func artwork(f animation.Frame) ui.Rect {
	w, h := float64(f.Width), float64(f.Height)
	u := Unit(f)
	cx, cy := w*.5, h*.555
	side := min(w*.84, h*.55)
	if w >= 1.2*h {
		side = min(300*u, w*.46)
		cx, cy = w*.715, h*.5
	}
	return ui.Rect{X: cx - side/2, Y: cy - side/2, W: side, H: side}
}

func labels(p *ui.Painter, f animation.Frame, part int, title, subtitle string, accent color.NRGBA) {
	w, h, u := float64(f.Width), float64(f.Height), Unit(f)
	pad := w * .05
	bold := ui.TextSpan{Bold: true}
	mono := ui.TextSpan{Monospace: true}
	top := max(h*.075, 31*u)
	font := max(6, min(96, 11*u))
	p.Fill(ui.Rect{X: pad, Y: top - 8*u, W: 8 * u, H: 8 * u}, accent, 4*u)
	p.StyledText(pad+18*u, top, "OMNI   /   MOTION", bold, font, white)
	p.StyledText(w-pad-77*u, top, fmt.Sprintf("0%d   /   02", part), mono, font, dim)
	y, size := h*.535, 65*u
	if w < 1.2*h {
		y, size = h*.214, 48*u
	}
	y += 16 * u * (1 - f.Spring(animation.SpringConfig{Damping: 14}))
	p.StyledText(pad, y, title, bold, max(6, min(96, size)), white)
	p.StyledText(pad, y+28*u, subtitle, mono, max(6, min(96, 12*u)), accent)
	start := f.Index + (part-1)*114
	bottom := h - max(h*.08, 31*u)
	p.StyledText(pad, bottom, fmt.Sprintf("00:0%d.%02d", start/30, start%30), mono, font, dim)
	left := pad + 83*u
	bar := ui.Rect{X: left, Y: bottom - 5*u, W: w - left - pad, H: 2 * u}
	p.Fill(bar, color.NRGBA{48, 50, 70, 255}, u)
	bar.W *= float64(start+1) / 240
	p.Fill(bar, accent, u)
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
	p.Image(artwork(f), img, 0)
	labels(p, f, 1, "Motion", "01   /   GEOMETRY", mint)
}

// Spectrum captures the immutable mix used by this specific preview or export.
func Spectrum(song audio.Sound) timeline.DrawFunc {
	return func(p *ui.Painter, f animation.Frame) {
		at := time.Duration((f.Position + 114) * float64(time.Second) / float64(f.FPS))
		var bands [48]float64
		song.Spectrum(at, bands[:])
		box := artwork(f)
		step := box.W / 48
		for j, amp := range bands {
			u := float64(j) / 47
			h := 5 + 232*min(1, math.Log1p(amp*360)/4.8)
			col := color.NRGBA{uint8(140 + 115*u), uint8(95 + 69*u), uint8(250 - 140*u), 255}
			h *= box.H / 300
			p.Fill(ui.Rect{X: box.X + step*float64(j), Y: box.Y + (box.H-h)/2, W: step * .67, H: h}, col, step/3)
		}
		labels(p, f, 2, "Sound", "02   /   SPECTRUM", color.NRGBA{255, 155, 126, 255})
	}
}
