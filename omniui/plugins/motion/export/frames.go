// Package export writes stills, sequences and encoded audio and video.
package export

import (
	"context"
	"errors"
	"image"

	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

type Options struct {
	// Samples averages 1..16 shutter samples per frame. Zero selects one.
	Samples  int
	Progress func(done, total int)
	// FFmpeg overrides MOTION_FFMPEG and the executable on PATH.
	FFmpeg string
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
