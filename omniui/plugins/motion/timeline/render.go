// Package timeline composes scenes, timed layers and sound into renderable frames.
package timeline

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/effects"
	"github.com/herlanai/omnigo/omniui/plugins/motion/transition"
)

type DrawFunc func(*ui.Painter, animation.Frame)
type ViewFunc func(animation.Frame) *ui.Element

// Composition uses physical pixel dimensions and an integer Scale (default 1).
// Supply either Draw, View, or Scenes. Frames may be inferred from Scenes.
// Callbacks must depend only on the frame and immutable resources.
type Composition struct {
	Width, Height, FPS, Frames, Scale int
	Background                        color.NRGBA
	Dark                              bool
	Draw                              DrawFunc
	View                              ViewFunc
	Scenes                            []Scene
	Sound                             audio.Sound
	// Backend is optional and caller-owned. Use a separate device for each renderer.
	Backend ui.Renderer
	Layers  []Layer
	Effects effects.Settings
}

// Overlap is the number of frames shared with the preceding scene.
type Scene struct {
	Frames, Overlap int
	Transition      transition.Kind
	Ease            func(float64) float64 // optional mapping of normalized transition progress
	Draw            DrawFunc
	View            ViewFunc
}

type segment struct {
	Scene
	start int
}

// Renderer owns its surfaces on one goroutine. Close when finished.
type Renderer struct {
	c          Composition
	segments   []segment
	surface    *ui.Surface
	current    DrawFunc
	frame      animation.Frame
	dst, other *image.RGBA
	composite  *ui.Surface
	mixed      *image.RGBA
	filters    effects.Processor
	layers     []placement
	sum        []uint16
	closed     bool
}

func NewRenderer(c Composition) (*Renderer, error) {
	if c.Scale == 0 {
		c.Scale = 1
	}
	if !(VideoSize{c.Width, c.Height}).valid() || c.Scale < 1 || c.Scale > 8 || c.Width%c.Scale != 0 || c.Height%c.Scale != 0 || c.FPS < 1 || c.FPS > 240 {
		return nil, errors.New("motion: invalid dimensions, scale or fps")
	}
	if err := c.Effects.Validate(); err != nil {
		return nil, err
	}
	if err := c.validateLayers(); err != nil {
		return nil, err
	}
	if c.Backend != nil {
		if b, ok := c.Backend.(interface{ SupportsControlSize(int, int) bool }); ok && !b.SupportsControlSize(c.Width, c.Height) {
			return nil, errors.New("motion: backend size limit")
		}
	}
	scenes := c.Scenes
	if len(scenes) == 0 {
		if len(c.Layers) > 0 && c.Draw == nil && c.View == nil {
			c.Draw = func(*ui.Painter, animation.Frame) {}
		}
		scenes = []Scene{{Frames: c.Frames, Draw: c.Draw, View: c.View}}
	} else if c.Draw != nil || c.View != nil {
		return nil, errors.New("motion: multiple composition sources")
	}
	r := &Renderer{c: c}
	total, available := 0, 0
	for i, s := range scenes {
		if (s.Draw == nil) == (s.View == nil) || s.Frames < 1 || s.Frames > 86400*c.FPS || s.Overlap < 0 || s.Overlap > available || s.Overlap >= s.Frames || !s.Transition.Valid() {
			return nil, fmt.Errorf("motion: invalid scene %d", i)
		}
		r.segments = append(r.segments, segment{s, total - s.Overlap})
		available = s.Frames - s.Overlap
		total += available
		if total > 86400*c.FPS {
			return nil, errors.New("motion: duration exceeds 24 hours")
		}
	}
	if c.Frames != 0 && c.Frames != total {
		return nil, errors.New("motion: frame count does not match scenes")
	}
	r.c.Frames = total
	for _, l := range c.Layers {
		if l.Start >= total || l.Frames > total-l.Start {
			return nil, errors.New("motion: layer outside composition")
		}
	}
	return r, nil
}
func (r *Renderer) Len() int { return r.c.Frames }
func (r *Renderer) Close() error {
	r.closed = true
	r.dst = nil
	r.other = nil
	r.sum = nil
	r.segments = nil
	r.c.Sound = audio.Sound{}
	r.c.Layers = nil
	r.c.Scenes = nil
	r.c.View = nil
	r.c.Draw = nil
	r.c.Backend = nil
	r.layers = nil
	r.mixed = nil
	r.filters = effects.Processor{}
	if r.composite != nil {
		r.composite.Close()
		r.composite = nil
	}
	r.current = nil
	if r.surface != nil {
		s := r.surface
		r.surface = nil
		return s.Close()
	}
	return nil
}

