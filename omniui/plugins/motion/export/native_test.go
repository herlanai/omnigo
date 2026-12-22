package export

import (
	"bytes"
	"context"
	"errors"
	"github.com/herlanai/omnigo/omniui/plugins/motion/media"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNativeVideo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.mp4")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := NativeVideo(ctx, movie(), path, Options{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "original" {
		t.Fatal("replaced on cancel")
	}
	if encodeNative == nil {
		if !errors.Is(NativeVideo(t.Context(), movie(), path, Options{}), ErrNativeVideoUnavailable) {
			t.Fatal("no host")
		}
		return
	}
	if os.Getenv("OMNIGO_NATIVE_VIDEO_TEST") != "1" {
		t.Skip("set OMNIGO_NATIVE_VIDEO_TEST=1 for AVFoundation integration")
	}
	ctx, cancel = context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	c := movie()
	c.Width, c.Height = 320, 180
	interrupted, stop := context.WithCancel(ctx)
	defer stop()
	if err := NativeVideo(interrupted, c, path, Options{Progress: func(done, total int) {
		if done == 2 {
			stop()
		}
	}}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "original" {
		t.Fatal("partial movie published")
	}
	if err := NativeVideo(ctx, c, path, Options{Workers: 2}); err != nil {
		t.Fatal(err)
	}
	still, err := media.NativeFrame(ctx, path, time.Second/2, 160, 90)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := still.At(40, 40).RGBA()
	if still.Rect.Dx() != 160 || still.Rect.Dy() != 90 || r>>8 < 100 || r>>8 > 140 || g>>8 > 14 || b>>8 > 14 {
		t.Fatalf("wrong decoded frame at 0.5s: %v R%d G%d B%d", still.Rect, r>>8, g>>8, b>>8)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte("avc1")) || !bytes.Contains(data, []byte("mdat")) || !bytes.Contains(data, []byte("moov")) {
		t.Fatal("invalid MP4", err)
	}
}
