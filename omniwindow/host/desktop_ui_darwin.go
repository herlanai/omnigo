//go:build darwin && (amd64 || arm64)

package host

import (
	"context"
	"fmt"

	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow"
	"github.com/herlanai/omnigo/omniwindow/clipboard"
)

func (w *window) key(e ui.KeyEvent) error {
	_, err := w.dispatchKey(e)
	return err
}

func (w *window) dispatchKey(e ui.KeyEvent) (bool, error) {
	if w.content.HandleKey != nil && w.content.HandleKey(e) {
		return true, nil
	}
	return false, w.surface.Key(e)
}
func (w *window) textInput(s string) error {
	if w.content.HandleText != nil && w.content.HandleText(s) {
		return nil
	}
	return w.surface.TextInput(s)
}
func (w *window) pointer(e ui.PointerEvent) (bool, error) {
	if w.content.HandlePointer != nil && w.content.HandlePointer(e) {
		return true, nil
	}
	return false, w.surface.Pointer(e)
}

// OnUIThread reports whether the caller is on the native application's thread.
func OnUIThread() bool {
	return objc.GetClass("NSThread") != 0 && objc.ID(objc.GetClass("NSThread")).Send(sel("isMainThread")) != 0
}

var desktopCallbacks DesktopCallbacks
var desktopDelegate objc.ID
var desktopMenu, desktopDock objc.ID
var menuActions = map[uintptr]func(){}
var menuSerial uintptr

type openTarget struct {
	value string
	file  bool
}

// Preserve native event boundaries. The batch has independent storage so
// retaining or editing it cannot change the individual deliveries.
func (c DesktopCallbacks) dispatchOpen(targets []openTarget) {
	if c.OpenFiles != nil {
		var paths []string
		for _, t := range targets {
			if t.file {
				paths = append(paths, t.value)
			}
		}
		if len(paths) != 0 {
			guard(func() { c.OpenFiles(paths) })
		}
	}
	for _, t := range targets {
		handler := c.OpenURL
		if t.file {
			handler = c.OpenFile
		}
		if handler != nil {
			guard(func() { handler(t.value) })
		}
	}
}

// AppKit sends both Finder documents and custom links through openURLs when
// the delegate implements it. Keep decoded paths separate from encoded URLs.
func openApplicationURLs(_ objc.ID, _ objc.SEL, _ objc.ID, urls objc.ID) {
	n := uintptr(urls.Send(sel("count")))
	targets := make([]openTarget, 0, n)
	for i := uintptr(0); i < n; i++ {
		guard(func() {
			u := urls.Send(sel("objectAtIndex:"), i)
			file := u.Send(sel("isFileURL")) != 0
			key := "absoluteString"
			if file {
				key = "path"
			}
			if value := u.Send(sel(key)); value != 0 {
				targets = append(targets, openTarget{value: objc.Send[string](value, sel("UTF8String")), file: file})
			}
		})
	}
	desktopCallbacks.dispatchOpen(targets)
}

func openApplicationFile(_ objc.ID, _ objc.SEL, _ objc.ID, path objc.ID) bool {
	if path == 0 || (desktopCallbacks.OpenFile == nil && desktopCallbacks.OpenFiles == nil) {
		return false
	}
	guard(func() {
		desktopCallbacks.dispatchOpen([]openTarget{{value: objc.Send[string](path, sel("UTF8String")), file: true}})
	})
	return true
}