func makeFrame(c Composition, pos float64, frames int) animation.Frame {
	return animation.Frame{Index: int(pos), Position: pos, Time: time.Duration(pos * float64(time.Second) / float64(c.FPS)), Frames: frames, FPS: c.FPS, Width: c.Width / c.Scale, Height: c.Height / c.Scale}
}
func (r *Renderer) paint(dst *image.RGBA, s segment, at float64) (err error) {
	c := r.c
	pos := at - float64(s.start)
	f := makeFrame(c, pos, s.Frames)
	theme := ui.NewTheme(c.Dark)
	theme.Background = c.Background
	if s.View != nil {
		// Recreate state for arbitrary seeks. A Surface's animation clock can only advance.
		surface, err := ui.NewSurface(f.Width, f.Height, theme)
		if err != nil {
			return err
		}
		defer surface.Close()
		surface.SetRenderer(c.Backend)
		if err = surface.Mount(s.View(f)); err != nil {
			return err
		}
		if err = surface.Advance(f.Time); err != nil {
			return err
		}
		return surface.RenderScaledInto(dst, float64(c.Scale), nil)
	}
	r.current, r.frame = s.Draw, f
	if r.surface == nil {
		surface, err := ui.NewSurface(f.Width, f.Height, theme)
		if err != nil {
			return err
		}
		canvas := ui.Canvas("motion", "Motion", func(p *ui.Painter, _ ui.Rect) { r.current(p, r.frame) }).Width(float64(f.Width)).Height(float64(f.Height))
		if err = surface.Mount(canvas); err != nil {
			surface.Close()
			return err
		}
		surface.SetRenderer(c.Backend)
		r.surface = surface
	}
	return r.surface.RenderScaledInto(dst, float64(c.Scale), nil)
}

func (r *Renderer) sample(at float64) error {
	i := len(r.segments) - 1
	for i > 0 && float64(r.segments[i].start) > at {
		i--
	}
	s := r.segments[i]
	if err := r.paint(r.dst, s, at); err != nil {
		return err
	}
	if at >= float64(s.start+s.Overlap) {
		return nil
	}
	if r.other == nil {
		r.other = image.NewRGBA(r.dst.Bounds())
	}
	if err := r.paint(r.other, r.segments[i-1], at); err != nil {
		return err
	}
	t := (at - float64(s.start) + 1) / float64(s.Overlap+1)
	if s.Ease != nil {
		t = s.Ease(t)
	}
	return s.Transition.Blend(r.dst, r.other, t)
}

// Render borrows a frame until the next call or Close. Copy pixels to retain them.
func (r *Renderer) Render(ctx context.Context, index, samples int) (img *image.RGBA, err error) {
	if r.closed || index < 0 || index >= r.Len() || samples < 0 || samples > 16 {
		return nil, errors.New("motion: closed renderer or invalid frame/samples")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.dst == nil {
		r.dst = image.NewRGBA(image.Rect(0, 0, r.c.Width, r.c.Height))
	}
	samples = max(1, samples)
	if samples > 1 {
		if r.sum == nil {
			r.sum = make([]uint16, len(r.dst.Pix))
		} else {
			clear(r.sum)
		}
	}
	for j := range samples {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		at := float64(index) + float64(j)/float64(samples)
		if err := r.sample(at); err != nil {
			return nil, fmt.Errorf("motion: frame %d: %w", index, err)
		}
		if err := r.overlay(ctx, at); err != nil {
			return nil, fmt.Errorf("motion: frame %d: %w", index, err)
		}
		if samples > 1 {
			for k, v := range r.dst.Pix {
				r.sum[k] += uint16(v)
			}
		}
	}
	if samples > 1 {
		for k, v := range r.sum {
			r.dst.Pix[k] = byte((int(v) + samples/2) / samples)
		}
	}
	if err := r.filters.Apply(ctx, r.dst, r.c.Effects); err != nil {
		return nil, err
	}
	return r.dst, ctx.Err()
}
