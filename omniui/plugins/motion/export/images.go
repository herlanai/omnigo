package export

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/herlanai/omnigo/omniui/plugins/motion/internal/output"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

func writeImage(ctx context.Context, img image.Image, path string) error {
	return output.File(ctx, path, func(f *os.File) error {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".jpg", ".jpeg":
			return jpeg.Encode(f, img, &jpeg.Options{Quality: 95})
		case ".png":
			return png.Encode(f, img)
		default:
			return errors.New("motion: expected PNG or JPEG extension")
		}
	})
}

func Image(ctx context.Context, c timeline.Composition, index int, path string, o Options) error {
	img, err := Still(ctx, c, index, o)
	if err != nil {
		return err
	}
	return writeImage(ctx, img, path)
}

var sequence = regexp.MustCompile(`^[^%]*%0?[1-9]?d[^%]*$`)

// Images accepts one integer placeholder, e.g. "frames/%04d.png".
// Each frame is published independently, starting at zero.
func Images(ctx context.Context, c timeline.Composition, pattern string, o Options) error {
	if !sequence.MatchString(pattern) {
		return errors.New("motion: expected one %d or %0Nd placeholder")
	}
	return Frames(ctx, c, o, func(i int, img *image.RGBA) error { return writeImage(ctx, img, fmt.Sprintf(pattern, i)) })
}

// GIF stores up to 128 MiB of indexed pixels. Delays round cumulative times.
func GIF(ctx context.Context, c timeline.Composition, path string, o Options) error {
	r, err := timeline.NewRenderer(c)
	if err != nil {
		return err
	}
	n := r.Len()
	r.Close()
	if c.FPS > 100 || n > 10000 || int64(n)*int64(c.Width*c.Height) > 128<<20 {
		return errors.New("motion: GIF exceeds pixel budget, 100 fps or 10000 frames")
	}
	return output.File(ctx, path, func(f *os.File) error {
		var g gif.GIF
		ticks := func(i int) int { return (100*i + c.FPS/2) / c.FPS }
		err := Frames(ctx, c, o, func(i int, img *image.RGBA) error {
			p := image.NewPaletted(img.Rect, palette.Plan9)
			draw.FloydSteinberg.Draw(p, p.Rect, img, image.Point{})
			g.Image = append(g.Image, p)
			g.Delay = append(g.Delay, ticks(i+1)-ticks(i))
			return nil
		})
		if err != nil {
			return err
		}
		return gif.EncodeAll(f, &g)
	})
}
