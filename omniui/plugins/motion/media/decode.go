// Package media reads local audio, video and caption files.
package media

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/internal/ffmpeg"
)

// Options selects the decoder executable. Empty uses MOTION_FFMPEG or PATH.
type Options struct{ FFmpeg string }

// decode accepts trusted local media files. Cap output before storing it in Go.
func decode(ctx context.Context, path string, o Options, limit int, args ...string) ([]byte, error) {
	file, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("motion: expected regular media file")
	}
	args = append([]string{"-protocol_whitelist", "file", "-i", file}, args...)
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := ffmpeg.Command(child, o.FFmpeg, append(args, "pipe:1")...)
	var log ffmpeg.Log
	cmd.Stderr = &log
	stream, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, ffmpeg.Error(ctx, err, &log)
	}
	data, err := io.ReadAll(io.LimitReader(stream, int64(limit)+1))
	if len(data) > limit || err != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("motion: decoded clip exceeds budget")
	}
	if waitErr != nil {
		return nil, ffmpeg.Error(ctx, waitErr, &log)
	}
	if len(data) == 0 {
		return nil, errors.New("motion: empty media")
	}
	return data, nil
}

// LoadAudio decodes up to 128 MiB of 48 kHz float stereo.
func LoadAudio(ctx context.Context, path string, o Options) (audio.Sound, error) {
	data, err := decode(ctx, path, o, 128<<20, "-vn", "-ar", strconv.Itoa(audio.SampleRate), "-ac", "2", "-f", "f32le")
	if err != nil {
		return audio.Sound{}, err
	}
	if len(data)%8 != 0 {
		return audio.Sound{}, errors.New("motion: partial audio sample")
	}
	out := audio.Sound{Samples: make([]float32, len(data)/4)}
	for i := range out.Samples {
		out.Samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:]))
	}
	return out, nil
}

// LoadClip preloads a short clip at a fixed size and frame rate (128 MiB max).
// Returned images share read-only pixel storage. Use LoadAudio separately.
func LoadClip(ctx context.Context, path string, width, height, fps int, o Options) ([]*image.NRGBA, error) {
	if width < 1 || width > 8192 || height < 1 || height > 8192 || fps < 1 || fps > 240 {
		return nil, errors.New("motion: invalid clip format")
	}
	size := width * height * 4
	data, err := decode(ctx, path, o, min(128<<20, size*4096), "-an", "-vf", fmt.Sprintf("fps=%d,scale=%d:%d", fps, width, height), "-pix_fmt", "rgba", "-f", "rawvideo")
	if err != nil {
		return nil, err
	}
	if len(data)%size != 0 {
		return nil, errors.New("motion: partial frame")
	}
	frames := make([]*image.NRGBA, len(data)/size)
	for i := range frames {
		frames[i] = &image.NRGBA{Pix: data[:size:size], Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
		data = data[size:]
	}
	return frames, nil
}
