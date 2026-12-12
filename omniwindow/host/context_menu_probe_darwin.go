//go:build darwin && (arm64 || amd64)

package host

import (
	"context"
	"fmt"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"time"
)

// CheckNativeContextMenus exercises actual NSMenu tracking and native item
// actions without system event injection privileges. Run on the main thread.
func CheckNativeContextMenus() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result := make(chan error, 1)
	var nativeKeyEvent func(objc.ID, objc.SEL, uint64, point, uint64, float64, int64, objc.ID, objc.ID, objc.ID, bool, uint16) objc.ID
	address, e := purego.Dlsym(purego.RTLD_DEFAULT, "objc_msgSend")
	if e != nil {
		return e
	}
	purego.RegisterFunc(&nativeKeyEvent, address)
	buffer := ui.NewTextBuffer("保留选择")
	state := &ui.ContextMenuState{}
	choice := &ui.SelectState{Value: "a"}
	changes := 0
	calls, providers, stage, tracked, started := 0, 0, 0, 0, 0
	var probeErr error
	var keys []ui.KeyEvent
	items := func() []ui.MenuItem {
		providers++
		checked := true
		return []ui.MenuItem{{ID: "checked", Label: "Checked action", Checked: &checked, Shortcut: "⇧⌘L", Action: func() { calls++ }}, {ID: "disabled", Label: "Unavailable", Disabled: true, Action: func() { calls += 100 }}, {ID: "separator", Separator: true}, {ID: "submenu", Label: "More", Children: []ui.MenuItem{{ID: "child", Label: "Nested", Shortcut: "F12", Action: func() { calls += 10 }}}}}
	}
	err := Run(ctx, Options{InitialWindow: "context-menu-probe", CreateWindow: func(string, bool, WindowServices) (ContentWindowOptions, error) {
		return ContentWindowOptions{Title: "Native context menu check", Width: 520, Height: 300, NativeContextMenus: true, HandleKey: func(e ui.KeyEvent) bool { keys = append(keys, e); return false }, View: func() *ui.Element {
			return ui.Column("root", ui.ContextMenuLazy("context", ui.Input("input", "Native menu anchor", buffer), state, items), ui.Tooltip("tip", "input", "Native hint").HoverDelay(0, 0),
				ui.NativeSelect("choice", "Choice", choice, []ui.Option{{ID: "a", Label: "One"}, {ID: "b", Label: "Disabled", Disabled: true}, {ID: "c", Label: "Three"}}, func(string) { changes++ }))
		}}, nil
	}, OnReady: func(h *Controller) {
		go func() {
			defer cancel()
			result <- h.callUI(ctx, func() error {
				w := byName["context-menu-probe/false"]
				if w == nil {
					return fmt.Errorf("missing probe window")
				}
				w.surface.Focus("input")
				buffer.Select(0, 2)
				cls, e := objc.RegisterClass("OmniGoContextMenuProbe", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
					{Cmd: sel("menuStarted:"), Fn: func(id objc.ID, _ objc.SEL, n objc.ID) {
						started++
						menu := n.Send(sel("object"))
						modes := objc.ID(objc.GetClass("NSArray")).Send(sel("arrayWithObject:"), stringID("NSEventTrackingRunLoopMode"))
						id.Send(sel("performSelector:withObject:afterDelay:inModes:"), sel("inspectMenu:"), menu, float64(0), modes)
					}},
					{Cmd: sel("inspectMenu:"), Fn: func(_ objc.ID, _ objc.SEL, menu objc.ID) {
						tracked++
						if stage >= 3 {
							defer menu.Send(sel("cancelTracking"))
							if menu.Send(sel("numberOfItems")) != 3 || menu.Send(sel("itemAtIndex:"), int64(0)).Send(sel("state")) != 1 || menu.Send(sel("itemAtIndex:"), int64(1)).Send(sel("isEnabled")) != 0 {
								probeErr = fmt.Errorf("native select items or state mismatch")
								return
							}
							if stage == 4 {
								menu.Send(sel("performActionForItemAtIndex:"), int64(2))
							}
							return
						}
						if menu.Send(sel("isKindOfClass:"), objc.GetClass("NSMenu")) == 0 || menu.Send(sel("numberOfItems")) != 4 {
							probeErr = fmt.Errorf("not expected native NSMenu")
						}
						first := menu.Send(sel("itemAtIndex:"), int64(0))
						disabled := menu.Send(sel("itemAtIndex:"), int64(1))
						sub := menu.Send(sel("itemAtIndex:"), int64(3)).Send(sel("submenu"))
						if first.Send(sel("state")) != 1 || disabled.Send(sel("isEnabled")) != 0 || cocoaText(first.Send(sel("keyEquivalent"))) != "l" || uint64(first.Send(sel("keyEquivalentModifierMask"))) != (1<<17|1<<20) || sub == 0 || sub.Send(sel("numberOfItems")) != 1 {
							probeErr = fmt.Errorf("native menu state/shortcut/submenu mismatch")
						}
						if stage == 1 {
							menu.Send(sel("performActionForItemAtIndex:"), int64(0))
						}
						// Native tracking runs a nested event loop: window exit
						// and reentry can arrive before the menu is dismissed.
						bounds, _ := w.surface.Bounds("input")
						leave := objc.ID(objc.GetClass("NSEvent")).Send(sel("enterExitEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:trackingNumber:userData:"), uint64(9), point{}, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(0), uintptr(0))
						w.view.Send(sel("mouseExited:"), leave)
						move := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), uint64(5), point{X: bounds.X + 12, Y: float64(w.height) - bounds.Y - 12}, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(0), float32(0))
						w.view.Send(sel("mouseMoved:"), move)
						if _, visible := w.surface.Bounds("tip"); visible {
							probeErr = fmt.Errorf("tooltip reopened during native menu tracking stage=%d", stage)
						}
						menu.Send(sel("cancelTracking"))
					}},
				})
				if e != nil {
					return e
				}
				observer := objc.ID(cls).Send(sel("new"))
				defer observer.Send(sel("release"))
				center := objc.ID(objc.GetClass("NSNotificationCenter")).Send(sel("defaultCenter"))
				center.Send(sel("addObserver:selector:name:object:"), observer, sel("menuStarted:"), stringID("NSMenuDidBeginTrackingNotification"), objc.ID(0))
				defer center.Send(sel("removeObserver:"), observer)
				r, _ := w.surface.Bounds("input")
				move := func() {
					event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), uint64(5), point{X: r.X + 12, Y: float64(w.height) - r.Y - 12}, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(0), float32(0))
					w.view.Send(sel("mouseMoved:"), event)
				}
				move()
				if _, visible := w.surface.Bounds("tip"); !visible {
					return fmt.Errorf("tooltip did not open before leave")
				}
				leave := objc.ID(objc.GetClass("NSEvent")).Send(sel("enterExitEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:trackingNumber:userData:"), uint64(9), point{}, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(0), uintptr(0))
				w.view.Send(sel("mouseExited:"), leave)
				if _, visible := w.surface.Bounds("tip"); visible {
					return fmt.Errorf("tooltip remained after native leave")
				}

				move()
				if _, visible := w.surface.Bounds("tip"); !visible {
					return fmt.Errorf("tooltip did not reopen before resign")
				}
				w.native.Send(sel("resignKeyWindow"))
				if _, visible := w.surface.Bounds("tip"); visible {
					return fmt.Errorf("tooltip remained after native resign")
				}
				w.native.Send(sel("makeKeyWindow"))

				// Use a complete physical click sequence and current monotonic
				// timestamps. A canceled menu must not leave a synthetic button down.
				uptime := func() float64 {
					return objc.Send[float64](objc.ID(objc.GetClass("NSProcessInfo")).Send(sel("processInfo")), sel("systemUptime"))
				}
				for stage = 0; stage < 3; stage++ {
					w.native.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
					if stage < 2 {
						event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), uint64(3), point{X: r.X + 12, Y: float64(w.height) - r.Y - 12}, uint64(0), uptime(), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(stage*2+1), int64(1), float32(1))
						w.view.Send(sel("rightMouseDown:"), event)
						up := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), uint64(4), point{X: r.X + 12, Y: float64(w.height) - r.Y - 12}, uint64(0), uptime(), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(stage*2+2), int64(1), float32(0))
						w.view.Send(sel("rightMouseUp:"), up)
					} else {
						event := nativeKeyEvent(objc.ID(objc.GetClass("NSEvent")), sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), uint64(10), point{}, uint64(1<<17), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), stringID("\uf70d"), stringID("\uf70d"), false, uint16(109))
						if event == 0 || event.Send(sel("keyCode")) != 109 || windows[w.view] != w {
							return fmt.Errorf("invalid native key event=%x code=%d view=%x registered=%v", event, event.Send(sel("keyCode")), w.view, windows[w.view] == w)
						}
						w.view.Send(sel("keyDown:"), event)
					}
					if _, visible := w.surface.Bounds("tip"); visible {
						return fmt.Errorf("tooltip remained after native menu")
					}

					if probeErr != nil {
						return probeErr
					}
					if tracked != stage+1 {
						return fmt.Errorf("NSMenu inspection incomplete stage=%d started=%d inspected=%d providers=%d appActive=%v windowKey=%v keys=%+v", stage, started, tracked, providers, objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication")).Send(sel("isActive")) != 0, w.native.Send(sel("isKeyWindow")) != 0, keys)
					}
					if state.Menu.Open {
						return fmt.Errorf("Go popup opened alongside system menu")
					}
					if calls != min(stage, 1) {
						return fmt.Errorf("menu action count=%d stage=%d", calls, stage)
					}
					if w.surface.Focused() != "input" {
						return fmt.Errorf("focus lost")
					}
					a, b := buffer.Selection()
					if a != 0 || b != 2 {
						return fmt.Errorf("selection changed")
					}
				}
				// Closing a menu does not require leaving the button: a fresh
				// movement on the same anchor can start a new tooltip interaction.
				move()
				if _, visible := w.surface.Bounds("tip"); !visible {
					return fmt.Errorf("tooltip did not resume on same-anchor movement")
				}
				if providers != 3 {
					return fmt.Errorf("provider calls=%d", providers)
				}
				if !w.surface.Focus("choice/trigger") {
					return fmt.Errorf("cannot focus native select")
				}
				for stage = 3; stage <= 4; stage++ {
					if err := w.surface.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
						return err
					}
					if probeErr != nil {
						return probeErr
					}
					want := "a"
					if stage == 4 {
						want = "c"
					}
					if tracked != stage+1 || choice.Value != want || choice.Open || changes != stage-3 || w.surface.Focused() != "choice/trigger" {
						return fmt.Errorf("native select stage=%d tracked=%d value=%q changes=%d", stage, tracked, choice.Value, changes)
					}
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
		return fmt.Errorf("native menu probe timed out")
	}
}
