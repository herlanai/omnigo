//go:build darwin && (amd64 || arm64)

package host

import (
	"context"
	"fmt"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"strings"
	"time"
)

// CheckTextAccessibility exercises real AppKit text-client and accessibility
// selectors. It does not enable VoiceOver or request system accessibility trust.
func CheckTextAccessibility() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result := make(chan error, 1)
	buffer := ui.NewTextBuffer("A😀B")
	presses := 0
	composition := ui.NewTextBuffer("")
	var committed []string
	var canvasKeys, globalKeys []ui.KeyEvent
	err := Run(ctx, Options{InitialWindow: "input-check", CreateWindow: func(string, bool, WindowServices) (ContentWindowOptions, error) {
		return ContentWindowOptions{Title: "Native input and accessibility check", Width: 500, Height: 240, HandleKey: func(e ui.KeyEvent) bool { globalKeys = append(globalKeys, e); return false }, View: func() *ui.Element {
			return ui.Column("root", ui.Input("input", "Text input", buffer), ui.Canvas("canvas", "External text model", func(*ui.Painter, ui.Rect) {}).Height(40).InputMethod(composition, ui.Rect{X: 20, Y: 10, W: 8, H: 20}).OnTextInput(func(value string) { committed = append(committed, value) }).OnKey(func(e ui.KeyEvent) bool { canvasKeys = append(canvasKeys, e); return true }), ui.Button("button", "Apply", func() { presses++ }), ui.Button("disabled", "Unavailable", func() { presses += 100 }).Disabled(true))
		}}, nil
	}, OnReady: func(h *Controller) {
		go func() {
			defer cancel()
			result <- h.callUI(ctx, func() error {
				w := byName["input-check/false"]
				if w == nil {
					return fmt.Errorf("missing window")
				}
				w.surface.Focus("input")
				w.native.Send(sel("makeFirstResponder:"), w.view)
				if w.view.Send(sel("conformsToProtocol:"), objc.GetProtocol("NSTextInputClient")) == 0 {
					return fmt.Errorf("missing NSTextInputClient")
				}
				w.view.Send(sel("setMarkedText:selectedRange:replacementRange:"), stringID("拼😀"), nsRange{Location: 3}, nsRange{Location: nsNotFound})
				if buffer.String() != "A😀B" || w.view.Send(sel("hasMarkedText")) == 0 {
					return fmt.Errorf("marked text committed early")
				}
				marked := objc.Send[nsRange](w.view, sel("markedRange"))
				if marked.Location != 4 || marked.Length != 3 {
					return fmt.Errorf("wrong UTF16 marked range: %+v", marked)
				}
				selected := objc.Send[nsRange](w.view, sel("selectedRange"))
				if selected.Location != 7 {
					return fmt.Errorf("wrong UTF16 selection: %+v", selected)
				}
				var actual nsRange
				r := objc.Send[rect](w.view, sel("firstRectForCharacterRange:actualRange:"), marked, &actual)
				if r.S.H <= 0 || r.S.W <= 0 {
					return fmt.Errorf("missing candidate rectangle")
				}
				part := w.view.Send(sel("attributedSubstringForProposedRange:actualRange:"), nsRange{Location: 4, Length: 3}, &actual)
				if cocoaText(part) != "拼😀" {
					return fmt.Errorf("wrong marked substring")
				}
				w.view.Send(sel("insertText:replacementRange:"), stringID("拼音"), nsRange{Location: nsNotFound})
				if buffer.String() != "A😀B拼音" || w.view.Send(sel("hasMarkedText")) != 0 {
					return fmt.Errorf("native commit failed")
				}
				if !buffer.Undo() || buffer.String() != "A😀B" {
					return fmt.Errorf("native composition undo failed")
				}
				if err := paint(w, h); err != nil {
					return err
				}
				address, lookupErr := purego.Dlsym(purego.RTLD_DEFAULT, "NSAccessibilityUnignoredChildrenForOnlyChild")
				if lookupErr != nil {
					return lookupErr
				}
				var exposedChildren func(objc.ID) objc.ID
				purego.RegisterFunc(&exposedChildren, address)
				if exposedChildren(w.view).Send(sel("count")) == 0 {
					return fmt.Errorf("AppKit accessibility traversal exposed no controls")
				}
				button := w.access["button"]
				if button == 0 || cocoaText(button.Send(sel("accessibilityRole"))) != "AXButton" {
					return fmt.Errorf("missing native AX button")
				}
				if button.Send(sel("accessibilityPerformPress")) == 0 || presses != 1 {
					return fmt.Errorf("AX press failed")
				}
				if w.access["disabled"].Send(sel("accessibilityPerformPress")) != 0 || presses != 1 {
					return fmt.Errorf("disabled AX action accepted")
				}
				input := w.access["input"]
				input.Send(sel("setAccessibilityValue:"), stringID("A😀B"))
				input.Send(sel("setAccessibilitySelectedTextRange:"), nsRange{Location: 1, Length: 2})
				if cocoaText(input.Send(sel("accessibilitySelectedText"))) != "😀" {
					return fmt.Errorf("AX UTF16 selection failed")
				}
				if input.Send(sel("accessibilityNumberOfCharacters")) != 4 {
					return fmt.Errorf("AX character count failed")
				}
				input.Send(sel("setAccessibilityValue:"), stringID("读屏"))
				if buffer.String() != "读屏" {
					return fmt.Errorf("AX text edit failed")
				}
				if objc.Send[rect](input, sel("accessibilityFrame")).S.H <= 0 {
					return fmt.Errorf("missing AX bounds")
				}
				// Route an actual NSEvent through interpretKeyEvents. The active input
				// source may produce committed or marked text; either is acceptable.
				input.Send(sel("setAccessibilityValue:"), stringID(""))
				event := objc.ID(objc.GetClass("NSEvent")).Send(sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), uint64(10), point{}, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), stringID("a"), stringID("a"), false, uint16(0))
				w.view.Send(sel("keyDown:"), event)
				typed, ok := w.surface.NativeText()
				if !ok || typed.Text == "" {
					return fmt.Errorf("native keyboard event did not reach text client (context=%x responder=%x view=%x key=%d event=%x)", w.view.Send(sel("inputContext")), w.native.Send(sel("firstResponder")), w.view, w.native.Send(sel("isKeyWindow")), event)
				}
				w.surface.CancelComposition()
				// Focus by real mouse events, then type through keyDown/interpretKeyEvents.
				bounds, _ := w.surface.Bounds("canvas")
				for _, kind := range []uint64{1, 2} {
					event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, point{X: bounds.X + 10, Y: float64(w.height) - bounds.Y - 10}, uint64(0), float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), int64(0), int64(1), float32(1))
					selector := "mouseDown:"
					if kind == 2 {
						selector = "mouseUp:"
					}
					w.view.Send(sel(selector), event)
				}
				if w.surface.Focused() != "canvas" || w.native.Send(sel("firstResponder")) != w.view {
					return fmt.Errorf("native canvas focus failed: %q", w.surface.Focused())
				}
				keyEvent := func(chars string, code uint16, flags uint64) {
					event := objc.ID(objc.GetClass("NSEvent")).Send(sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), uint64(10), point{}, flags, float64(0), int64(w.native.Send(sel("windowNumber"))), objc.ID(0), stringID(chars), stringID(chars), false, code)
					w.view.Send(sel("keyDown:"), event)
				}
				keyEvent("a", 0, 0)
				if len(committed) == 0 && w.view.Send(sel("hasMarkedText")) == 0 {
					return fmt.Errorf("canvas native printable key lost")
				}
				w.surface.CancelComposition()
				committed = nil
				keyEvent("\r", 36, 0)
				keyEvent("c", 8, 1<<18)
				enter, ctrl := false, false
				for _, e := range canvasKeys {
					enter = enter || e.Key == "Enter"
					ctrl = ctrl || (e.Ctrl && strings.EqualFold(e.Key, "c"))
				}
				if !enter || !ctrl || len(globalKeys) < 2 {
					return fmt.Errorf("canvas native terminal keys lost: %+v", canvasKeys)
				}
				w.view.Send(sel("setMarkedText:selectedRange:replacementRange:"), stringID("拼😀"), nsRange{Location: 1, Length: 2}, nsRange{Location: nsNotFound})
				if len(committed) != 0 || w.view.Send(sel("hasMarkedText")) == 0 {
					return fmt.Errorf("canvas composition committed prematurely")
				}
				selected = objc.Send[nsRange](w.view, sel("selectedRange"))
				if selected.Location != 1 || selected.Length != 2 {
					return fmt.Errorf("canvas UTF16 selected range: %+v", selected)
				}
				r = objc.Send[rect](w.view, sel("firstRectForCharacterRange:actualRange:"), nsRange{Location: 0, Length: 3}, &actual)
				if r.S.H <= 0 || r.S.W <= 0 {
					return fmt.Errorf("canvas candidate rectangle missing")
				}
				w.view.Send(sel("insertText:replacementRange:"), stringID("拼音"), nsRange{Location: nsNotFound})
				if len(committed) != 1 || committed[0] != "拼音" || composition.String() != "" || w.view.Send(sel("hasMarkedText")) != 0 {
					return fmt.Errorf("canvas native commit failed: %q, buffer=%q", committed, composition.String())
				}
				w.view.Send(sel("setMarkedText:selectedRange:replacementRange:"), stringID("取消"), nsRange{Location: 2}, nsRange{Location: nsNotFound})
				w.view.Send(sel("doCommandBySelector:"), sel("cancelOperation:"))
				if len(committed) != 1 || w.view.Send(sel("hasMarkedText")) != 0 {
					return fmt.Errorf("canvas cancellation delivered text")
				}
				// Hold a native reference across destruction: stale callbacks must become inert.
				button.Send(sel("retain"))
				defer button.Send(sel("release"))
				w.native.Send(sel("close"))
				if w.textContext != 0 || len(w.access) != 0 {
					return fmt.Errorf("native input/accessibility resources retained after close")
				}
				if button.Send(sel("accessibilityPerformPress")) != 0 {
					return fmt.Errorf("stale AX action accepted")
				}
				return nil
			})
		}()
	}})
	if err != nil {
		return err
	}
	select {
	case err := <-result:
		return err
	default:
		return fmt.Errorf("native input probe timed out: %v", ctx.Err())
	}
}
