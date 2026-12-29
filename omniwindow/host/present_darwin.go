//go:build darwin && (amd64 || arm64)

package host

import (
	"github.com/ebitengine/purego"
	"structs"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// Bind each return ABI once. objc.Send[T] builds a new trampoline for
// every call, including unchanged window properties on animation ticks.
var windowDouble = sync.OnceValue(func() func(objc.ID, objc.SEL) float64 {
	var send func(objc.ID, objc.SEL) float64
	purego.RegisterLibFunc(&send, purego.RTLD_DEFAULT, "objc_msgSend")
	return send
})
var windowFlag = sync.OnceValue(func() func(objc.ID, objc.SEL) bool {
	var send func(objc.ID, objc.SEL) bool
	purego.RegisterLibFunc(&send, purego.RTLD_DEFAULT, "objc_msgSend")
	return send
})

func (w *window) visibleForPaint() bool {
	// isVisible is true for ordered windows even while the display is asleep
	// or the session is locked. In that state display links can be suspended
	// and a fallback timer would otherwise paint continuously.
	const occlusionStateVisible = 1 << 1 // NSWindowOcclusionStateVisible
	send := windowFlag()
	return send(w.native, sel("isVisible")) && !send(w.native, sel("isMiniaturized")) &&
		w.native.Send(sel("occlusionState"))&occlusionStateVisible != 0
}

func (w *window) suspendFrames() {
	w.framesSuspended = true
	w.frameDeadline = time.Time{}
	w.cadence = frameCadence{}
	if w.timer != nil {
		w.timer.Stop()
	}
	w.stopDisplayLink()
}

// A window can change occlusion during a paint or before the initial
// activation completes. Recheck on the UI queue, after those changes settle.
func (w *window) frameVisibilityChanged(h *Controller, repaint func(*window)) {
	if !w.visibleForPaint() {
		w.suspendFrames()
		return
	}
	if !w.framesSuspended || w.resumeQueued {
		return
	}
	w.resumeQueued = true
	h.control(func() {
		w.resumeQueued = false
		if windows[w.view] == w && w.framesSuspended && w.visibleForPaint() && w.resumeFrames() {
			repaint(w)
		}
	})
}

func (w *window) resumeFrames() bool {
	if !w.framesSuspended {
		return false
	}
	w.framesSuspended = false
	_, scheduled := w.surface.NextWakeup()
	return scheduled || w.pendingMount
}

// Leave AppKit in charge of the NSImageView's backing layer and native child
// views. Insert the drawable below WebKit and hide it on bitmap frames.
func (w *window) drawableLayer(scale float64) objc.ID {
	if w.metalLayer == 0 {
		cls := objc.GetClass("CAMetalLayer")
		if cls == 0 {
			return 0
		}
		w.view.Send(sel("setWantsLayer:"), true)
		parent := w.view.Send(sel("layer"))
		if parent == 0 {
			return 0
		}
		layer := objc.ID(cls).Send(sel("layer"))
		layer.Send(sel("setFramebufferOnly:"), false)
		if objc.Send[bool](layer, sel("respondsToSelector:"), sel("setDisplaySyncEnabled:")) {
			layer.Send(sel("setDisplaySyncEnabled:"), true)
		}
		layer.Send(sel("setOpaque:"), false)
		parent.Send(sel("insertSublayer:atIndex:"), layer, uint32(0))
		w.metalLayer = layer
	}
	layer := w.metalLayer
	dim := size{W: float64(w.width) * scale, H: float64(w.height) * scale}
	if w.layerSize == dim && w.layerScale == scale {
		return layer
	}
	w.layerSize, w.layerScale = dim, scale
	layer.Send(sel("setFrame:"), objc.Send[rect](w.view, sel("bounds")))
	layer.Send(sel("setContentsScale:"), scale)
	layer.Send(sel("setDrawableSize:"), dim)
	return layer
}

func (w *window) presentControls(scale float64, h *Controller) error {
	w.renderer.prepare(time.Now())
	if w.renderer != nil && w.renderer.device != nil {
		w.idleDeadline = time.Now().Add(rendererIdleDelay)
		if w.idle == nil {
			w.idle = time.AfterFunc(rendererIdleDelay, func() {
				_, _ = h.post(h.ctx, func() error {
					// Update only the deadline during a burst of frames. The
					// timer re-arms itself on the UI thread if still active.
					if windows[w.view] != w || w.idle == nil {
						return nil
					}
					if remaining := time.Until(w.idleDeadline); remaining > 0 {
						w.idle.Reset(remaining)
						return nil
					}
					w.renderer.trim()
					w.idle = nil
					return nil
				})
			})
		}
	}
	draw := func() error { _, err := frames.pixels(w.surface, w.width, w.height, scale); return err }
	direct := false
	var err error
	if w.renderer != nil {
		if d, ok := w.renderer.device.(interface {
			WithMetalLayer(uintptr, func() error) (bool, error)
		}); ok {
			if !w.direct || w.layerScale != scale || w.layerSize.W != float64(w.width)*scale || w.layerSize.H != float64(w.height)*scale {
				transaction := objc.ID(objc.GetClass("CATransaction"))
				transaction.Send(sel("begin"))
				defer transaction.Send(sel("commit"))
				transaction.Send(sel("setDisableActions:"), true)
			}
			direct, err = d.WithMetalLayer(uintptr(w.drawableLayer(scale)), func() error {
				// Keep using an existing readback buffer when a window needs
				// snapshots. Ordinary direct frames need no CPU pixel storage.
				if frames.frame != nil && frames.frame.Rect.Dx() == int(w.layerSize.W) && frames.frame.Rect.Dy() == int(w.layerSize.H) {
					return draw()
				}
				img, e := w.surface.RenderWindow(scale)
				if e == nil {
					frames.frame = img
				}
				return e
			})
		} else {
			err = draw()
		}
	} else {
		err = draw()
	}
	if err != nil {
		if w.renderer.failed(time.Now()) {
			_, err = h.post(h.ctx, func() error {
				if windows[w.view] == w {
					return paint(w, h)
				}
				return nil
			})
		}
		return err
	}
	if windows[w.view] != w {
		return nil
	}
	if w.metalLayer != 0 && (!direct || !w.direct) {
		w.metalLayer.Send(sel("setHidden:"), !direct)
	}
	wasDirect := w.direct
	w.direct = direct
	if direct {
		if !wasDirect {
			w.view.Send(sel("setImage:"), objc.ID(0))
		}
		return nil
	}
	img, err := newFrameImage(frames.frame, w.width, w.height)
	if err != nil {
		return err
	}
	w.view.Send(sel("setImage:"), img)
	img.Send(sel("release"))
	return nil
}

func (w *window) framePeriod() time.Duration {
	// Once ticking, use the link's refresh period. This follows the view
	// between displays without querying NSScreen capabilities every frame.
	if w.displayLink != 0 && !w.lastTick.IsZero() {
		duration := windowDouble()(w.displayLink, sel("duration"))
		if duration >= 1.0/500 && duration <= 1.0/24 {
			return time.Duration(duration*float64(time.Second) + 0.5)
		}
	}
	screen := w.native.Send(sel("screen"))
	if screen != 0 && objc.Send[bool](screen, sel("respondsToSelector:"), sel("maximumFramesPerSecond")) {
		if hz := screen.Send(sel("maximumFramesPerSecond")); hz >= 24 && hz <= 500 {
			return time.Second / time.Duration(hz)
		}
	}
	return time.Second / 60
}

// Advance along the display timeline instead of accumulating timer jitter.
// Extra input paints reuse the upcoming deadline. Never replay missed frames.
type frameCadence struct {
	deadline time.Time
	period   time.Duration
}

func (c *frameCadence) delay(start, now time.Time, period time.Duration) time.Duration {
	if c.period != period || c.deadline.Before(start.Add(-period)) {
		c.period = period
		c.deadline = start.Add(period)
	} else if !c.deadline.After(start.Add(period / 4)) {
		c.deadline = c.deadline.Add(period)
	}
	return max(time.Millisecond, c.deadline.Sub(now))
}

// View display links follow monitor changes. Timers remain
// available for older systems and non-continuous wakeups.
func (w *window) startDisplayLink() bool {
	if w.displayLink != 0 {
		return true
	}
	makeLink := sel("displayLinkWithTarget:selector:")
	if !objc.Send[bool](w.view, sel("respondsToSelector:"), makeLink) {
		return false
	}
	mode, err := purego.Dlsym(purego.RTLD_DEFAULT, "NSRunLoopCommonModes")
	if err != nil {
		return false
	}
	// CoreFoundation identifies its common-modes sentinel by address.
	// Load the exported pointer, not an NSString with the same spelling.
	var modes objc.ID
	var copyPointer func(*objc.ID, uintptr, uintptr) uintptr
	purego.RegisterLibFunc(&copyPointer, purego.RTLD_DEFAULT, "memcpy")
	copyPointer(&modes, mode, unsafe.Sizeof(modes))
	if modes == 0 {
		return false
	}
	link := w.view.Send(makeLink, w.view, sel("omniDisplayTick:"))
	if link == 0 {
		return false
	}

	w.displayLink = link.Send(sel("retain"))
	if objc.Send[bool](link, sel("respondsToSelector:"), sel("setPreferredFrameRateRange:")) {
		type frameRateRange struct {
			_                   structs.HostLayout
			Min, Max, Preferred float32
		}
		period := w.framePeriod()
		hz := float32((time.Second + period/2) / period)
		link.Send(sel("setPreferredFrameRateRange:"), frameRateRange{Min: min(60, hz), Max: hz, Preferred: hz})
	}
	loop := objc.ID(objc.GetClass("NSRunLoop")).Send(sel("mainRunLoop"))
	link.Send(sel("addToRunLoop:forMode:"), loop, modes)
	return true
}

func (w *window) stopDisplayLink() {
	if link := w.displayLink; link != 0 {
		w.displayLink = 0
		w.lastTick = time.Time{}
		link.Send(sel("invalidate"))
		link.Send(sel("release"))
	}
}
