package nativewindow

import (
	"context"
	"errors"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/herlanai/omnigo/internal/runtime/dispatch"
	"github.com/herlanai/omnigo/omniwindow"
)

type fakeBackend struct {
	events                [][]Event
	closed, wakes, frames int
	timeouts              []int
	beforeNext            func(int)
}

func (b *fakeBackend) next(timeout int) ([]Event, error) {
	b.timeouts = append(b.timeouts, timeout)
	if b.beforeNext != nil {
		b.beforeNext(timeout)
	}
	if len(b.events) == 0 {
		return []Event{{Kind: "close"}}, nil
	}
	e := b.events[0]
	b.events = b.events[1:]
	return e, nil
}
func (b *fakeBackend) present(*image.RGBA) error { b.frames++; return nil }
func (b *fakeBackend) wake()                     { b.wakes++ }
func (b *fakeBackend) close()                    { b.closed++ }
func TestLoopResizeDispatchAndResourceLifetime(t *testing.T) {
	b := &fakeBackend{events: [][]Event{{{Kind: "resize", Width: 400, Height: 200}}, {{Kind: "close"}}}}
	changes := 0
	var done <-chan error
	var sizes []image.Point
	w, _ := New(Options{Window: omniwindow.WindowOptions{Width: 200, Height: 100}, Ready: func(w *Window) error {
		var err error
		done, err = w.Post(context.Background(), func() error { changes++; return nil })
		return err
	}, Paint: func(w, h int) (*image.RGBA, error) {
		sizes = append(sizes, image.Pt(w, h))
		return image.NewRGBA(image.Rect(0, 0, w, h)), nil
	}})
	err := w.run(context.Background(), func(omniwindow.WindowOptions) (backend, error) { return b, nil })
	if err != nil || changes != 1 || <-done != nil || b.closed != 1 || b.frames != 2 || sizes[1] != image.Pt(400, 200) {
		t.Fatalf("err=%v changes=%d backend=%+v sizes=%v", err, changes, b, sizes)
	}
	if _, err = w.Post(context.Background(), func() error { return nil }); !errors.Is(err, dispatch.ErrClosed) {
		t.Fatal(err)
	}
	if err = w.Run(context.Background()); err == nil {
		t.Fatal("reused native lifecycle")
	}
}
func TestCancellationAndFailedPaintReleaseBackend(t *testing.T) {
	for _, cancelNow := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		b := &fakeBackend{}
		want := errors.New("paint failed")
		w, _ := New(Options{Ready: func(*Window) error {
			if cancelNow {
				cancel()
			}
			return nil
		}, Paint: func(int, int) (*image.RGBA, error) { return nil, want }})
		err := w.run(ctx, func(omniwindow.WindowOptions) (backend, error) { return b, nil })
		cancel()
		if cancelNow {
			want = context.Canceled
		}
		if !errors.Is(err, want) || b.closed != 1 {
			t.Fatalf("%v %+v", err, b)
		}
	}
}
func TestTimerAndIdleWait(t *testing.T) {
	b := &fakeBackend{events: [][]Event{nil, {{Kind: "close"}}}}
	now := time.Unix(0, 0)
	b.beforeNext = func(wait int) {
		if wait > 0 {
			now = now.Add(time.Duration(wait) * time.Millisecond)
		}
	}
	ticks := 0
	w, _ := New(Options{NextFrame: func() (time.Duration, bool) { return 7 * time.Millisecond, ticks == 0 }, Tick: func() error { ticks++; return nil }})
	w.now = func() time.Time { return now }
	if err := w.run(context.Background(), func(omniwindow.WindowOptions) (backend, error) { return b, nil }); err != nil {
		t.Fatal(err)
	}
	if ticks != 1 || b.timeouts[0] != 7 || b.timeouts[1] != -1 {
		t.Fatalf("ticks=%d waits=%v", ticks, b.timeouts)
	}
}
func TestNativeOptionsAndPixelBounds(t *testing.T) {
	for _, o := range []omniwindow.WindowOptions{{URL: "/"}, {TitleBarStyle: omniwindow.TitleBarHiddenInset}, {Width: 20000}, {TrafficLightPosition: &omniwindow.Point{X: 12, Y: 11}}} {
		if _, err := New(Options{Window: o}); err == nil {
			t.Fatal("unsupported options silently accepted", o)
		}
	}
	source := image.NewRGBA(image.Rect(2, 3, 4, 5))
	source.SetRGBA(3, 4, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	pixel := make([]byte, 4)
	bgra(pixel, source.SubImage(image.Rect(3, 4, 4, 5)).(*image.RGBA))
	if string(pixel) != string([]byte{30, 20, 10, 255}) {
		t.Fatal(pixel)
	}
}
func TestUTF16Input(t *testing.T) {
	var d utf16Input
	if d.feed(0xd83d) != "" || d.feed(0xde00) != "😀" || d.feed('A') != "A" || d.feed(13) != "" || d.feed(0xdc00) != "�" {
		t.Fatal("invalid UTF-16 handling")
	}
}

func TestIdleTrimsOnceWithoutPainting(t *testing.T) {
	b := &fakeBackend{}
	calls := 0
	w, err := New(Options{IdleDelay: 30 * time.Second, Idle: func() { calls++ }, Paint: func(width, height int) (*image.RGBA, error) {
		return image.NewRGBA(image.Rect(0, 0, width, height)), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	w.driver = b
	w.frame = frameState{width: 64, height: 64, dirty: true}
	now := time.Unix(10, 0)
	for _, sec := range []int{0, 20, 30, 50, 80} {
		if sec == 20 {
			w.frame.dirty = true
		}
		if err := w.renderFrame(now.Add(time.Duration(sec) * time.Second)); err != nil {
			t.Fatal(err)
		}
		if sec == 30 && w.frameTimeout(now.Add(30*time.Second)) != 20000 {
			t.Fatal("idle deadline not refreshed")
		}
	}
	if b.frames != 2 || calls != 1 || w.frameTimeout(now.Add(80*time.Second)) != -1 {
		t.Fatal(b.frames, calls)
	}
}

func TestFrameTickPreservesInputDamage(t *testing.T) {
	now := time.Unix(1, 0)
	var full, ticks int
	w := Window{frame: frameState{width: 50, height: 50}, options: Options{Direct: true,
		Paint:     func(int, int) (*image.RGBA, error) { full++; return nil, nil },
		PaintTick: func(int, int) (*image.RGBA, error) { ticks++; return nil, nil }}}
	for _, dirty := range []bool{false, true, false} {
		w.frame.dirty = dirty
		w.frame.due = now
		if err := w.renderFrame(now); err != nil {
			t.Fatal(err)
		}
	}
	if full != 1 || ticks != 2 {
		t.Fatal(full, ticks)
	}
}
