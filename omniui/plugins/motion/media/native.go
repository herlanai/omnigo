package media

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var ErrNativeFrameUnavailable = errors.New("motion: native frame decoding unavailable")
var nativeFrame func(context.Context, string, time.Duration, int, int) (*image.RGBA, error)

// NativeFrame extracts an oriented still at the requested playback time from
// a trusted local MP4 or MOV on macOS. Width and height bound the aspect-fit
// output. Run on a worker. Cancellation is checked around native decoding,
// which may itself block. For sequential playback prefer a streaming decoder.
func NativeFrame(ctx context.Context, path string, at time.Duration, width, height int) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if width < 1 || width > 8192 || height < 1 || height > 8192 || width*height > 16000000 || at < 0 {
		return nil, errors.New("motion: invalid frame or pixel budget")
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mov", ".mp4", ".m4v":
	default:
		return nil, errors.New("motion: expected local movie")
	}
	if nativeFrame == nil {
		return nil, ErrNativeFrameUnavailable
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("motion: expected regular movie file")
	}
	return nativeFrame(ctx, path, at, width, height)
}
