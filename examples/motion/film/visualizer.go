package film

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

// Visualizer uses the soundtrack as its duration and frequency source.
// BPM is the intended pulse of the animation, not estimated from the PCM.
func Visualizer(song audio.Sound, format, style string, bpm float64) (timeline.Composition, error) {
	w, h := 360, 640
	switch format {
	case "wide":
		w, h = 640, 360
	case "square":
		w, h = 480, 480
	case "portrait":
	default:
		size, err := timeline.ParseVideoSize(format)
		if err != nil {
			return timeline.Composition{}, err
		}
		w, h = size.Width, size.Height
	}
	if !(bpm > 0 && bpm <= 1000) || song.Len() == 0 {
		return timeline.Composition{}, errors.New("invalid tempo or empty soundtrack")
	}
	if style == "" {
		style = "original"
	}
	bg := color.NRGBA{16, 14, 26, 255}
	ivory := color.NRGBA{254, 241, 219, 255}
	coral := color.NRGBA{255, 103, 74, 255}
	muted := color.NRGBA{174, 160, 181, 255}
	mono := ui.TextSpan{Monospace: true}
	draw := func(p *ui.Painter, f animation.Frame) {
		var bands [64]float64
		song.Spectrum(f.Time, bands[:])
		var energy [3]float64
		for i, v := range bands {
			bands[i] = min(1., math.Log1p(v*240)/4.2)
			energy[i/22] += bands[i] / 22
		}
		scale := Unit(f)
		W, H := float64(f.Width)/scale, float64(f.Height)/scale
		wide := W >= 1.2*H
		text := func(x, y float64, s string, style ui.TextSpan, size float64, col color.NRGBA) {
			p.StyledText(x*scale, y*scale, s, style, max(6, min(96, size*scale)), col)
		}
		fill := func(r ui.Rect, c color.NRGBA, rad float64) {
			p.Fill(ui.Rect{X: r.X * scale, Y: r.Y * scale, W: r.W * scale, H: r.H * scale}, c, rad*scale)
		}
		beat := f.Position * bpm / (60 * float64(f.FPS))
		pulse := math.Exp(-4*math.Mod(beat, 1)) * energy[0]
		cx, cy, radius := W*.5, H*.5, min(W*.34, (H-210)/2.7)
		titleX, titleY := 23., min(107, H*.17)
		if wide {
			cx, cy, radius = W*.695, H*.5, min((W*.55-30)/2.7, (H-70)/2.65)
			titleY = H * .41
		}
		fill(ui.Rect{X: 24, Y: 25, W: 7, H: 7}, coral, 3.5)
		text(38, 32, "MOTION   /   SESSION 01", mono, 10, ivory)
		text(W-81, 32, fmt.Sprintf("%03.0f BPM", bpm), mono, 10, muted)
		text(titleX, titleY, "Afterglow", ui.TextSpan{Bold: true}, 44, ivory)
		text(titleX+2, titleY+23, strings.ToUpper(style)+"    /    STEREO", mono, 11, coral)

		// A rotating torus knot projected from three dimensions. Each section
		// breathes with a bin of the actual spectrum and changes hue with depth.
		t := beat * math.Pi / 16
		for i := range 120 {
			u := float64(i) * 2 * math.Pi / 120
			angle := u + t
			lobe := 3*u - 2*t
			z := math.Sin(lobe)
			distance := radius * (.59 + .18*math.Cos(lobe) + .09*pulse)
			x, y := cx+distance*math.Cos(angle), cy+distance*math.Sin(angle)
			v := bands[int(63*(.5-.5*math.Cos(u)))]
			r := radius * (.23 + .13*v + .07*energy[1] + .045*z)
			col := color.NRGBA{byte(188 + 64*z), byte(104 + 56*z), byte(164 - 75*z), 226}
			p.Stroke(ui.Rect{X: (x - r) * scale, Y: (y - r) * scale, W: 2 * r * scale, H: 2 * r * scale}, col, r*scale, 1.05*scale)
		}
		for i := range 96 {
			a := float64(i) * 2 * math.Pi / 96
			x, y := math.Cos(a), math.Sin(a)
			start := radius * 1.26
			length := 1.4
			col := muted
			if i%8 == 0 {
				length = 5
				col = ivory
			}
			p.Line((cx+x*start)*scale, (cy+y*start)*scale, (cx+x*(start+length))*scale, (cy+y*(start+length))*scale, scale, col)
		}
		dot := 3 + 5*energy[2]
		fill(ui.Rect{X: cx - dot, Y: cy - dot, W: dot * 2, H: dot * 2}, coral, dot)
		sw := W - 48
		if wide {
			sw = W * .32
		}
		for i, v := range bands {
			x := 24 + float64(i)*sw/64
			fill(ui.Rect{X: x, Y: H - 73 - 31*v, W: sw / 100, H: 1 + 31*v}, ivory, .5)
		}
		fill(ui.Rect{X: 24, Y: H - 57, W: sw, H: 1}, muted, 0)
		fill(ui.Rect{X: 24, Y: H - 58, W: sw * f.Progress(), H: 3}, coral, 1.5)
		text(24, H-29, fmt.Sprintf("%02d:%02d", f.Index/f.FPS/60, f.Index/f.FPS%60), mono, 11, ivory)
		text(24+sw-72, H-29, "48 kHz  /  2", mono, 10, muted)
	}
	return Resize(timeline.Composition{FPS: 30, Frames: (song.Len()*30 + audio.SampleRate - 1) / audio.SampleRate, Sound: song, Background: bg, Draw: draw}, timeline.VideoSize{Width: w, Height: h})
}
