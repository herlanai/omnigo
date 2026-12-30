package glasskit

import (
	"image"
	"image/color"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// SweepState draws a single page turn. From is the entering edge. Colors
// are interpolated across the moving band. Zero values use the defaults.
type SweepState struct {
	From     ui.Side
	Colors   [4]color.NRGBA
	Duration time.Duration
	timeline ui.AnimationTimeline
	previous image.Image
	running  bool
}

// Start optionally accepts an immutable image of the outgoing page. Without
// one the wave refracts the incoming page alone. No idle frames are copied.
func (s *SweepState) Start(previous image.Image) {
	d := s.Duration
	if d <= 0 {
		d = 540 * time.Millisecond
	}
	s.timeline = ui.AnimationTimeline{Duration: min(d, 10*time.Second)}
	s.running, s.previous = true, previous
}
func (s *SweepState) Stop()         { s.running, s.previous = false, nil }
func (s *SweepState) Running() bool { return s.running }

// SweepPage paints above content but below modal windows and never intercepts
// pointer input. Call Start at the same time as changing the page.
func (style *Style) SweepPage(id string, s *SweepState, content *ui.Element) *ui.Element {
	if s == nil || content == nil {
		panic("glass: nil sweep state or page")
	}
	mask := ui.Canvas(id+"/wave", "", func(p *ui.Painter, r ui.Rect) {
		if !s.running || p.Theme().ReduceMotion {
			return
		}
		s.draw(p, r, style.Wave)
	}).Role("").BoxLayout(ui.BoxLayout{Absolute: true, FillWidth: true, FillHeight: true})
	mask.AnimateWhile(s.Running).ObserveFrame(func(now time.Duration, active, reduced bool) {
		if !s.running {
			return
		}
		if !active || reduced {
			s.Stop()
			return
		}
		s.timeline.Advance(now, true, false)
		if s.timeline.Settled() {
			s.Stop()
		}
	})
	return ui.Column(id, content, mask).Gap(0)
}

func (s *SweepState) draw(p *ui.Painter, r ui.Rect, colors [4]color.NRGBA) {
	u := s.timeline.Progress()
	u = u * u * (3 - 2*u)
	vertical := s.From == ui.Top || s.From == ui.Bottom
	reverse := s.From == ui.Bottom || s.From == ui.Right
	length := r.W
	if vertical {
		length = r.H
	}
	if length <= 0 {
		return
	}
	if s.Colors != [4]color.NRGBA{} {
		colors = s.Colors
	}
	size := min(length*.17, 120.)
	edge := u*(length+size*2) - size
	screen := p.Snapshot(r)
	if screen == nil {
		return
	}
	w, h := screen.Rect.Dx(), screen.Rect.Dy()
	// Read a different source while displacing a row, even when the wave
	// bends in both directions.
	src := append([]byte(nil), screen.Pix...)
	var prev image.Rectangle
	if s.previous != nil {
		prev = s.previous.Bounds()
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a, b, span := x, y, h
			if vertical {
				a, b, span = y, x, w
			}
			axis := float64(a)
			if reverse {
				axis = length - 1 - axis
			}
			d := (axis-edge)/size - .23*math.Sin(5*float64(b)/float64(span)+u*4)
			if d <= -0.75 {
				continue
			}
			j := y*screen.Stride + 4*x
			if d > .75 && prev.Empty() {
				continue
			}
			x0, y0 := x, y
			if d < .75 {
				shift := int((1 - math.Abs(d)/.75) * size * .14)
				if reverse {
					shift = -shift
				}
				if vertical {
					y0 = max(0, min(h-1, y+shift))
				} else {
					x0 = max(0, min(w-1, x+shift))
				}
			}
			if d >= 0 && !prev.Empty() {
				screen.Set(x, y, s.previous.At(prev.Min.X+x0*prev.Dx()/w, prev.Min.Y+y0*prev.Dy()/h))
			} else {
				k := y0*screen.Stride + 4*x0
				copy(screen.Pix[j:j+4], src[k:k+4])
			}
			if d >= .75 {
				continue
			}
			weight := (d + .75) * 2
			idx := min(2, int(weight))
			c := mix(colors[idx], colors[idx+1], weight-float64(idx))
			a1 := float64(c.A) * (1 - math.Abs(d)/.75) / 255
			for k, v := range [3]uint8{c.R, c.G, c.B} {
				screen.Pix[j+k] = uint8(float64(screen.Pix[j+k])*(1-a1) + float64(v)*a1)
			}
		}
	}
	p.Image(r, screen, 0)
}

func mix(a, b color.NRGBA, weight float64) color.NRGBA {
	channel := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*weight))
	}
	return color.NRGBA{R: channel(a.R, b.R), G: channel(a.G, b.G), B: channel(a.B, b.B), A: channel(a.A, b.A)}
}
