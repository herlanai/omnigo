//go:build (windows || (linux && !android)) && (amd64 || arm64)

package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/herlanai/omnigo/internal/runtime/dispatch"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/clipboard"
	"github.com/herlanai/omnigo/omniwindow/nativewindow"
)

var softwareThread atomic.Uint64

func runSoftware(ctx context.Context, o Options) error {
	if !started.CompareAndSwap(false, true) {
		return errors.New("host: Run is single-use per process")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	softwareThread.Store(softwareThreadID())
	defer softwareThread.Store(0)
	defer softwareActive.Store(0)
	var icon image.Image
	if len(o.Icon) > 0 {
		cfg, err := png.DecodeConfig(bytes.NewReader(o.Icon))
		if err != nil || cfg.Width > 4096 || cfg.Height > 4096 {
			return errors.New("host: expected PNG icon up to 4096 by 4096")
		}
		icon, err = png.Decode(bytes.NewReader(o.Icon))
		if err != nil {
			return fmt.Errorf("host: decode icon: %w", err)
		}
	}
	board, _ := clipboard.Open(clipboard.Options{})
	if board != nil {
		defer board.Close()
	}
	h := &Controller{ctx: ctx, queue: dispatch.New(256)}
	defer h.close()
	windows := make(map[string]*softwareWindow)
	var root *nativewindow.Window
	// Workers can finish during the factory. Do not publish a mutable root
	// pointer to the wake callback until the first window has been constructed.
	h.wake = func() {}
	create := func(id string, dark bool) (*softwareWindow, nativewindow.Options, error) {
		life, cancel := context.WithCancel(ctx)
		w := &softwareWindow{ctx: life, cancel: cancel, board: board, start: time.Now()}
		c, err := o.CreateWindow(id, dark, w.services(h))
		if err != nil {
			cancel()
			return nil, nativewindow.Options{}, err
		}
		w.content, err = c.Normalize()
		if err == nil && c.WebView != nil {
			err = fmt.Errorf("%w: embedded WebView in Go content", ErrUnsupported)
		}
		if err == nil {
			w.surface, err = ui.NewSurface(w.content.Width, w.content.Height, ui.NewTheme(dark))
		}
		if err != nil {
			w.close()
			return nil, nativewindow.Options{}, err
		}
		w.surface.SetRenderer(w.content.Renderer)
		windows[id] = w
		options := w.options()
		options.Icon = icon
		options.Closing = func() { delete(windows, id); w.close() }
		return w, options, nil
	}
	h.open = func(id string, dark bool) error {
		if id == "" {
			return errors.New("host: empty content window id")
		}
		if w := windows[id]; w != nil {
			return w.activate()
		}
		_, options, err := create(id, dark)
		if err != nil {
			return err
		}
		if _, err = root.NewChild(options); err != nil {
			options.Closing()
		}
		return err
	}
	main, options, err := create(o.InitialWindow, false)
	if err != nil {
		return err
	}
	defer main.close()
	h.activate = main.activate
	options.OnInvalidate = func() {
		if h.drainBatch() {
			root.Invalidate()
		}
	}
	ready := options.Ready
	options.Ready = func(n *nativewindow.Window) error {
		if err := ready(n); err != nil {
			return err
		}
		if o.OnReady != nil {
			o.OnReady(h)
		}
		return nil
	}
	root, err = nativewindow.New(options)
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.wake = root.Invalidate
	h.mu.Unlock()
	root.Invalidate()
	err = root.Run(ctx)
	// Explicit application cancellation requests a normal shutdown, like
	// the WebView2 host. Preserve deadlines and callback or driver errors.
	if err == context.Canceled && ctx.Err() == context.Canceled {
		return nil
	}
	if err == nil && o.OnQuit != nil {
		o.OnQuit()
	}
	return err
}
