package timeline

import (
	"context"
	"errors"
	"image"
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
)

// Layer is a visual track over the base scenes. Frames is its duration and
// Offset trims the source. Draw receives source-local time in logical points.
// Bitmap can fetch a decoded frame before painting. Later tracks cover earlier ones.
type Layer struct {
	Start, Frames, Offset int
	Draw                  DrawFunc
	Bitmap                func(context.Context, int) (image.Image, error)
	Rect                  ui.Rect // zero fills the canvas
	Radius                float64
	Playback              Playback
	// Transform receives output-local time, independent of the source playback rate.
	Transform func(animation.Frame) Pose
}

type placement struct {
	layer Layer
	frame animation.Frame
	img   image.Image
}

func (c Composition) validateLayers() error {
	for _, l := range c.Layers {
		if l.Start < 0 || l.Offset < 0 || l.Offset > 86400*c.FPS || l.Frames < 1 || (l.Draw == nil) == (l.Bitmap == nil) || !(l.Radius >= 0 && l.Radius <= 8192) {
			return errors.New("motion: invalid layer")
		}
		p := l.Playback
		if !(p.Rate >= 0 && p.Rate <= 64) || p.Length < 0 || p.Length > 86400*c.FPS || ((p.Loop || p.Reverse) && p.Length == 0) || l.Bitmap == nil && (p != (Playback{}) || l.Transform != nil) {
			return errors.New("motion: invalid bitmap playback")
		}
		if !validRect(l.Rect) {
			return errors.New("motion: invalid layer bounds")
		}
	}
	return nil
}
func (r *Renderer) overlay(ctx context.Context, at float64) error {
	c := r.c
	if len(c.Layers) == 0 {
		return nil
	}
	clear(r.layers)
	r.layers = r.layers[:0]
	for _, l := range c.Layers {
		if at < float64(l.Start) || at >= float64(l.Start+l.Frames) {
			continue
		}
		pos := at - float64(l.Start) + float64(l.Offset)
		f := makeFrame(c, pos, l.Offset+l.Frames)
		item := placement{layer: l, frame: f}
		if l.Bitmap != nil {
			local := at - float64(l.Start)
			img, err := l.Bitmap(ctx, l.Offset+l.Playback.source(local))
			if err != nil {
				return err
			}
			if img == nil || img.Bounds().Empty() {
				return errors.New("motion: missing layer image")
			}
			if l.Transform != nil {
				pose := l.Transform(makeFrame(c, local, l.Frames))
				box := pose.Rect
				if box == (ui.Rect{}) {
					box = l.Rect
				}
				if box == (ui.Rect{}) {
					box = ui.Rect{W: float64(f.Width), H: float64(f.Height)}
				}
				img, err = pose.raster(img, box, c.Scale)
				if err != nil {
					return err
				}
				item.layer.Rect = box
			}
			item.img = img
		}
		r.layers = append(r.layers, item)
	}
	if len(r.layers) == 0 {
		return nil
	}
	if r.composite == nil {
		theme := ui.NewTheme(c.Dark)
		theme.Background = color.NRGBA{}
		w, h := c.Width/c.Scale, c.Height/c.Scale
		surface, err := ui.NewSurface(w, h, theme)
		if err != nil {
			return err
		}
		surface.SetRenderer(c.Backend)
		canvas := ui.Canvas("composite", "Composite", func(p *ui.Painter, box ui.Rect) {
			p.Image(box, r.dst, 0)
			for _, l := range r.layers {
				if l.img != nil {
					rect := l.layer.Rect
					if rect == (ui.Rect{}) {
						rect = box
					}
					p.Image(rect, l.img, l.layer.Radius)
				} else {
					l.layer.Draw(p, l.frame)
				}
			}
		}).Width(float64(w)).Height(float64(h))
		if err = surface.Mount(canvas); err != nil {
			surface.Close()
			return err
		}
		r.composite = surface
		r.mixed = image.NewRGBA(r.dst.Rect)
	}
	if err := r.composite.RenderScaledInto(r.mixed, float64(c.Scale), nil); err != nil {
		return err
	}
	r.dst, r.mixed = r.mixed, r.dst
	return nil
}
