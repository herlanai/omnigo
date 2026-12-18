// Package player provides a frame clock, Go preview control and stereo audio callback.
package player

import (
	"context"
	"errors"
	"image"
	"sync/atomic"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

// Player renders the current frame on demand. The host drives its visual clock
// and can synchronize a separate audio device using Index. UI goroutine only.
type Player struct {
	r       *timeline.Renderer
	fps     int
	samples []float32
	closed  bool
	clock   ui.AnimationTimeline
	last    int
	img     *image.RGBA
	err     error
	// A negative position silences any device callback while paused/hidden.
	position atomic.Int64
	epoch    atomic.Uint64
}

func New(c timeline.Composition) (*Player, error) {
	r, err := timeline.NewRenderer(c)
	if err != nil {
		return nil, err
	}
	duration := (time.Duration(r.Len())*time.Second + time.Duration(c.FPS-1)) / time.Duration(c.FPS)
	p := &Player{r: r, fps: c.FPS, samples: c.Sound.Samples, last: -1, clock: ui.AnimationTimeline{Paused: true, Duration: duration}}
	p.position.Store(-1)
	return p, nil
}
func (p *Player) Playing() bool { return !p.clock.Paused && !p.clock.Settled() }
func (p *Player) Play() {
	if p.closed || p.err != nil {
		return
	}
	if p.clock.Settled() {
		p.clock.Restart()
	}
	p.clock.Seek(p.clock.Position)
	p.clock.Paused = false
	p.syncAudio(true)
	p.epoch.Add(1)
}
func (p *Player) Pause() { p.clock.Paused = true; p.syncAudio(false) }
func (p *Player) Index() int {
	return min(p.r.Len()-1, int(p.clock.Position*time.Duration(p.fps)/time.Second))
}
func (p *Player) Seek(index int) error {
	if p.closed || index < 0 || index >= p.r.Len() {
		return errors.New("motion: invalid seek")
	}
	rate := time.Duration(p.fps)
	p.clock.Seek((time.Duration(index)*time.Second + rate - 1) / rate)
	p.syncAudio(p.position.Load() >= 0)
	p.epoch.Add(1)
	return nil
}
func (p *Player) Err() error { return p.err }
func (p *Player) Close() error {
	p.Pause()
	p.closed = true
	p.samples = nil
	p.img = nil
	return p.r.Close()
}

// Preview fits the film inside the layout without distorting the aspect ratio.
func Preview(id string, p *Player) *ui.Element {
	return ui.Timeline(id, &p.clock, func(dst *ui.Painter, box ui.Rect, _ float64) {
		if p.closed {
			return
		}
		i := p.Index()
		if p.last != i {
			p.img, p.err = p.r.Render(context.Background(), i, 1)
			if p.err != nil {
				p.Pause()
				return
			}
			p.last = i
		}
		w, h := float64(p.img.Rect.Dx()), float64(p.img.Rect.Dy())
		scale := min(box.W/w, box.H/h)
		dst.Image(ui.Rect{X: box.X + (box.W-w*scale)/2, Y: box.Y + (box.H-h*scale)/2, W: w * scale, H: h * scale}, p.img, 0)
	}).ObserveFrame(func(_ time.Duration, active, reduced bool) { p.syncAudio(active && !reduced) }).Height(360)
}

func (p *Player) syncAudio(active bool) {
	if !active || !p.Playing() {
		if p.position.Swap(-1) >= 0 {
			p.epoch.Add(1)
		}
		return
	}
	p.position.Store(int64(p.clock.Position) * audio.SampleRate / int64(time.Second))
}

// PCM returns an independent stereo device callback. Create it on the UI
// goroutine and supply it to a single serial stream such as gameaudio.OpenPCM.
// Immutable samples and atomic clock snapshots are the only shared data.
func (p *Player) PCM() func([]float32) {
	src := p.samples
	var cursor int64 = -1
	var epoch uint64
	return func(out []float32) {
		clear(out)
		gen := p.epoch.Load()
		at := p.position.Load()
		if at < 0 {
			cursor = -1
			return
		}
		// Allow queued device buffers, but never run indefinitely when the
		// window stops delivering frames (e.g. a minimized window).
		const slack = audio.SampleRate / 10
		if cursor < 0 || gen != epoch || cursor < at-slack {
			cursor = at
			epoch = gen
		}
		if cursor >= at+slack || cursor >= int64(len(src)/2) {
			return
		}
		n := copy(out, src[2*cursor:])
		cursor += int64(n / 2)
	}
}
