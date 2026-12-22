//go:build ios || android

package mobile

import (
	"errors"
	"log"
	"math"
	"sync/atomic"
	"time"

	"golang.org/x/mobile/app"
	"golang.org/x/mobile/event/key"
	"golang.org/x/mobile/event/lifecycle"
	"golang.org/x/mobile/event/paint"
	"golang.org/x/mobile/event/size"
	"golang.org/x/mobile/event/touch"
	"golang.org/x/mobile/gl"
)

type metrics struct{ scale, top, right, bottom, left float64 }

var running atomic.Bool

// Run owns the process native event loop and must be called by main. Native
// linking uses cgo only on mobile; this file is excluded from all desktop builds.
func Run(options Options) error {
	if options.Create == nil {
		return errors.New("mobile: Create is required")
	}
	if !running.CompareAndSwap(false, true) {
		return errors.New("mobile: Run may only be called once")
	}
	app.Main(func(a app.App) {
		report := func(err error) {
			if err != nil {
				if options.OnError != nil {
					options.OnError(err)
				} else {
					log.Print(err)
				}
			}
		}
		c, err := newCanvas(options)
		if err != nil {
			report(err)
			return
		}
		defer c.close()
		var keyboard imeSession
		var screen *presenter
		defer keyboard.close()
		var sz size.Event
		var metrics metrics
		viewportOK := false
		pending := false
		requestPaint := func() {
			if !pending {
				pending = true
				a.Send(paint.Event{})
			}
		}
		start := time.Now()
		ready := false
		release := func() {
			if screen != nil {
				screen.release()
				screen = nil
			}
		}
		defer release()
		for event := range a.Events() {
			switch e := a.Filter(event).(type) {
			case lifecycle.Event:
				if e.Crosses(lifecycle.StageVisible) == lifecycle.CrossOn {
					ctx, _ := e.DrawContext.(gl.Context)
					if ctx == nil {
						report(errors.New("mobile: missing native GL context"))
						continue
					}
					screen, err = newPresenter(ctx)
					if err != nil {
						report(err)
						continue
					}
					if options.OnGPU != nil {
						options.OnGPU(screen.info)
					}
					report(c.activate(true))
					requestPaint()
				} else if e.Crosses(lifecycle.StageVisible) == lifecycle.CrossOff {
					keyboard.close()
					report(c.activate(false))
					release()
				}
				if e.To == lifecycle.StageDead {
					return
				}
			case size.Event:
				sz = e
				viewportOK = false
				if e.WidthPx > 0 && e.HeightPx > 0 && e.PixelsPerPt > 0 {
					metrics = nativeMetrics(float64(e.PixelsPerPt), options.Dark)
					w := int(math.Floor(float64(e.WidthPx)/metrics.scale - metrics.left - metrics.right))
					h := int(math.Floor(float64(e.HeightPx)/metrics.scale - metrics.top - metrics.bottom))
					if options.OnViewport != nil && w > 0 && h > 0 {
						options.OnViewport(Viewport{Width: w, Height: h, Scale: metrics.scale, Top: metrics.top, Right: metrics.right, Bottom: metrics.bottom, Left: metrics.left})
					}
					err := c.resize(w, h, metrics.scale)
					report(err)
					viewportOK = err == nil
					requestPaint()
				}
			case imeEvent:
				report(keyboard.apply(c, e))
				requestPaint()
			case key.Event:
				// An attached native editor also receives hardware keys. Applying
				// them here would race its authoritative document snapshots.
				if keyboard.dismiss != nil {
					continue
				}
				report(c.keyEvent(e))
				requestPaint()
			case touch.Event:
				kind := ""
				switch e.Type {
				case touch.TypeBegin:
					kind = "down"
				case touch.TypeMove:
					kind = "move"
				case touch.TypeEnd:
					kind = "up"
				}
				if kind != "" {
					report(c.touch(int64(e.Sequence), kind, float64(e.X)-metrics.left*metrics.scale, float64(e.Y)-metrics.top*metrics.scale))
					requestPaint()
				}
			case paint.Event:
				pending = false
				if !viewportOK || screen == nil || !c.active || c.surface == nil || sz.WidthPx < 1 || sz.HeightPx < 1 {
					continue
				}
				frame, err := c.render(time.Since(start))
				if err != nil {
					report(err)
					continue
				}
				if err := screen.draw(frame, sz.HeightPx, metrics, options.Dark); err != nil {
					report(err)
					continue
				}
				a.Publish()
				report(keyboard.sync(c, nativeKeyboard, a.Send))
				if !ready {
					ready = true
					if options.OnReady != nil {
						options.OnReady()
					}
				}
				if c.surface.NeedsAnimation() {
					requestPaint()
				}
			}
		}
	})
	return nil
}
