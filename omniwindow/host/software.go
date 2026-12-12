//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"context"
	"image"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/herlanai/omnigo/internal/runtime/dispatch"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow"
	"github.com/herlanai/omnigo/omniwindow/clipboard"
	"github.com/herlanai/omnigo/omniwindow/nativewindow"
)

var softwareActive atomic.Uint64

// softwareWindow owns one Surface and its native presentation buffer.
// All state except the controller queue is confined to the event loop.
type softwareWindow struct {
	ctx     context.Context
	cancel  context.CancelFunc
	native  *nativewindow.Window
	content ContentWindowOptions
	surface *ui.Surface
	board   *clipboard.Clipboard
	frame   *image.RGBA
	start   time.Time
	closed  bool
}

func (w *softwareWindow) services(h *Controller) WindowServices {
	invalidate := func() {
		if w.native != nil {
			w.native.Invalidate()
		}
	}
	return WindowServices{
		Context: w.ctx, Invalidate: invalidate, RunTask: h.taskRunner(w.ctx, invalidate),
		NativeHandle: func() uintptr {
			if w.native != nil {
				return w.native.NativeHandle()
			}
			return 0
		},
		Show: func() {
			if w.native != nil {
				_, _ = w.native.Show(w.ctx)
			}
		},
		Close: func() {
			if w.native != nil {
				_, _ = w.native.Close(w.ctx)
			}
		},
		SetTitle: func(title string) {
			if w.native != nil {
				_, _ = w.native.SetTitle(w.ctx, title)
			}
		},
		WriteClipboard: func(text string) bool {
			return w.board != nil && w.ctx.Err() == nil && w.board.WriteText(w.ctx, text) == nil
		},
	}
}
func (w *softwareWindow) activate() error {
	if w.native == nil {
		return dispatch.ErrClosed
	}
	if _, err := w.native.Show(w.ctx); err != nil {
		return err
	}
	_, err := w.native.Focus(w.ctx)
	return err
}
func (w *softwareWindow) close() {
	if w.closed {
		return
	}
	w.closed = true
	w.cancel()
	if w.native != nil {
		softwareActive.CompareAndSwap(uint64(w.native.NativeHandle()), 0)
	}
	if w.surface != nil {
		defer w.surface.Close()
	}
	w.frame = nil
	w.content.close()
	w.native = nil
}
func (w *softwareWindow) options() nativewindow.Options {
	c := w.content
	return nativewindow.Options{
		Window: omniwindow.WindowOptions{Title: c.Title, Width: c.Width, Height: c.Height, MinWidth: c.MinWidth, MinHeight: c.MinHeight},
		Ready: func(n *nativewindow.Window) error {
			w.native = n
			softwareActive.Store(uint64(n.NativeHandle()))
			return w.mount()
		},
		TextInputRect: w.inputRect,
		ShouldClose:   c.CanClose,
		NextFrame:     w.surface.NextWakeup,
		Paint:         w.paint,
		Event:         w.event,
	}
}
func (w *softwareWindow) mount() error {
	c, s := w.content, w.surface
	if c.BeforeRender != nil {
		if err := c.BeforeRender(s); err != nil {
			return err
		}
	}
	if err := s.Mount(c.View()); err != nil {
		return err
	}
	if c.AfterMount != nil {
		c.AfterMount(s)
	}
	s.TakeDirty()
	return nil
}
func (w *softwareWindow) paint(width, height int) (*image.RGBA, error) {
	if err := w.surface.Resize(width, height); err != nil {
		return nil, err
	}
	if err := w.surface.Advance(time.Since(w.start)); err != nil {
		return nil, err
	}
	if err := w.mount(); err != nil {
		return nil, err
	}
	bounds := image.Rect(0, 0, width, height)
	if w.frame == nil || w.frame.Bounds() != bounds {
		w.frame = image.NewRGBA(bounds)
	}
	if err := w.surface.RenderScaledInto(w.frame, 1, nil); err != nil {
		return nil, err
	}
	return w.frame, nil
}
func (w *softwareWindow) event(e nativewindow.Event) error {
	if err := w.surface.Advance(time.Since(w.start)); err != nil {
		return err
	}
	if err := w.input(e); err != nil {
		return err
	}
	// A batch may contain several keystrokes or clicks. Refresh captured values
	// before the next event, while deferring rasterization to the frame boundary.
	if w.surface.TakeDirty() || e.Kind == "up" || e.Kind == "text" || e.Kind == "key" {
		return w.mount()
	}
	return nil
}
func (w *softwareWindow) input(e nativewindow.Event) error {
	c, s := w.content, w.surface
	switch e.Kind {
	case "resize":
		if e.Width > 0 && e.Height > 0 {
			return s.Resize(e.Width, e.Height)
		}
	case "down", "move", "up", "cancel", "leave":
		if e.Kind == "move" && e.X == -1 && e.Y == -1 {
			e.Kind = "leave"
		}
		p := ui.PointerEvent{Kind: e.Kind, X: e.X, Y: e.Y, Button: e.Button, Shift: e.Shift, Ctrl: e.Ctrl, Command: e.Command, Alt: e.Alt, Super: e.Super}
		if c.HandlePointer != nil && c.HandlePointer(p) {
			return nil
		}
		return s.Pointer(p)
	case "wheel":
		return s.Wheel(ui.WheelEvent{X: e.X, Y: e.Y, DeltaX: e.DeltaX, DeltaY: e.DeltaY})
	case "composition":
		s.SetComposition(e.Text)
	case "text":
		s.SetComposition("")
		if c.HandleText != nil && c.HandleText(e.Text) {
			return nil
		}
		return s.TextInput(e.Text)
	case "key":
		k := ui.KeyEvent{Key: e.Key, Up: e.Up, Shift: e.Shift, Command: e.Command, Ctrl: e.Ctrl, Repeat: e.Repeat, Alt: e.Alt, Super: e.Super}
		if c.HandleKey != nil && c.HandleKey(k) {
			return nil
		}
		if !e.Up && e.Command && !e.Alt && w.board != nil {
			switch strings.ToUpper(e.Key) {
			case "V":
				if text, err := w.board.ReadText(w.ctx); err == nil {
					return s.Paste(text)
				}
				return nil
			case "C", "X":
				if text, ok := s.CopySelection(); ok && w.board.WriteText(w.ctx, text) == nil && strings.EqualFold(e.Key, "X") {
					_, _, err := s.CutSelection()
					return err
				}
				return nil
			}
		}
		return s.Key(k)
	case "blur":
		if w.native != nil {
			softwareActive.CompareAndSwap(uint64(w.native.NativeHandle()), 0)
		}
		s.SetActive(false)
		s.SetComposition("")
		s.DismissTooltips()
		return s.Pointer(ui.PointerEvent{Kind: "cancel"})
	case "focus":
		if w.native != nil {
			softwareActive.Store(uint64(w.native.NativeHandle()))
		}
		s.SetActive(true)
	}
	return nil
}

// NativeTextRect uses UTF-16 offsets and accounts for scrolling, multiline
// layout, marked text and masked fields. The software host draws at 1:1.
func (w *softwareWindow) inputRect() image.Rectangle {
	state, ok := w.surface.NativeText()
	if !ok || !state.Editable {
		return image.Rectangle{}
	}
	rect, ok := w.surface.NativeTextRect(state.Selected.Location + state.Selected.Length)
	if !ok || rect.H <= 0 {
		return image.Rectangle{}
	}
	x, y := int(math.Round(rect.X)), int(math.Floor(rect.Y))
	return image.Rect(x, y, x+max(1, int(math.Ceil(rect.W))), int(math.Ceil(rect.Y+rect.H)))
}
