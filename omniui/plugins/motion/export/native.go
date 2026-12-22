package export

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

var ErrNativeVideoUnavailable = errors.New("motion: native video encoder unavailable")

// NativeVideo exports silent H.264 MP4 using AVFoundation on macOS without
// starting FFmpeg. It is a blocking worker operation. Supply a deadline for
// long exports. Use Video for audio tracks and other containers.
func NativeVideo(ctx context.Context, c timeline.Composition, path string, o Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(path), ".mp4") || len(c.Sound.Samples) > 0 {
		return errors.New("motion: native export requires a silent MP4")
	}
	if err := (timeline.VideoSize{Width: c.Width, Height: c.Height}).Validate(); err != nil {
		return err
	}
	r, err := timeline.NewRenderer(c)
	if err != nil {
		return err
	}
	frames := r.Len()
	r.Close()
	if encodeNative == nil {
		return ErrNativeVideoUnavailable
	}
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	// AVAssetWriter requires a nonexistent file. Keep the entire operation in
	// a private directory on the destination volume until finalization succeeds.
	tmp, err := os.MkdirTemp(dir, ".motion-native-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	name := filepath.Join(tmp, "film.mp4")
	if err = encodeNative(ctx, c, name, o, frames); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return errors.New("motion: empty native video")
	}
	return os.Rename(name, path)
}

var encodeNative func(context.Context, timeline.Composition, string, Options, int) error
