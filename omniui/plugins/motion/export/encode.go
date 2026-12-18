package export

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/internal/ffmpeg"
	"github.com/herlanai/omnigo/omniui/plugins/motion/internal/output"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

// Video encodes H.264/AAC MP4 or MOV, or VP9/Opus WebM. Transparent pixels
// composite over black. Audio is trimmed or padded to the video duration.
func Video(ctx context.Context, c timeline.Composition, path string, o Options) error {
	r, err := timeline.NewRenderer(c)
	if err != nil {
		return err
	}
	frames := r.Len()
	r.Close()
	if err := (timeline.VideoSize{Width: c.Width, Height: c.Height}).Validate(); err != nil {
		return err
	}
	video, sound := "libx264", "aac"
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov":
	case ".webm":
		video, sound = "libvpx-vp9", "libopus"
	default:
		return errors.New("motion: expected MP4, MOV or WebM extension")
	}
	return output.File(ctx, path, func(f *os.File) error {
		args := []string{"-y", "-f", "rawvideo", "-pixel_format", "rgba", "-video_size", fmt.Sprintf("%dx%d", c.Width, c.Height), "-framerate", strconv.Itoa(c.FPS), "-i", "pipe:0"}
		if len(c.Sound.Samples) > 0 {
			temp, err := os.CreateTemp(filepath.Dir(f.Name()), ".motion-*.wav")
			if err != nil {
				return err
			}
			defer os.Remove(temp.Name())
			err = c.Sound.WriteWAV(ctx, temp)
			closeErr := temp.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			count := (int64(frames)*audio.SampleRate + int64(c.FPS/2)) / int64(c.FPS)
			args = append(args, "-i", temp.Name(), "-af", fmt.Sprintf("apad,atrim=end_sample=%d", count), "-c:a", sound, "-b:a", "160k")
		}
		args = append(args, "-c:v", video, "-pix_fmt", "yuv420p")
		if video == "libx264" {
			args = append(args, "-crf", "17", "-movflags", "+faststart")
		} else {
			args = append(args, "-crf", "26", "-b:v", "0", "-row-mt", "1")
		}
		child, cancel := context.WithCancel(ctx)
		defer cancel()
		cmd := ffmpeg.Command(child, o.FFmpeg, append(args, f.Name())...)
		var log ffmpeg.Log
		cmd.Stderr = &log
		in, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		if err = cmd.Start(); err != nil {
			return ffmpeg.Error(ctx, err, &log)
		}
		defer func() {
			if cmd.ProcessState == nil {
				cancel()
				in.Close()
				cmd.Wait()
			}
		}()
		var pipeErr error
		err = Frames(ctx, c, o, func(_ int, img *image.RGBA) error { _, pipeErr = in.Write(img.Pix); return pipeErr })
		in.Close()
		if err != nil && pipeErr == nil {
			cancel()
		}
		waitErr := cmd.Wait()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if pipeErr == nil && err != nil {
			return err
		}
		if waitErr != nil {
			return ffmpeg.Error(ctx, waitErr, &log)
		}
		if err != nil {
			return err
		}
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if info.Size() == 0 {
			return errors.New("motion: empty video output")
		}
		return nil
	})
}

// Audio exports stereo WAV in Go or uses FFmpeg for MP3, AAC and M4A.
func Audio(ctx context.Context, s audio.Sound, path string, o Options) error {
	codec := "aac"
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		return audio.WAV(ctx, s, path)
	case ".mp3":
		codec = "libmp3lame"
	case ".aac", ".m4a":
	default:
		return errors.New("motion: expected WAV, MP3, AAC or M4A extension")
	}
	return output.File(ctx, path, func(f *os.File) error {
		cmd := ffmpeg.Command(ctx, o.FFmpeg, "-y", "-f", "wav", "-i", "pipe:0", "-c:a", codec, "-b:a", "192k", f.Name())
		var log ffmpeg.Log
		cmd.Stderr = &log
		in, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		if err = cmd.Start(); err != nil {
			return ffmpeg.Error(ctx, err, &log)
		}
		writeErr := s.WriteWAV(ctx, in)
		in.Close()
		err = cmd.Wait()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if writeErr != nil && log.Len() == 0 {
			return writeErr
		}
		if err != nil {
			return ffmpeg.Error(ctx, err, &log)
		}
		return writeErr
	})
}
