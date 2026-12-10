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

// CheckPaintedContextMenus verifies Go-rendered menus through native mouse and
// keyboard events, including nested actions and restoring text focus.
func CheckPaintedContextMenus() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result := make(chan error, 1)
	buffer := ui.NewTextBuffer("保留选择")
	state := &ui.ContextMenuState{}
	actions := 0
	var keyEvent func(objc.ID, objc.SEL, uint64, point, uint64, float64, int64, objc.ID, objc.ID, objc.ID, bool, uint16) objc.ID
	address, e := purego.Dlsym(purego.RTLD_DEFAULT, "objc_msgSend")
	if e != nil {
		return e
	}
	purego.RegisterFunc(&keyEvent, address)
	err := Run(ctx, Options{InitialWindow: "painted-menu-probe", CreateWindow: func(string, bool, WindowServices) (ContentWindowOptions, error) {
		return ContentWindowOptions{Title: "Painted menu interaction check", Width: 600, Height: 400, NativeContextMenus: false, View: func() *ui.Element {
			return ui.Column("root", ui.ContextMenuLazy("context", ui.Input("input", "Menu anchor", buffer), state, func() []ui.MenuItem {
				return []ui.MenuItem{
					{ID: "action", Label: "Action", Action: func() { actions++ }},
					{ID: "disabled", Label: "Unavailable", Disabled: true, Action: func() { actions += 100 }},
					{ID: "more", Label: "More", Children: []ui.MenuItem{{ID: "nested", Label: "Nested", Action: func() { actions += 10 }}}},
				}
			}), ui.Text("outside", "Outside the popup").Height(300))
		}}, nil
	}, OnReady: func(h *Controller) {
		go func() {
			defer cancel()
			result <- h.callUI(ctx, func() error {
				w := byName["painted-menu-probe/false"]
				if w == nil {
					return fmt.Errorf("missing window")
				}
				w.surface.Focus("input")
				buffer.Select(0, 2)
				mouse := func(id string, right bool) error {
					r, ok := w.surface.Bounds(id)
					if !ok {
						return fmt.Errorf("missing %s", id)
					}
					p := point{X: r.X + r.W/2, Y: float64(w.height) - r.Y - r.H/2}
					types := []uint64{1, 2}
					selectors := []string{"mouseDown:", "mouseUp:"}
					if right {
						types = []uint64{3, 4}
						selectors = []string{"rightMouseDown:", "rightMouseUp:"}
					}
					for i, kind := range types {
						event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, p, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(i), int64(1), float32(1))
						w.view.Send(sel(selectors[i]), event)
					}
					return nil
				}
				key := func(chars string, code uint16, flags uint64) {
					event := keyEvent(objc.ID(objc.GetClass("NSEvent")), sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), 10, point{}, flags, 0, int64(w.native.Send(sel("windowNumber"))), 0, stringID(chars), stringID(chars), false, code)
					w.view.Send(sel("keyDown:"), event)
				}
				retained := func() error {
					a, b := buffer.Selection()
					if w.surface.Focused() != "input" || a != 0 || b != 2 {
						return fmt.Errorf("focus/selection lost: %s %d:%d", w.surface.Focused(), a, b)
					}
					return nil
				}
				if e := mouse("input", true); e != nil {
					return e
				}
				if !state.Menu.Open {
					return fmt.Errorf("right click did not open")
				}
				if e := mouse("context/item/disabled", false); e != nil {
					return e
				}
				if actions != 0 || !state.Menu.Open {
					return fmt.Errorf("disabled item activated")
				}
				if e := mouse("context/item/more", false); e != nil {
					return e
				}
				if e := mouse("context/item/more/item/nested", false); e != nil {
					return e
				}
				if actions != 10 || state.Menu.Open {
					return fmt.Errorf("nested action failed: %d open=%v", actions, state.Menu.Open)
				}
				if e := retained(); e != nil {
					return e
				}
				key("\uf70d", 109, 1<<17)
				if !state.Menu.Open {
					return fmt.Errorf("Shift F10 did not open")
				}
				key("\uf72b", 119, 0) // End selects the final enabled root item.
				key("\uf703", 124, 0) // Right opens its submenu.
				if _, ok := w.surface.Bounds("context/item/more/item/nested"); !ok {
					return fmt.Errorf("keyboard submenu did not open: focus=%s", w.surface.Focused())
				}
				key("\x1b", 53, 0)
				if _, ok := w.surface.Bounds("context/item/more/item/nested"); ok {
					return fmt.Errorf("Escape did not close submenu")
				}
				key("\x1b", 53, 0)
				if state.Menu.Open {
					return fmt.Errorf("Escape did not close")
				}
				if e := retained(); e != nil {
					return e
				}
				if e := mouse("input", true); e != nil {
					return e
				}
				if e := mouse("outside", false); e != nil {
					return e
				}
				if state.Menu.Open {
					return fmt.Errorf("outside click did not close")
				}
				if e := retained(); e != nil {
					return e
				}
				w.view.Send(sel("insertText:replacementRange:"), stringID("输入"), nsRange{Location: nsNotFound})
				if buffer.String() != "输入选择" {
					return fmt.Errorf("text after menus=%q", buffer.String())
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
		return fmt.Errorf("painted menu probe incomplete")
	}
}
