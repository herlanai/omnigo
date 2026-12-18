// Package export writes stills, sequences and encoded audio and video.
package export

import (
	"context"
	"errors"
	"image"
	"sync"

	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

type Options struct {
	// Samples averages 1..16 shutter samples per frame. Zero selects one.
	Samples  int
	Progress func(done, total int)
	// FFmpeg overrides MOTION_FFMPEG and the executable on PATH.
	FFmpeg string
	// Workers enables ordered parallel CPU rendering (1..16). Callbacks must be concurrent-safe.
	Workers int
}

func Still(ctx context.Context, c timeline.Composition, index int, o Options) (*image.RGBA, error) {
	r, err := timeline.NewRenderer(c)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Render(ctx, index, o.Samples)
}

// Frames streams frames in order. The callback must consume the pixels before returning.
func Frames(ctx context.Context, c timeline.Composition, o Options, consume func(int, *image.RGBA) error) error {
	r, err := timeline.NewRenderer(c)
	if err != nil {
		return err
	}
	defer r.Close()
	if consume == nil {
		return errors.New("motion: missing consumer")
	}
	if o.Workers < 0 || o.Workers > 16 {
		return errors.New("motion: workers must be between 0 and 16")
	}
	if o.Workers > 1 {
		if c.Backend != nil {
			return errors.New("motion: parallel rendering requires CPU or separate devices")
		}
		return parallel(ctx, c, o, r.Len(), consume)
	}
	for i := range r.Len() {
		img, err := r.Render(ctx, i, o.Samples)
		if err != nil {
			return err
		}
		if err = consume(i, img); err != nil {
			return err
		}
		if o.Progress != nil {
			o.Progress(i+1, r.Len())
		}
	}
	return ctx.Err()
}

// Each worker owns one borrowed image until the consumer acknowledges it.
// This bounds pending frame storage even when the first frame stalls.
func parallel(ctx context.Context, c timeline.Composition, o Options, n int, consume func(int, *image.RGBA) error) error {
	type frame struct {
		img *image.RGBA
		err error
	}
	type slot struct {
		ready   chan frame
		release chan struct{}
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	slots := make([]slot, min(n, o.Workers))
	for k := range slots {
		s := slot{make(chan frame), make(chan struct{})}
		slots[k] = s
		wg.Go(func() {
			r, err := timeline.NewRenderer(c)
			if err == nil {
				defer r.Close()
			}
			for i := k; i < n; i += len(slots) {
				var img *image.RGBA
				if err == nil {
					img, err = r.Render(ctx, i, o.Samples)
				}
				select {
				case s.ready <- frame{img, err}:
				case <-ctx.Done():
					return
				}
				select {
				case <-s.release:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	for i := range n {
		s := slots[i%len(slots)]
		select {
		case <-ctx.Done():
			return ctx.Err()
		case f := <-s.ready:
			if f.err != nil {
				return f.err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := consume(i, f.img); err != nil {
				return err
			}
			if o.Progress != nil {
				o.Progress(i+1, n)
			}
			select {
			case s.release <- struct{}{}:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return ctx.Err()
}
