//go:build darwin && (arm64 || amd64)

package host

import (
	"context"
	"fmt"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"math"
	"time"
)

// CheckWindowInteractions exercises real AppKit toolbar mouse/keyboard events,
// context menus, native control geometry and resize on the process main thread.
func CheckWindowInteractions() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result := make(chan error, 1)
	terminal, assistant, contextAction := 0, 0, 0
	frames := 0
	cursorMode := false
	horizontal, vertical := &ui.SplitState{Fraction: .5}, &ui.SplitState{Fraction: .5}
	keys := []ui.KeyEvent{}
	buffer := ui.NewTextBuffer("")
	menu := &ui.ContextMenuState{}
	err := Run(ctx, Options{InitialWindow: "window-interactions", CreateWindow: func(string, bool, WindowServices) (ContentWindowOptions, error) {
		return ContentWindowOptions{
			Title: "Native window interaction check", Width: 640, Height: 360, MinWidth: 480, MinHeight: 240, TitleBarHidden: func() bool { return true }, WindowButtons: &WindowButtonLayout{Left: 12, Top: 11}, DragRegion: "toolbar",
			HandleKey: func(e ui.KeyEvent) bool { keys = append(keys, e); return false }, View: func() *ui.Element {
				frames++
				if cursorMode {
					return ui.Column("cursor-root",
						ui.Resizable("horizontal", horizontal, false, ui.Text("h-first", "First"), ui.Text("h-second", "Second")).Height(120),
						ui.Resizable("vertical", vertical, true, ui.Text("v-first", "First"), ui.Text("v-second", "Second")).Height(180))
				}
				return ui.Column("root",
					ui.Row("toolbar", ui.Column("native-inset").Width(80), ui.Button("terminal", "Terminal", func() { terminal++ }), ui.Column("blank").Grow(1), ui.ContextMenu("context", ui.Button("assistant", "Assistant", func() { assistant++ }), menu, []ui.MenuItem{{ID: "inspect", Label: "Inspect", Action: func() { contextAction++ }}})).Height(40), ui.Input("input", "Search", buffer), ui.Text("body", "Independent controls inside a draggable toolbar"))
			},
		}, nil
	}, OnReady: func(h *Controller) {
		go func() {
			defer cancel()
			result <- h.callUI(ctx, func() error {
				w := byName["window-interactions/false"]
				if w == nil {
					return fmt.Errorf("missing native window")
				}
				// AppKit tracking events deliberately reject clickCount. Moving out
				// of the window must not query it or crash the process.
				tracking := objc.ID(objc.GetClass("NSEvent")).Send(sel("enterExitEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:trackingNumber:userData:"), uint64(9), point{}, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(0), uintptr(0))
				w.view.Send(sel("mouseExited:"), tracking)
				movement := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), uint64(5), point{X: 100, Y: 100}, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(0), float32(0))
				w.view.Send(sel("mouseMoved:"), movement)
				idleFrames := frames
				for range 100 {
					w.view.Send(sel("mouseMoved:"), movement)
				}
				if frames != idleFrames {
					return fmt.Errorf("idle pointer events repainted %d frames", frames-idleFrames)
				}
				pointFor := func(id string) (point, error) {
					r, ok := w.surface.Bounds(id)
					if !ok {
						return point{}, fmt.Errorf("missing control %s", id)
					}
					return point{X: r.X + r.W/2, Y: float64(w.height) - r.Y - r.H/2}, nil
				}
				mouse := func(id string, right bool) error {
					p, e := pointFor(id)
					if e != nil {
						return e
					}
					down, up := uint64(1), uint64(2)
					ds, us := "mouseDown:", "mouseUp:"
					if right {
						down, up = 3, 4
						ds, us = "rightMouseDown:", "rightMouseUp:"
					}
					for _, v := range []struct {
						kind     uint64
						selector string
					}{{down, ds}, {up, us}} {
						event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), v.kind, p, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(1), float32(1))
						w.view.Send(sel(v.selector), event)
					}
					return nil
				}
				key := func(chars string, code uint16, flags uint64) {
					event := objc.ID(objc.GetClass("NSEvent")).Send(sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), uint64(10), point{}, flags, float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), stringID(chars), stringID(chars), false, code)
					w.view.Send(sel("keyDown:"), event)
				}
				if e := mouse("terminal", false); e != nil {
					return e
				}
				if e := mouse("assistant", false); e != nil {
					return e
				}
				if terminal != 1 || assistant != 1 {
					return fmt.Errorf("toolbar clicks lost: terminal=%d assistant=%d", terminal, assistant)
				}
				if e := mouse("assistant", true); e != nil {
					return e
				}
				if !menu.Menu.Open || assistant != 1 {
					return fmt.Errorf("right-click failed or activated primary action: open=%v assistant=%d", menu.Menu.Open, assistant)
				}
				var menuID string
				for _, node := range w.surface.Accessibility() {
					if node.Label == "Inspect" {
						menuID = node.ID
					}
				}
				if menuID == "" {
					return fmt.Errorf("context menu item missing")
				}
				if e := mouse(menuID, false); e != nil {
					return e
				}
				if contextAction != 1 || menu.Menu.Open {
					return fmt.Errorf("context menu command failed")
				}
				blank, _ := w.surface.Bounds("blank")
				if !w.surface.CanStartWindowDrag("toolbar", blank.X+blank.W/2, blank.Y+blank.H/2) {
					return fmt.Errorf("blank toolbar no longer draggable")
				}
				if e := mouse("input", false); e != nil {
					return e
				}
				key("`", 50, 1<<18)
				key("\r", 36, 1<<17)
				w.view.Send(sel("doCommandBySelector:"), sel("cancelOperation:"))
				ctrl, shift, escape := false, false, false
				for _, e := range keys {
					ctrl = ctrl || (e.Key == "`" && e.Ctrl)
					shift = shift || (e.Key == "Enter" && e.Shift)
					escape = escape || e.Key == "Escape"
				}
				if !ctrl || !shift || !escape {
					return fmt.Errorf("native keyboard hooks missing: ctrl=%v shift=%v escape=%v events=%+v", ctrl, shift, escape, keys)
				}
				w.native.Send(sel("setContentSize:"), size{W: 780, H: 420})
				w.layoutWindowButtons()
				if w.width != 780 || w.height != 420 {
					return fmt.Errorf("resize did not update surface: %dx%d", w.width, w.height)
				}
				for i := 0; i < 3; i++ {
					button := w.native.Send(sel("standardWindowButton:"), uint64(i))
					frame := objc.Send[rect](button, sel("frame"))
					if button.Send(sel("isHidden")) != 0 || math.Abs(frame.P.X-(12+float64(i)*22)) > .5 || math.Abs(float64(w.height)-frame.P.Y-frame.S.H-11) > .5 {
						return fmt.Errorf("traffic light %d geometry wrong: %+v", i, frame)
					}
				}
				if e := mouse("terminal", false); e != nil {
					return e
				}
				if terminal != 2 {
					return fmt.Errorf("toolbar click failed after resize")
				}
				cursorMode = true
				if e := paint(w, h); e != nil {
					return e
				}
				cursorClass := objc.ID(objc.GetClass("NSCursor"))
				sendPointer := func(kind uint64, selector string, p point) {
					clicks := int64(0)
					if kind == 1 || kind == 2 {
						clicks = 1
					}
					event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, p, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(0), clicks, float32(1))
					w.view.Send(sel(selector), event)
				}
				for _, tc := range []struct {
					id, cursor string
					state      *ui.SplitState
				}{
					{"horizontal", "resizeLeftRightCursor", horizontal},
					{"vertical", "resizeUpDownCursor", vertical},
				} {
					p, e := pointFor(tc.id + "/divider")
					if e != nil {
						return e
					}
					assertCursor := func(stage, selector string) error {
						got := cursorClass.Send(sel("currentCursor"))
						want := cursorClass.Send(sel(selector))
						if got != want {
							return fmt.Errorf("%s %s native cursor=%v want %s=%v (surface %s)", tc.id, stage, got, selector, want, w.surface.Cursor())
						}
						return nil
					}
					sendPointer(5, "mouseMoved:", p)
					if e := assertCursor("hover", tc.cursor); e != nil {
						return e
					}
					before := tc.state.Fraction
					sendPointer(1, "mouseDown:", p)
					p.X += 30
					p.Y -= 30
					sendPointer(6, "mouseDragged:", p)
					if e := assertCursor("drag", tc.cursor); e != nil {
						return e
					}
					if tc.state.Fraction == before {
						return fmt.Errorf("%s native divider did not resize", tc.id)
					}
					sendPointer(2, "mouseUp:", p)
					w.view.Send(sel("mouseExited:"), tracking)
					if e := assertCursor("leave", "arrowCursor"); e != nil {
						return e
					}
				}
				// An ordered but occluded window can report isVisible even
				// while its display link is suspended. Exercise the native
				// visibility signal and the timer fallback in that state.
				w.native.Send(sel("orderOut:"), objc.ID(0))
				w.surface.SetActive(true)
				if err := w.surface.Mount(ui.Column("animation").Animate(true)); err != nil {
					return err
				}
				w.content.AnimationFrame = func(*ui.Surface) error { return nil }
				if err := paintFrame(w, h, true); err != nil {
					return err
				}
				if !w.framesSuspended || !w.frameDeadline.IsZero() || w.displayLink != 0 {
					return fmt.Errorf("hidden window retained its animation clock")
				}
				return nil
			})
		}()
	}})
	if err != nil {
		return err
	}
	select {
	case e := <-result:
		return e
	default:
		return fmt.Errorf("window probe incomplete: %v", ctx.Err())
	}
}