func ConfigureDesktop(c DesktopCallbacks) error {
	if !OnUIThread() {
		return fmt.Errorf("host: desktop configuration requires UI thread")
	}
	desktopCallbacks = c
	if desktopDelegate != 0 {
		return nil
	}
	cls, err := objc.RegisterClass("OmniGoDesktopCommands", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("invoke:"), Fn: func(_ objc.ID, _ objc.SEL, item objc.ID) {
			guard(func() {
				if fn := menuActions[uintptr(item.Send(sel("tag")))]; fn != nil {
					fn()
				}
			})
		}},
		{Cmd: sel("applicationDockMenu:"), Fn: func(objc.ID, objc.SEL, objc.ID) objc.ID { return desktopDock }},
		{Cmd: sel("application:openURLs:"), Fn: openApplicationURLs},
		{Cmd: sel("application:openFile:"), Fn: openApplicationFile},
		{Cmd: sel("applicationShouldTerminate:"), Fn: func(objc.ID, objc.SEL, objc.ID) uint64 { guard(requestQuit); return 0 }},
		{Cmd: sel("quit:"), Fn: func(objc.ID, objc.SEL, objc.ID) { guard(requestQuit) }},
	})
	if err != nil {
		return err
	}
	desktopDelegate = objc.ID(cls).Send(sel("new"))
	objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication")).Send(sel("setDelegate:"), desktopDelegate)
	return nil
}
func requestQuit() {
	if desktopCallbacks.CanQuit != nil && !desktopCallbacks.CanQuit() {
		return
	}
	if desktopCallbacks.Quit != nil {
		desktopCallbacks.Quit()
	}
}
func buildNativeMenu(items []NativeMenuItem) (objc.ID, error) {
	menu := objc.ID(objc.GetClass("NSMenu")).Send(sel("new"))
	menu.Send(sel("setAutoenablesItems:"), false)
	for _, v := range items {
		if v.Separator {
			menu.Send(sel("addItem:"), objc.ID(objc.GetClass("NSMenuItem")).Send(sel("separatorItem")))
			continue
		}
		key, mask, err := menuKey(v.Accelerator)
		if err != nil {
			menu.Send(sel("release"))
			return 0, err
		}
		action := sel("invoke:")
		if v.Role != "" {
			action = sel(v.Role + ":")
		}
		label := v.Label
		if v.Subtitle != "" {
			label += " — " + v.Subtitle
		}
		item := objc.ID(objc.GetClass("NSMenuItem")).Send(sel("alloc")).Send(sel("initWithTitle:action:keyEquivalent:"), stringID(label), action, stringID(key))
		item.Send(sel("setKeyEquivalentModifierMask:"), mask)
		item.Send(sel("setEnabled:"), !v.Disabled)
		if v.Checked {
			item.Send(sel("setState:"), int64(1))
		}
		if v.Tooltip != "" {
			item.Send(sel("setToolTip:"), stringID(v.Tooltip))
		}
		if v.Role == "" {
			menuSerial++
			item.Send(sel("setTag:"), menuSerial)
			menuActions[menuSerial] = v.Action
			item.Send(sel("setTarget:"), desktopDelegate)
		}
		if len(v.Children) > 0 {
			child, e := buildNativeMenu(v.Children)
			if e != nil {
				item.Send(sel("release"))
				menu.Send(sel("release"))
				return 0, e
			}
			item.Send(sel("setSubmenu:"), child)
			child.Send(sel("release"))
		}
		menu.Send(sel("addItem:"), item)
		item.Send(sel("release"))
	}
	return menu, nil
}
func SetApplicationMenu(items []NativeMenuItem) error {
	if !OnUIThread() {
		return fmt.Errorf("host: menu requires UI thread")
	}
	menu, err := buildNativeMenu(items)
	if err != nil {
		return err
	}
	objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication")).Send(sel("setMainMenu:"), menu)
	if desktopMenu != 0 {
		releaseMenuActions(desktopMenu)
		desktopMenu.Send(sel("release"))
	}
	desktopMenu = menu
	return nil
}
func SetDockMenu(items []NativeMenuItem) error {
	if !OnUIThread() {
		return fmt.Errorf("host: dock menu requires UI thread")
	}
	menu, err := buildNativeMenu(items)
	if err != nil {
		return err
	}
	if desktopDock != 0 {
		releaseMenuActions(desktopDock)
		desktopDock.Send(sel("release"))
	}
	desktopDock = menu
	return nil
}

