//go:build darwin && (arm64 || amd64)

package host

import (
	"context"
	"fmt"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow"
	"time"
)

// CheckModalDialogs queues actual AppKit input into a four-button sheet opened
// during a button-triggered View rebuild, matching synchronous application UI.
func CheckModalDialogs() error {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	type outcome struct {
		response int
		err      error
	}
	answers := make(chan outcome, 1)
	result := make(chan error, 1)
	labels := []string{"New window", "Replace project", "Add project", "Cancel"}
	pending := false
	activeCase := false
	stage := -1
	posted := false
	expired := false
	var deadline time.Time
	var driver objc.ID
	var parent *window
	var app objc.ID
	var keyEvent func(objc.ID, objc.SEL, uint64, point, uint64, float64, int64, objc.ID, objc.ID, objc.ID, bool, uint16) objc.ID
	address, e := purego.Dlsym(purego.RTLD_DEFAULT, "objc_msgSend")
	if e != nil {
		return e
	}
	purego.RegisterFunc(&keyEvent, address)
	postMouse := func(window, view objc.ID) {
		bounds := objc.Send[rect](view, sel("bounds"))
		p := objc.Send[point](view, sel("convertPoint:toView:"), point{X: bounds.P.X + bounds.S.W/2, Y: bounds.P.Y + bounds.S.H/2}, objc.ID(0))
		for _, kind := range []uint64{1, 2} {
			event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, p, uint64(0), float64(0), int64(window.Send(sel("windowNumber"))), objc.ID(0), int64(kind), int64(1), float32(1))
			app.Send(sel("postEvent:atStart:"), event, false)
		}
	}
	var findButton func(objc.ID, string) objc.ID
	findButton = func(view objc.ID, title string) objc.ID {
		if view.Send(sel("isKindOfClass:"), objc.GetClass("NSButton")) != 0 && cocoaText(view.Send(sel("title"))) == title {
			return view
		}
		children := view.Send(sel("subviews"))
		for i, n := uint64(0), uint64(children.Send(sel("count"))); i < n; i++ {
			if button := findButton(children.Send(sel("objectAtIndex:"), i), title); button != 0 {
				return button
			}
		}
		return 0
	}
	err := Run(ctx, Options{InitialWindow: "modal-probe", CreateWindow: func(string, bool, WindowServices) (ContentWindowOptions, error) {
		return ContentWindowOptions{Title: "Native modal input check", Width: 640, Height: 400, View: func() *ui.Element {
			if pending {
				pending = false
				response, err := MessageDialogModal(omniwindow.MessageDialogOptions{Parent: "modal-probe", Title: "Open project", Message: "How should the project open?", Buttons: labels, DefaultButton: 0, CancelButton: 3})
				activeCase = false
				if expired {
					err = fmt.Errorf("sheet input queue was not serviced (stage %d)", stage)
				}
				answers <- outcome{response.Response, err}
			}
			return ui.Column("root", ui.Button("open", "Open project", func() { pending = true }).Width(180).Height(40), ui.Text("status", "The sheet must continue receiving native input."))
		}}, nil
	}, OnReady: func(h *Controller) {
		go func() {
			defer cancel()
			setupErr := h.callUI(ctx, func() error {
				parent = byName["modal-probe/false"]
				if parent == nil {
					return fmt.Errorf("missing parent")
				}
				app = objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
				cls, err := objc.RegisterClass("OmniGoModalProbeDriver", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{{Cmd: sel("tick:"), Fn: func(id objc.ID, _ objc.SEL, token objc.ID) {
					if cocoaText(token) != fmt.Sprint(stage) {
						return
					}
					if !activeCase {
						return
					}
					if time.Now().After(deadline) {
						expired = true
						if stop := nativeDialogOwners[parent.native]; stop != nil {
							stop()
						}
						return
					}
					sheet := parent.native.Send(sel("attachedSheet"))
					if !posted && sheet != 0 && sheet.Send(sel("isVisible")) != 0 {
						if stage == 6 {
							posted = true
							parent.native.Send(sel("close"))
							return
						}
						if sheet.Send(sel("isKeyWindow")) != 0 {
							posted = true
							if stage < 4 {
								button := findButton(sheet.Send(sel("contentView")), labels[stage])
								if button == 0 {
									expired = true
									nativeDialogOwners[parent.native]()
									return
								}
								postMouse(sheet, button)
							} else {
								text, code := "\r", uint16(36)
								if stage == 5 {
									text, code = "\x1b", 53
								}
								event := keyEvent(objc.ID(objc.GetClass("NSEvent")), sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), uint64(10), point{}, uint64(0), float64(0), int64(sheet.Send(sel("windowNumber"))), objc.ID(0), stringID(text), stringID(text), false, code)
								app.Send(sel("postEvent:atStart:"), event, false)
							}
						}
					}
					id.Send(sel("performSelector:withObject:afterDelay:"), sel("tick:"), token, float64(.01))
				}}})
				if err != nil {
					return err
				}
				driver = objc.ID(cls).Send(sel("new"))
				return nil
			})
			if setupErr != nil {
				result <- setupErr
				return
			}
			defer func() {
				cleanup, stop := context.WithTimeout(context.Background(), time.Second)
				defer stop()
				_ = h.callUI(cleanup, func() error { driver.Send(sel("release")); return nil })
			}()
			for next := 0; next < 7; next++ {
				err := h.callUI(ctx, func() error {
					stage = next
					activeCase = true
					posted = false
					expired = false
					deadline = time.Now().Add(3 * time.Second)
					// Use the same real button mouse callback and subsequent View render as
					// application toolbar actions, with input first queued through NSApp.
					bounds, _ := parent.surface.Bounds("open")
					p := point{X: bounds.X + bounds.W/2, Y: float64(parent.height) - bounds.Y - bounds.H/2}
					driver.Send(sel("performSelector:withObject:afterDelay:"), sel("tick:"), stringID(fmt.Sprint(stage)), float64(.01))
					for _, kind := range []uint64{1, 2} {
						event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, p, uint64(0), float64(0), int64(parent.native.Send(sel("windowNumber"))), objc.ID(0), int64(kind), int64(1), float32(1))
						app.Send(sel("postEvent:atStart:"), event, false)
					}
					return nil
				})
				if err != nil {
					result <- err
					return
				}
				select {
				case answer := <-answers:
					expected := next
					if next == 4 {
						expected = 0
					}
					if next >= 5 {
						expected = 3
					}
					if answer.err != nil {
						result <- answer.err
						return
					}
					if answer.response != expected {
						result <- fmt.Errorf("sheet response stage %d: got %d want %d", next, answer.response, expected)
						return
					}
				case <-time.After(5 * time.Second):
					result <- fmt.Errorf("queued trigger did not finish stage %d", next)
					return
				}
			}
			result <- h.callUI(ctx, func() error {
				if len(nativeDialogOwners) != 0 {
					return fmt.Errorf("sheet owner retained after close")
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
		return fmt.Errorf("modal probe incomplete: %v", ctx.Err())
	}
}
