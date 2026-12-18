package media

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/herlanai/omnigo/omniui/plugins/motion/internal/ffmpeg"
)

// VideoReader decodes a local clip one frame at a time. Own a reader per
// layer per goroutine. Close stops the decoder even if the clip was truncated.
type VideoReader struct {
	path               string
	width, height, fps int
	options            Options
	cmd                *exec.Cmd
	stdout             io.ReadCloser
	log                ffmpeg.Log
	cancel             context.CancelFunc
	current            *image.NRGBA
	index              int
	closed             bool
}

// OpenVideo is lazy. The first Frame call starts FFmpeg. As with LoadClip,
// use trusted local files and an explicit output frame rate.
func OpenVideo(path string, width, height, fps int, o Options) (*VideoReader, error) {
	if width < 1 || width > 8192 || height < 1 || height > 8192 || width*height > 16<<20 || fps < 1 || fps > 240 {
		return nil, errors.New("motion: invalid video format")
	}
	name, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	stat, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() {
		return nil, errors.New("motion: expected regular file")
	}
	return &VideoReader{path: name, width: width, height: height, fps: fps, options: o, index: -1}, nil
}

func (v *VideoReader) start(index int) error {
	ctx, cancel := context.WithCancel(context.Background())
	// Trim after fps conversion to preserve the same frame on backwards seeks
	// even when input timestamps are variable or keyframes are sparse.
	filter := fmt.Sprintf("fps=%d,trim=start_frame=%d,scale=%d:%d", v.fps, index, v.width, v.height)
	cmd := ffmpeg.Command(ctx, v.options.FFmpeg, "-protocol_whitelist", "file", "-i", v.path, "-an", "-vf", filter, "-fps_mode", "passthrough", "-pix_fmt", "rgba", "-f", "rawvideo", "pipe:1")
	v.log.Reset()
	cmd.Stderr = &v.log
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return err
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return err
	}
	v.cmd, v.stdout, v.cancel = cmd, stdout, cancel
	v.index = index - 1
	return nil
}
func (v *VideoReader) stop(abort bool) error {
	if v.cmd == nil {
		return nil
	}
	if abort {
		v.cancel()
	}
	err := v.cmd.Wait()
	v.cancel()
	v.cmd = nil
	v.stdout = nil
	v.cancel = nil
	v.index = -1
	if abort {
		return nil
	}
	return err
}
func (v *VideoReader) Close() error {
	v.closed = true
	v.current = nil
	return v.stop(true)
}

// Frame returns borrowed pixels valid until the next different index. Use
// directly as Layer.Bitmap. Rewinding restarts decoding and skips earlier frames.
func (v *VideoReader) Frame(ctx context.Context, index int) (image.Image, error) {
	if v.closed || index < 0 || index >= 86400*v.fps {
		return nil, errors.New("motion: invalid video frame or closed reader")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if index < v.index || index-v.index > 90 {
		v.stop(true)
	}
	if v.cmd == nil {
		if err := v.start(index); err != nil {
			return nil, err
		}
	}
	if v.current == nil {
		v.current = image.NewNRGBA(image.Rect(0, 0, v.width, v.height))
	}
	if index == v.index {
		return v.current, nil
	}
	interrupt := context.AfterFunc(ctx, v.cancel)
	for v.index < index {
		if _, err := io.ReadFull(v.stdout, v.current.Pix); err != nil {
			interrupt()
			cause := v.stop(ctx.Err() != nil)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if cause != nil {
				return nil, ffmpeg.Error(ctx, cause, &v.log)
			}
			return nil, err
		}
		v.index++
	}
	if !interrupt() || ctx.Err() != nil {
		v.stop(true)
		return nil, ctx.Err()
	}
	return v.current, nil
}