// Modal dialogs adapt synchronous application actions to owned native sheets.
// Only call on the UI thread. AppKit's nested run loop continues delivering sheet
// events; worker-facing applications should prefer Controller's async methods.
func modalDialog(r dialogRequest) (dialogResult, error) {
	if !OnUIThread() {
		return dialogResult{}, fmt.Errorf("host: modal dialog requires UI thread")
	}
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	finished := false
	var result dialogResult
	cancel, err := nativeDialog(app, r, func(v dialogResult) { result = v; finished = true })
	if err != nil {
		return result, err
	}
	defer cancel()
	for !finished {
		// A run-loop turn alone services timers and dispatch, but leaves input
		// in NSApplication's event queue. Sheets must keep the full AppKit
		// event pump alive while a synchronous application action awaits them.
		// NSDefaultRunLoopMode names the exported constant; its NSString value
		// is kCFRunLoopDefaultMode, not the symbol name.
		pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
		date := objc.ID(objc.GetClass("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), float64(.05))
		event := app.Send(sel("nextEventMatchingMask:untilDate:inMode:dequeue:"), ^uint64(0), date, stringID("kCFRunLoopDefaultMode"), true)
		if event != 0 {
			app.Send(sel("sendEvent:"), event)
		}
		app.Send(sel("updateWindows"))
		pool.Send(sel("drain"))
	}
	return result, result.err
}
func OpenDialogModal(o omniwindow.FileDialogOptions) (omniwindow.FileDialogResult, error) {
	v, e := omniwindow.PrepareFileDialog(o, false)
	if e != nil {
		return omniwindow.FileDialogResult{}, e
	}
	r, e := modalDialog(dialogRequest{file: v})
	return r.file, e
}
func SaveDialogModal(o omniwindow.FileDialogOptions) (omniwindow.FileDialogResult, error) {
	v, e := omniwindow.PrepareFileDialog(o, true)
	if e != nil {
		return omniwindow.FileDialogResult{}, e
	}
	r, e := modalDialog(dialogRequest{file: v, save: true})
	return r.file, e
}
func MessageDialogModal(o omniwindow.MessageDialogOptions) (omniwindow.MessageDialogResult, error) {
	v, e := omniwindow.PrepareMessageDialog(o)
	if e != nil {
		return omniwindow.MessageDialogResult{}, e
	}
	r, e := modalDialog(dialogRequest{message: &v})
	return r.message, e
}

// ActiveNativeWindow identifies the current key window on the UI thread.
func ActiveNativeWindow() uintptr {
	return uintptr(objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication")).Send(sel("keyWindow")))
}
func nativeEditMethods(repaint func(*window)) []objc.MethodDef {
	var methods []objc.MethodDef
	for _, role := range []string{"copy", "cut", "paste", "undo", "redo", "selectAll"} {
		role := role
		methods = append(methods, objc.MethodDef{Cmd: sel(role + ":"), Fn: func(id objc.ID, _ objc.SEL, _ objc.ID) {
			guard(func() {
				w := windows[id]
				if w == nil {
					return
				}
				if role == "copy" || role == "cut" || role == "paste" {
					board, e := clipboard.Open(clipboard.Options{})
					if e != nil {
						return
					}
					defer board.Close()
					if role == "paste" {
						if value, e := board.ReadText(context.Background()); e == nil {
							_ = w.surface.Paste(value)
						}
					} else if value, ok := w.surface.CopySelection(); ok {
						if board.WriteText(context.Background(), value) == nil && role == "cut" {
							_, _, _ = w.surface.CutSelection()
						}
					}
				} else {
					key := "Z"
					if role == "selectAll" {
						key = "A"
					}
					_ = w.key(ui.KeyEvent{Key: key, Command: true, Super: true, Shift: role == "redo"})
				}
				repaint(w)
			})
		}})
	}
	return methods
}
func releaseMenuActions(menu objc.ID) {
	if menu == 0 {
		return
	}
	n := int(menu.Send(sel("numberOfItems")))
	for i := 0; i < n; i++ {
		item := menu.Send(sel("itemAtIndex:"), i)
		delete(menuActions, uintptr(item.Send(sel("tag"))))
		releaseMenuActions(item.Send(sel("submenu")))
	}
}
