package media

import (
	"context"
	"errors"
	"testing"
)

func TestNativeFrameGuards(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := NativeFrame(ctx, "movie.mp4", 0, 320, 180); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := NativeFrame(t.Context(), "movie.mp4", 0, 8000, 8000); err == nil {
		t.Fatal("unbounded image")
	}
	if _, err := NativeFrame(t.Context(), "movie.m3u8", 0, 256, 256); err == nil {
		t.Fatal("accepted playlist")
	}
}
