//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"context"
	"errors"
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
	ctx            context.Context
	cancel         context.CancelFunc
	native         *nativewindow.Window
	content        ContentWindowOptions
	surface        *ui.Surface
	renderer       *rendererSession
	synced         bool
	animationTick  bool
	forceMount     bool
	patchedInput   bool
	board          *clipboard.Clipboard
	frame          *image.RGBA
	dpi            int
	start          time.Time
	closed         bool
	pageDriver     func(*desktopPage) desktopPageDriver
	pages          map[*desktopPage]struct{}
	pageErr        error
	attachAccess   func(*softwareWindow)
	syncAccess     func()
	closeAccess    func()
	accessGeometry func(image.Point)
}

func (w *softwareWindow) services(h *Controller) WindowServices {
	invalidate := func() {
		if w.native != nil {
			w.native.Invalidate()
		}
	}
	return WindowServices{
		NewWebView: w.addPage,
		Context:    w.ctx, RunTask: h.taskRunner(w.ctx, invalidate),
		Invalidate: func() {
			w.forceMount = true
			invalidate()
		},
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
				if _, err := w.native.SetTitle(w.ctx, title); err == nil && w.content.Title != title {
					w.content.Title = title
					if w.syncAccess != nil {
						w.native.Invalidate()
					}
				}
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
	if w.closeAccess != nil {
		w.closeAccess()
	}
	for page := range w.pages {
		page.Destroy()
	}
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
	o := nativewindow.Options{
		PerMonitorDPI: true,
		Window:        omniwindow.WindowOptions{Title: c.Title, Width: c.Width, Height: c.Height, MinWidth: c.MinWidth, MinHeight: c.MinHeight},
		Ready: func(n *nativewindow.Window) error {
			w.native = n
			if c.RetainOnBindingChange {
				w.surface.SetBindingInvalidator(func() {
					if !w.closed {
						n.Invalidate()
					}
				})
			}
			w.renderer = w.content.configureRenderer(w.surface, func() (windowGPU, error) { return openNativeGPU(n.NativeHandle()) })
			softwareActive.Store(uint64(n.NativeHandle()))
			if c.WebView != nil {
				if _, err := w.addPage(*c.WebView); err != nil {
					return err
				}
			}
			for _, page := range c.WebViews {
				if _, err := w.addPage(page); err != nil {
					return err
				}
			}
			if err := w.mount(); err != nil {
				return err
			}
			if w.attachAccess != nil {
				w.attachAccess(w)
			}
			return nil
		},
		TextInputRect: w.inputRect,
		ShouldClose:   c.CanClose,
		NextFrame: func() (time.Duration, bool) {
			if w.synced {
				return w.surface.NextWakeupForFrame(time.Millisecond)
			}
			return w.surface.NextWakeup()
		},
		PaintTick: func(width, height int) (*image.RGBA, error) {
			w.animationTick = w.surface.NeedsAnimation()
			defer func() { w.animationTick = false }()
			return w.paint(width, height)
		},
		Direct: true,
		Paint:  w.paint,
		Event:  w.event,
	}
	o.IdleDelay = rendererIdleDelay
	o.Idle = func() {
		if w.renderer != nil {
			w.renderer.trim()
		}
	}
	return o
}
func (w *softwareWindow) mount() error {
	animation := w.animationTick
	w.animationTick = false
	c, s := w.content, w.surface
	if c.BeforeRender != nil {
		if err := c.BeforeRender(s); err != nil {
			return err
		}
	}
	patch := c.RetainOnBindingChange && !w.forceMount && s.BindingsPending()
	w.forceMount = false
	if patch {
		if err := s.FlushBindings(); err != nil {
			return err
		}
	}
	if animation && c.AnimationFrame != nil {
		return c.AnimationFrame(s)
	}
	if patch {
		s.TakeDirty()
		return nil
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

func (w *softwareWindow) scale() float64 {
	return float64(max(96, w.dpi)) / 96
}

// Use the smallest integral DIP extent covering the client. When an initial
// size was rounded up to physical pixels, recover the original DIP size.
func (w *softwareWindow) logical(px int) int {
	dpi := max(96, w.dpi)
	return (px-1)*96/dpi + 1
}

func (w *softwareWindow) paint(width, height int) (*image.RGBA, error) {
	if w.pageErr != nil {
		return nil, w.pageErr
	}
	lw, lh := w.logical(width), w.logical(height)
	if err := w.surface.Resize(lw, lh); err != nil {
		return nil, err
	}
	if err := w.surface.Advance(time.Since(w.start)); err != nil {
		return nil, err
	}
	// An input event may already have reconciled bindings in this batch.
	// Present that snapshot without immediately rebuilding it a second time.
	applied := w.patchedInput
	w.patchedInput = false
	if !applied || w.forceMount || w.animationTick || w.surface.BindingsPending() {
		if err := w.mount(); err != nil {
			return nil, err
		}
	}
	scale := w.scale()
	if len(w.pages) != 0 {
		w.surface.SyncNativeViews()
	}
	if w.syncAccess != nil {
		w.syncAccess()
	}
	if w.pageErr != nil {
		return nil, w.pageErr
	}
	bounds := image.Rect(0, 0, int(math.Ceil(float64(lw)*scale)), int(math.Ceil(float64(lh)*scale)))
	if bounds.Dx() > 16384 || bounds.Dy() > 16384 || bounds.Dx()*bounds.Dy() > 64_000_000 {
		return nil, errors.New("host: scaled frame exceeds pixel budget")
	}
	if w.frame == nil || w.frame.Bounds() != bounds {
		w.frame = image.NewRGBA(bounds)
	}
	w.renderer.prepare(time.Now())
	draw := func() error { return w.surface.RenderScaledInto(w.frame, scale, nil) }
	var direct bool
	var err error
	type windowPresenter interface {
		WithWindowFrame(int, int, func() error) (bool, error)
	}
	var target windowPresenter
	if w.renderer != nil {
		target, _ = w.renderer.device.(windowPresenter)
	}
	if target != nil {
		direct, err = target.WithWindowFrame(width, height, draw)
	} else {
		err = draw()
	}
	if err != nil {
		if !w.renderer.failed(time.Now()) || w.native == nil {
			return nil, err
		}
		w.native.Invalidate()
		return nil, nil
	}
	w.synced = direct && err == nil
	if direct {
		return nil, nil
	}
	// Fractional scaling can leave a partial DIP at the right or bottom.
	// Crop the view, retaining the reusable bitmap and its original stride.
	if width != bounds.Dx() || height != bounds.Dy() {
		return w.frame.SubImage(image.Rect(0, 0, width, height)).(*image.RGBA), nil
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
		w.patchedInput = w.content.RetainOnBindingChange && !w.forceMount && w.surface.BindingsPending()
		return w.mount()
	}
	return nil
}
func (w *softwareWindow) input(e nativewindow.Event) error {
	c, s := w.content, w.surface
	switch e.Kind {
	case "resize":
		if e.DPI > 0 {
			w.dpi = e.DPI
		}
		if e.Width > 0 && e.Height > 0 {
			if w.accessGeometry != nil {
				w.accessGeometry(image.Pt(e.Width, e.Height))
			}
			return s.Resize(w.logical(e.Width), w.logical(e.Height))
		}
	case "move-window":
		if w.accessGeometry != nil {
			w.accessGeometry(image.Point{})
		}
	case "down", "move", "up", "cancel", "leave":
		if e.Kind == "move" && e.X == -1 && e.Y == -1 {
			e.Kind = "leave"
		}
		p := ui.PointerEvent{Kind: e.Kind, X: e.X / w.scale(), Y: e.Y / w.scale(), Button: e.Button, Shift: e.Shift, Ctrl: e.Ctrl, Command: e.Command, Alt: e.Alt, Super: e.Super}
		if c.HandlePointer != nil && c.HandlePointer(p) {
			return nil
		}
		return s.Pointer(p)
	case "wheel":
		return s.Wheel(ui.WheelEvent{X: e.X / w.scale(), Y: e.Y / w.scale(), DeltaX: e.DeltaX, DeltaY: e.DeltaY})
	case "composition":
		s.SetComposition(e.Text)
	case "text":
		if s.RecordingShortcut() {
			return nil
		}
		s.SetComposition("")
		if c.HandleText != nil && c.HandleText(e.Text) {
			return nil
		}
		return s.TextInput(e.Text)
	case "key":
		k := ui.KeyEvent{Key: e.Key, Up: e.Up, Shift: e.Shift, Command: e.Command, Ctrl: e.Ctrl, Repeat: e.Repeat, Alt: e.Alt, Super: e.Super}
		if s.RecordingShortcut() {
			return s.Key(k)
		}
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
// layout, marked text and masked fields. IME placement is in client pixels.
func (w *softwareWindow) inputRect() image.Rectangle {
	state, ok := w.surface.NativeText()
	if !ok || !state.Editable {
		return image.Rectangle{}
	}
	rect, ok := w.surface.NativeTextRect(state.Selected.Location + state.Selected.Length)
	if !ok || rect.H <= 0 {
		return image.Rectangle{}
	}
	scale := w.scale()
	x, y := int(math.Round(rect.X*scale)), int(math.Floor(rect.Y*scale))
	return image.Rect(x, y, x+max(1, int(math.Ceil(rect.W*scale))), int(math.Ceil((rect.Y+rect.H)*scale)))
}
