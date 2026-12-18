// Package ffmpeg configures child processes and bounds diagnostic output.
package ffmpeg

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	if name == "" {
		name = os.Getenv("MOTION_FFMPEG")
	}
	if name == "" {
		name = "ffmpeg"
	}
	return exec.CommandContext(ctx, name, append([]string{"-nostdin", "-loglevel", "error"}, args...)...)
}

type Log struct{ bytes.Buffer }

func (b *Log) Write(p []byte) (int, error) {
	if n := min(len(p), 4096-b.Len()); n > 0 {
		b.Buffer.Write(p[:n])
	}
	return len(p), nil
}
func Error(ctx context.Context, err error, log *Log) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		return nil
	}
	return fmt.Errorf("motion: FFmpeg: %w %s", err, strings.TrimSpace(log.String()))
}
