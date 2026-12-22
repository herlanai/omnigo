//go:build js && wasm

package browser

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"
	"syscall/js"
	"time"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Run blocks until cancellation or a rendering error. Call it from main,
// never from a JS event callback. It leaves the canvas owned by the caller.
func Run(ctx context.Context, o Options) (err error) {
	if o.View == nil || ctx == nil {
		return errors.New("browser: View and context required")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("browser: %v", p)
		}
	}()
	window := js.Global()
	doc := window.Get("document")
	canvas := doc.Call("getElementById", o.CanvasID)
	if !canvas.Truthy() || canvas.Get("tagName").String() != "CANVAS" {
		return errors.New("browser: canvas not found")
	}
	var output presenter
	defer output.close()
	if err = output.open(canvas, o); err != nil {
		return err
	}
	s, err := ui.NewSurface(1, 1, ui.NewTheme(o.Dark))
	if err != nil {
		return err
	}
	defer s.Close()
	// Browser text services (including IME and paste) require an editable DOM node.
	input := doc.Call("createElement", "textarea")
	input.Get("style").Set("cssText", "position:fixed;opacity:0;pointer-events:none;left:0;top:0;width:1px;height:1px")
	input.Set("tabIndex", -1)
	input.Call("setAttribute", "aria-label", "Text input")
	doc.Get("body").Call("appendChild", input)
	defer input.Call("remove")
	focus := func() {
		target := canvas
		if _, ok := s.NativeText(); ok {
			target = input
		}
		if !doc.Get("activeElement").Equal(target) {
			target.Call("focus", map[string]any{"preventScroll": true})
		}
	}
	oldTab := canvas.Call("getAttribute", "tabindex")
	canvas.Set("tabIndex", 0)
	defer func() {
		if oldTab.IsNull() {
			canvas.Call("removeAttribute", "tabindex")
		} else {
			canvas.Call("setAttribute", "tabindex", oldTab)
		}
	}()
	var cleanup []func()
	var frame, timer js.Func
	var pending, timeout int
	var stopped, lost, ready bool
	failure := make(chan error, 1)
	defer func() {
		stopped = true
		if pending != 0 {
			window.Call("cancelAnimationFrame", pending)
		}
		if timeout != 0 {
			window.Call("clearTimeout", timeout)
		}
		for _, release := range cleanup {
			release()
		}
	}()
	callback := func(handle func(js.Value) error) js.Func {
		fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
			if stopped {
				return nil
			}
			var e js.Value
			if len(args) > 0 {
				e = args[0]
			}
			defer func() {
				if p := recover(); p != nil {
					stopped = true
					failure <- fmt.Errorf("browser event: %v", p)
				}
			}()
			if err := handle(e); err != nil {
				stopped = true
				failure <- err
			}
			return nil
		})
		cleanup = append(cleanup, fn.Release)
		return fn
	}
	listen := func(node js.Value, name string, handle func(js.Value) error) {
		fn := callback(handle)
		node.Call("addEventListener", name, fn)
		cleanup = append(cleanup, func() { node.Call("removeEventListener", name, fn) })
	}
	invalidate := func() {
		if stopped || lost || pending != 0 {
			return
		}
		if timeout != 0 {
			window.Call("clearTimeout", timeout)
			timeout = 0
		}
		pending = window.Call("requestAnimationFrame", frame).Int()
	}
	timer = callback(func(js.Value) error { timeout = 0; invalidate(); return nil })
	start := time.Now()
	var bitmap *image.RGBA
	frame = callback(func(js.Value) error {
		pending = 0
		w, h := canvas.Get("clientWidth").Int(), canvas.Get("clientHeight").Int()
		if w == 0 || h == 0 || lost {
			return nil
		}
		width, height, scale, err := viewport(w, h, window.Get("devicePixelRatio").Float())
		if err != nil {
			return err
		}
		if bitmap == nil || bitmap.Rect.Dx() != width || bitmap.Rect.Dy() != height {
			canvas.Set("width", width)
			canvas.Set("height", height)
			bitmap = image.NewRGBA(image.Rect(0, 0, width, height))
		}
		if err = s.Resize(w, h); err != nil {
			return err
		}
		now := time.Since(start)
		if err = s.Advance(now); err != nil {
			return err
		}
		if err = s.Mount(o.View()); err != nil {
			return err
		}
		if err = s.RenderScaledInto(bitmap, scale, nil); err != nil {
			return err
		}
		output.draw(width, height, bitmap.Pix, now.Seconds())
		if !ready {
			ready = true
			if o.Ready != nil {
				o.Ready(invalidate)
			}
		}
		if delay, ok := s.NextWakeup(); ok && pending == 0 {
			if delay <= time.Second/60 {
				invalidate()
			} else {
				timeout = window.Call("setTimeout", timer, max(1, delay.Milliseconds())).Int()
			}
		}
		return nil
	})
	resize := callback(func(js.Value) error { invalidate(); return nil })
	observer := window.Get("ResizeObserver").New(resize)
	observer.Call("observe", canvas)
	defer observer.Call("disconnect")
	listen(window, "resize", func(js.Value) error { invalidate(); return nil })
	if output.gl.Truthy() {
		listen(canvas, "webglcontextlost", func(e js.Value) error { e.Call("preventDefault"); lost = true; return nil })
		listen(canvas, "webglcontextrestored", func(js.Value) error {
			output = presenter{}
			if err := output.open(canvas, o); err != nil {
				return err
			}
			lost = false
			invalidate()
			return nil
		})
	}
	coords := func(e js.Value) (float64, float64) {
		r := canvas.Call("getBoundingClientRect")
		return (e.Get("clientX").Float() - r.Get("left").Float()) * canvas.Get("clientWidth").Float() / max(1, r.Get("width").Float()), (e.Get("clientY").Float() - r.Get("top").Float()) * canvas.Get("clientHeight").Float() / max(1, r.Get("height").Float())
	}
	for _, kind := range []string{"down", "move", "up", "cancel"} {
		listen(canvas, "pointer"+kind, func(e js.Value) error {
			if !e.Get("isPrimary").Bool() {
				return nil
			}
			x, y := coords(e)
			if kind == "down" {
				e.Call("preventDefault")
				canvas.Call("setPointerCapture", e.Get("pointerId"))
			}
			button := 0
			if e.Get("button").Int() == 2 {
				button = 1
			}
			ctrl, meta := e.Get("ctrlKey").Bool(), e.Get("metaKey").Bool()
			err := s.Pointer(ui.PointerEvent{Kind: kind, X: x, Y: y, Button: button, Shift: e.Get("shiftKey").Bool(), Alt: e.Get("altKey").Bool(), Ctrl: ctrl, Super: meta, Command: meta || ctrl})
			if kind == "down" || kind == "up" {
				focus()
			}
			invalidate()
			return err
		})
	}
	listen(canvas, "contextmenu", func(e js.Value) error { e.Call("preventDefault"); return nil })
	listen(canvas, "wheel", func(e js.Value) error {
		e.Call("preventDefault")
		x, y := coords(e)
		factor := 1.
		switch e.Get("deltaMode").Int() {
		case 1:
			factor = 16
		case 2:
			factor = canvas.Get("clientHeight").Float()
		}
		invalidate()
		return s.Wheel(ui.WheelEvent{X: x, Y: y, DeltaX: factor * e.Get("deltaX").Float(), DeltaY: factor * e.Get("deltaY").Float()})
	})
	for _, target := range []js.Value{canvas, input} {
		for _, name := range []string{"keydown", "keyup"} {
			listen(target, name, func(e js.Value) error {
				if e.Get("isComposing").Bool() {
					return nil
				}
				key := strings.TrimPrefix(e.Get("key").String(), "Arrow")
				ctrl, meta := e.Get("ctrlKey").Bool(), e.Get("metaKey").Bool()
				if ctrl || meta {
					switch strings.ToLower(key) {
					case "c", "x", "v":
						return nil
					case "a", "z", "y":
						e.Call("preventDefault")
					}
				} else if utf8.RuneCountInString(key) == 1 && target.Equal(input) {
					return nil
				}
				if key == " " {
					key = "Space"
				}
				switch key {
				case "Tab", "Space", "Enter", "Up", "Down", "Left", "Right", "Home", "End", "PageDown", "PageUp", "Backspace", "Delete":
					e.Call("preventDefault")
				}
				err := s.Key(ui.KeyEvent{Key: key, Ctrl: ctrl, Super: meta, Command: ctrl || meta, Alt: e.Get("altKey").Bool(), Shift: e.Get("shiftKey").Bool(), Up: name == "keyup", Repeat: e.Get("repeat").Bool()})
				if key == "Tab" {
					focus()
				}
				invalidate()
				return err
			})
		}
		listen(target, "blur", func(js.Value) error {
			s.CancelComposition()
			invalidate()
			return s.Pointer(ui.PointerEvent{Kind: "cancel"})
		})
		for _, name := range []string{"copy", "cut", "paste"} {
			listen(target, name, func(e js.Value) error {
				clip := e.Get("clipboardData")
				if !clip.Truthy() {
					return nil
				}
				e.Call("preventDefault")
				invalidate()
				if name == "paste" {
					return s.Paste(clip.Call("getData", "text/plain").String())
				}
				value, ok := s.CopySelection()
				if ok {
					clip.Call("setData", "text/plain", value)
					if name == "cut" {
						_, _, err := s.CutSelection()
						return err
					}
				}
				return nil
			})
		}
	}
	listen(input, "compositionupdate", func(e js.Value) error { s.SetComposition(e.Get("data").String()); invalidate(); return nil })
	listen(input, "compositionend", func(e js.Value) error {
		input.Set("value", "")
		s.CancelComposition()
		invalidate()
		if data := e.Get("data"); data.Truthy() {
			return s.TextInput(data.String())
		}
		return nil
	})
	listen(input, "input", func(e js.Value) error {
		if e.Get("isComposing").Bool() {
			return nil
		}
		text := input.Get("value").String()
		input.Set("value", "")
		invalidate()
		if text == "" || e.Get("inputType").String() == "insertFromComposition" {
			return nil
		}
		return s.TextInput(text)
	})
	invalidate()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-failure:
		return err
	}
}
