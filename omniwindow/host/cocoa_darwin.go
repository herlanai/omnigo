//go:build darwin && (amd64 || arm64)

package host

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"structs"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/herlanai/omnigo/internal/runtime/dispatch"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow"
	"github.com/herlanai/omnigo/omniwindow/clipboard"
)

const Available = true
const width, height = 1040, 840

// AppKit must be entered on the process main thread.
func init() { runtime.LockOSThread() }

type point struct {
	_    structs.HostLayout
	X, Y float64
}
type size struct {
	_    structs.HostLayout
	W, H float64
}
type rect struct {
	_ structs.HostLayout
	P point
	S size
}
type window struct {
	cancel          context.CancelFunc
	interpretingKey ui.KeyEvent
	buttonParents   [3]objc.ID
	buttonFrames    [3]rect
	textContext     objc.ID
	textClosing     bool
	access          map[string]objc.ID
	accessRoots     []objc.ID
	accessFocus     string
	accessOrder     []*accessEntry
	accessState     []ui.Accessibility
	accessRevision  uint64
	accessValues    []objc.ID
	accessSelection ui.TextRange
	imeFocus        string
	discardingText  bool
	titlebarHidden  bool
	width, height   int
	dark            bool
	pages           map[*embeddedWeb]struct{}
	pagesClosed     bool
	native, view    objc.ID
	surface         *ui.Surface
	renderer        *rendererSession
	metalLayer      objc.ID
	displayLink     objc.ID
	lastTick        time.Time
	layerSize       size
	layerScale      float64
	direct          bool
	idle            *time.Timer
	idleDeadline    time.Time
	content         ContentWindowOptions
	start           time.Time
	timer           *time.Timer
	frameDeadline   time.Time
	framesSuspended bool
	resumeQueued    bool
	pendingMount    bool
	cadence         frameCadence
}

var frames frameRenderer

var windows = map[objc.ID]*window{}
var byName = map[string]*window{}

var selectors sync.Map

func sel(v string) objc.SEL {
	if cached, ok := selectors.Load(v); ok {
		return cached.(objc.SEL)
	}
	value := objc.RegisterName(v)
	selectors.Store(v, value)
	return value
}
func stringID(v string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), v)
}
func guard(fn func()) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("host native callback: %v", p)
		}
	}()
	fn()
}
func runNative(ctx context.Context, options Options) error {
	if !started.CompareAndSwap(false, true) {
		return fmt.Errorf("host: Run is single-use per process")
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/Cocoa.framework/Cocoa", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
		return err
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	board, err := clipboard.Open(clipboard.Options{})
	if err != nil {
		return err
	}
	defer board.Close()
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), 0)
	// Direct executable launches do not reliably refresh LaunchServices/Dock icons.
	// Set the icon from embedded bytes before any window is activated.
	iconBytes := options.Icon
	if len(iconBytes) > 0 {
		iconData := objc.ID(objc.GetClass("NSData")).Send(sel("dataWithBytes:length:"), unsafe.Pointer(&iconBytes[0]), uint64(len(iconBytes)))
		appIcon := objc.ID(objc.GetClass("NSImage")).Send(sel("alloc")).Send(sel("initWithData:"), iconData)
		if appIcon == 0 {
			return fmt.Errorf("host: application icon could not be decoded")
		}
		app.Send(sel("setApplicationIconImage:"), appIcon)
		appIcon.Send(sel("release"))
	}
	h := &Controller{queue: dispatch.New(128), ctx: ctx, nativeExchange: options.NativeExchange}
	h.screen = nativeScreen
	h.newTray = newNativeTray
	h.watchSystem = func(notify func(omniwindow.SystemEventKind)) (func(), error) { return watchNativeSystem(app, notify) }
	h.startDialog = func(r dialogRequest, done func(dialogResult)) (func(), error) { return nativeDialog(app, r, done) }
	h.appearance = func(source omniwindow.AppearanceSource) (omniwindow.AppearanceState, error) {
		return nativeAppearance(app, source)
	}
	h.activate = func() error {
		app.Send(sel("unhide:"), objc.ID(0))
		window := app.Send(sel("keyWindow"))
		if window == 0 {
			window = app.Send(sel("mainWindow"))
		}
		if window == 0 {
			ordered := app.Send(sel("orderedWindows"))
			count := ordered.Send(sel("count"))
			for i := uintptr(0); i < uintptr(count); i++ {
				candidate := ordered.Send(sel("objectAtIndex:"), i)
				if candidate.Send(sel("canBecomeKeyWindow")) != 0 {
					window = candidate
					break
				}
			}
		}
		if window != 0 {
			if window.Send(sel("isMiniaturized")) != 0 {
				window.Send(sel("deminiaturize:"), objc.ID(0))
			}
			window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
		}
		app.Send(sel("activateIgnoringOtherApps:"), true)
		return nil
	}

	controllerClass, err := objc.RegisterClass("OmniGoUIAppDispatcher", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{{Cmd: sel("drain:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) { guard(func() { h.drain() }) }}})
	if err != nil {
		return err
	}
	controller := objc.ID(controllerClass).Send(sel("new"))
	defer controller.Send(sel("release"))
	defer h.close()
	h.wake = func() {
		controller.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("drain:"), objc.ID(0), false)
	}
	repaint := func(w *window) {
		if err := paint(w, h); err != nil {
			log.Printf("host paint: %v", err)
		}
	}
	pointer := func(kind string, explicitButton ...int) func(objc.ID, objc.SEL, objc.ID) {
		return func(id objc.ID, _ objc.SEL, event objc.ID) {
			guard(func() {
				w := windows[id]
				if w == nil {
					return
				}
				if kind == "move" && w.displayLink != 0 && w.content.AnimationFrame != nil {
					w.surface.AdvanceForInput(time.Since(w.start))
				} else {
					w.surface.Advance(time.Since(w.start))
				}
				p := objc.Send[point](event, sel("locationInWindow"))
				button, clicks := 0, 0
				// Tracking events (entered/exited) do not implement mouse-click accessors.
				if kind == "down" || kind == "up" {
					button = int(event.Send(sel("buttonNumber")))
					clicks = int(event.Send(sel("clickCount")))
				}
				if len(explicitButton) > 0 {
					button = explicitButton[0]
				}
				if w.titlebarHidden && kind == "down" && button == 0 {
					region := w.content.DragRegion
					if w.content.DragRegionID != nil {
						region = w.content.DragRegionID()
					}
					if w.surface.CanStartWindowDrag(region, p.X, float64(w.height)-p.Y) {
						w.native.Send(sel("performWindowDragWithEvent:"), event)
						return
					}
				}
				flags := uint64(event.Send(sel("modifierFlags")))
				handled, err := w.pointer(ui.PointerEvent{Clicks: clicks, Shift: flags&(1<<17) != 0, Ctrl: flags&(1<<18) != 0, Alt: flags&(1<<19) != 0, Command: flags&(1<<20) != 0, Super: flags&(1<<20) != 0, X: p.X, Y: float64(w.height) - p.Y, Kind: kind, Button: button})
				if err != nil {
					log.Print(err)
				}
				cursorName := map[string]string{"pointer": "pointingHandCursor", "text": "IBeamCursor", "resize-ew": "resizeLeftRightCursor", "resize-ns": "resizeUpDownCursor"}[w.surface.Cursor()]
				if cursorName == "" || kind == "leave" {
					cursorName = "arrowCursor"
				}
				objc.ID(objc.GetClass("NSCursor")).Send(sel(cursorName)).Send(sel("set"))
				// Repaint only when input handling may have changed the frame;
				// idle pointer moves over static content skip the full pass.
				if kind == "down" || kind == "up" || handled || w.surface.TakeDirty() {
					repaint(w)
				}
			})
		}
	}
	keyboard := func(up bool) func(objc.ID, objc.SEL, objc.ID) {
		return func(id objc.ID, _ objc.SEL, event objc.ID) {
			guard(func() {
				w := windows[id]
				if w == nil {
					return
				}
				canCoalesce := up && w.displayLink != 0 && w.surface.Focused() == ""
				if canCoalesce {
					w.surface.AdvanceForInput(time.Since(w.start))
				} else {
					w.surface.Advance(time.Since(w.start))
				}
				code := uint16(event.Send(sel("keyCode")))
				flags := uint64(event.Send(sel("modifierFlags")))
				key := map[uint16]string{36: "Enter", 48: "Tab", 49: "Space", 51: "Backspace", 53: "Escape", 115: "Home", 116: "PageUp", 117: "Delete", 119: "End", 121: "PageDown", 123: "Left", 124: "Right", 125: "Down", 126: "Up", 109: "F10"}[code]
				cmd := flags&(1<<20) != 0
				if w.surface.RecordingShortcut() {
					if key == "" {
						key = map[uint16]string{122: "F1", 120: "F2", 99: "F3", 118: "F4", 96: "F5", 97: "F6", 98: "F7", 100: "F8", 101: "F9", 103: "F11", 111: "F12"}[code]
					}
					if key == "" {
						if chars := event.Send(sel("charactersIgnoringModifiers")); chars != 0 {
							key = objc.Send[string](chars, sel("UTF8String"))
						}
					}
					err := w.surface.Key(ui.KeyEvent{Key: key, Up: up, Shift: flags&(1<<17) != 0, Command: cmd, Ctrl: flags&(1<<18) != 0, Alt: flags&(1<<19) != 0, Super: cmd, Repeat: event.Send(sel("isARepeat")) != 0})
					if err != nil {
						log.Print(err)
					}
					if windows[id] == w {
						repaint(w)
					}
					return
				}
				if !up && cmd && code == 13 && w.content.HandleKey != nil {
					w.content.HandleKey(ui.KeyEvent{Key: "W", Command: true, Super: true})
					repaint(w)
					return
				}
				if !up && cmd && code == 13 {
					w.native.Send(sel("performClose:"), objc.ID(0))
					return
				}
				if key == "" && cmd {
					key = map[uint16]string{0: "A", 6: "Z", 8: "C", 7: "X", 9: "V"}[code]
				}
				if key == "" && (cmd || flags&(1<<18) != 0) {
					chars := event.Send(sel("charactersIgnoringModifiers"))
					if chars != 0 {
						key = objc.Send[string](chars, sel("UTF8String"))
					}
				}
				if !up && cmd && (key == "C" || key == "X" || key == "V") {
					if key == "V" {
						value, err := board.ReadText(ctx)
						if err == nil {
							if err := w.surface.Paste(value); err != nil {
								log.Print(err)
							}
						}
					} else if text, ok := w.surface.CopySelection(); ok {
						if board.WriteText(ctx, text) == nil && key == "X" {
							if _, _, err := w.surface.CutSelection(); err != nil {
								log.Print(err)
							}
						}
					}
					repaint(w)
					return
				}
				if !up && !cmd && flags&(1<<18) == 0 && key != "F10" {
					if input, ok := w.surface.NativeText(); ok && input.Editable {
						events := objc.ID(objc.GetClass("NSArray")).Send(sel("arrayWithObject:"), event)
						w.interpretingKey = ui.KeyEvent{Shift: flags&(1<<17) != 0, Ctrl: flags&(1<<18) != 0, Alt: flags&(1<<19) != 0, Command: cmd, Super: cmd, Repeat: event.Send(sel("isARepeat")) != 0}
						id.Send(sel("interpretKeyEvents:"), events)
						w.interpretingKey = ui.KeyEvent{}
						return
					}
				}
				handled := false
				if key != "" {
					var err error
					handled, err = w.dispatchKey(ui.KeyEvent{Key: key, Up: up, Shift: flags&(1<<17) != 0, Command: cmd, Ctrl: flags&(1<<18) != 0, Alt: flags&(1<<19) != 0, Super: cmd, Repeat: event.Send(sel("isARepeat")) != 0})
					if err != nil {
						log.Print(err)
					}
				}
				if !up && !cmd && flags&(1<<18) == 0 && (key == "" || key == "Space") {
					chars := event.Send(sel("characters"))
					text := objc.Send[string](chars, sel("UTF8String"))
					if err := w.textInput(text); err != nil {
						log.Print(err)
					}
				}
				if windows[id] != w {
					return
				}
				dirty := w.surface.TakeDirty()
				if canCoalesce && !handled && !dirty && w.displayLink != 0 {
					// A non-consuming application handler may still have
					// updated its model. Rebuild on the pending display tick
					// instead of presenting twice for the same keystroke.
					w.pendingMount = w.pendingMount || w.content.HandleKey != nil
					return
				}
				if handled || w.content.HandleKey != nil || dirty {
					repaint(w)
				}
			})
		}
	}
	wheel := func(id objc.ID, _ objc.SEL, event objc.ID) {
		guard(func() {
			w := windows[id]
			if w == nil {
				return
			}
			w.surface.Advance(time.Since(w.start))
			p := objc.Send[point](event, sel("locationInWindow"))
			factor := 1.
			if event.Send(sel("hasPreciseScrollingDeltas")) == 0 {
				factor = 16
			}
			err := w.surface.Wheel(ui.WheelEvent{X: p.X, Y: float64(w.height) - p.Y, DeltaX: -objc.Send[float64](event, sel("scrollingDeltaX")) * factor, DeltaY: -objc.Send[float64](event, sel("scrollingDeltaY")) * factor})
			if err != nil {
				log.Print(err)
			}
			if w.surface.TakeDirty() {
				repaint(w)
			}
		})
	}
	if err := registerAccessibility(repaint); err != nil {
		return err
	}
	viewClass, err := objc.RegisterClass("OmniGoUIAppCanvas", objc.GetClass("NSImageView"), []*objc.Protocol{objc.GetProtocol("NSTextInputClient")}, nil, append([]objc.MethodDef{
		{Cmd: sel("omniDisplayTick:"), Fn: func(id objc.ID, _ objc.SEL, link objc.ID) {
			guard(func() {
				if w := windows[id]; w != nil && w.displayLink == link {
					w.lastTick = time.Now()
					if err := paintFrame(w, h, true); err != nil {
						log.Printf("host animation: %v", err)
					}
				}
			})
		}},
		{Cmd: sel("layout"), Fn: func(id objc.ID, cmd objc.SEL) {
			id.SendSuper(cmd)
			if w := windows[id]; w != nil {
				w.positionWindowButtons()
			}
		}},
		{Cmd: sel("acceptsFirstResponder"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: sel("scrollWheel:"), Fn: wheel},
		{Cmd: sel("mouseMoved:"), Fn: pointer("move")},
		{Cmd: sel("mouseExited:"), Fn: pointer("leave")},
		{Cmd: sel("rightMouseDown:"), Fn: pointer("down", 1)},
		{Cmd: sel("rightMouseUp:"), Fn: pointer("up", 1)},
		{Cmd: sel("mouseDown:"), Fn: pointer("down")}, {Cmd: sel("mouseDragged:"), Fn: pointer("move")}, {Cmd: sel("mouseUp:"), Fn: pointer("up")},
		{Cmd: sel("keyDown:"), Fn: keyboard(false)}, {Cmd: sel("keyUp:"), Fn: keyboard(true)},
	}, append(append(nativeTextMethods(repaint), nativeEditMethods(repaint)...), canvasAccessibilityMethods()...)...))
	if err != nil {
		return err
	}
	delegateClass, err := objc.RegisterClass("OmniGoUIAppWindowDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("windowDidChangeOcclusionState:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			guard(func() {
				if w := windows[n.Send(sel("object")).Send(sel("contentView"))]; w != nil {
					w.frameVisibilityChanged(h, repaint)
				}
			})
		}},
		// Activation can move the standard buttons after the content view's
		// layout pass. Reapply their origins after AppKit updates the window
		// without requesting a paint or changing the current responder.
		{Cmd: sel("windowDidUpdate:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			guard(func() {
				if w := windows[n.Send(sel("object")).Send(sel("contentView"))]; w != nil {
					w.positionWindowButtons()
				}
			})
		}},
		{Cmd: sel("windowDidResize:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			guard(func() {
				native := n.Send(sel("object"))
				for _, w := range windows {
					if w.native != native {
						continue
					}
					bounds := objc.Send[rect](w.view, sel("bounds"))
					width, height := int(bounds.S.W), int(bounds.S.H)
					if width <= 0 || height <= 0 || (width == w.width && height == w.height) {
						return
					}
					if err := w.surface.Resize(width, height); err != nil {
						log.Printf("host resize: %v", err)
						return
					}
					w.width, w.height = width, height
					repaint(w)
					return
				}
			})
		}},
		{Cmd: sel("windowShouldClose:"), Fn: func(_ objc.ID, _ objc.SEL, native objc.ID) bool {
			allowed := false
			guard(func() {
				for _, w := range windows {
					if w.native == native {
						allowed = w.content.CanClose == nil || w.content.CanClose()
						return
					}
				}
				allowed = true
			})
			return allowed
		}},
		{Cmd: sel("windowWillClose:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			guard(func() {
				native := n.Send(sel("object"))
				if cancel := nativeDialogOwners[native]; cancel != nil {
					cancel()
				}
				for id, w := range windows {
					if w.native == native {
						w.suspendFrames()
						w.timer = nil
						w.cancel()
						closeNativeText(w)
						closeAccessibility(w)
						if w.idle != nil {
							w.idle.Stop()
						}
						if w.metalLayer != 0 {
							w.metalLayer.Send(sel("removeFromSuperlayer"))
							w.metalLayer = 0
						}
						guard(w.content.close)
						_ = w.surface.Close()
						w.closePages()
						delete(windows, id)
						if len(windows) == 0 {
							frames.reset()
							if options.Window.URL == "" {
								options.OnQuit()
							}
						}
						for name, entry := range byName {
							if entry == w {
								delete(byName, name)
							}
						}
						w.releaseButtonParents()
						w.native.Send(sel("autorelease"))
						w.native = 0
						break
					}
				}
			})
		}},
		{Cmd: sel("windowDidResignKey:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			guard(func() {
				for _, w := range windows {
					if w.native == n.Send(sel("object")) {
						_ = w.surface.Advance(time.Since(w.start))
						w.surface.CancelComposition()
						w.discardingText = true
						w.textContext.Send(sel("discardMarkedText"))
						w.discardingText = false
						w.surface.SetActive(false)
						_, _ = w.pointer(ui.PointerEvent{Kind: "cancel"})
						repaint(w)
					}
				}
			})
		}},
		{Cmd: sel("windowDidBecomeKey:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			guard(func() {
				for _, w := range windows {
					if w.native == n.Send(sel("object")) {
						_ = w.surface.Advance(time.Since(w.start))
						w.surface.SetActive(true)
						repaint(w)
					}
				}
			})
		}},
		{Cmd: sel("windowDidChangeBackingProperties:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			guard(func() {
				for _, w := range windows {
					if w.native == n.Send(sel("object")) {
						repaint(w)
					}
				}
			})
		}},
		{Cmd: sel("windowDidDeminiaturize:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			guard(func() {
				for _, w := range windows {
					if w.native == n.Send(sel("object")) {
						repaint(w)
					}
				}
			})
		}},
	})
	if err != nil {
		return err
	}
	delegate := objc.ID(delegateClass).Send(sel("new"))
	defer delegate.Send(sel("release"))
	h.open = func(id string, dark bool) error {
		name := fmt.Sprintf("%s/%t", id, dark)
		if w := byName[name]; w != nil {
			w.native.Send(sel("deminiaturize:"), objc.ID(0))
			w.native.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
			w.layoutWindowButtons()
			app.Send(sel("activateIgnoringOtherApps:"), true)
			return nil
		}

		if options.CreateWindow == nil {
			return fmt.Errorf("host: no window factory configured")
		}
		w := &window{dark: dark, start: time.Now()}
		life, cancel := context.WithCancel(h.ctx)
		w.cancel = cancel
		opened := false
		defer func() {
			if !opened {
				cancel()
			}
		}()
		services := WindowServices{Context: life, SupportsTitleBar: true, WriteClipboard: func(value string) bool { return board.WriteText(life, value) == nil }}
		services.NewWebView = func(o WebViewOptions) (EmbeddedPage, error) {
			if err := life.Err(); err != nil {
				return nil, err
			}
			return w.newPage(o)
		}
		services.RunTask = h.taskRunner(life, func() {
			if windows[w.view] == w {
				repaint(w)
			}
		})
		services.NativeHandle = func() uintptr {
			if life.Err() != nil {
				return 0
			}
			return uintptr(w.native)
		}
		services.Invalidate = func() {
			if life.Err() == nil && windows[w.view] == w {
				w.pendingMount = true
				repaint(w)
			}
		}
		services.Show = func() {
			if life.Err() == nil && w.native != 0 {
				w.native.Send(sel("deminiaturize:"), objc.ID(0))
				w.native.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
				w.layoutWindowButtons()
				app.Send(sel("activateIgnoringOtherApps:"), true)
			}
		}
		services.Close = func() {
			if life.Err() == nil && w.native != 0 {
				w.native.Send(sel("performClose:"), objc.ID(0))
			}
		}
		services.SetTitle = func(title string) {
			if life.Err() == nil && w.native != 0 {
				w.native.Send(sel("setTitle:"), stringID(title))
			}
		}
		content, err := options.CreateWindow(id, dark, services)
		if err != nil {
			return err
		}
		closeContent := content.Close
		content.Close = func() {
			cancel()
			if closeContent != nil {
				closeContent()
			}
		}
		content, err = content.Normalize()
		if err != nil {
			content.close()
			return err
		}
		w.content = content
		viewWidth, viewHeight := content.Width, content.Height
		surface, err := ui.NewSurface(viewWidth, viewHeight, ui.NewTheme(dark))
		if err != nil {
			content.close()
			return err
		}
		w.width, w.height, w.surface = viewWidth, viewHeight, surface
		if content.RetainOnBindingChange {
			queued := false
			surface.SetBindingInvalidator(func() {
				if queued || life.Err() != nil {
					return
				}
				queued = true
				h.control(func() {
					queued = false
					if life.Err() == nil && windows[w.view] == w && surface.BindingsPending() {
						repaint(w)
					}
				})
			})
		}
		w.accessRevision = 0
		surface.SetNativeSelectPresenter(func(items []ui.MenuItem, x, y float64) bool { return w.presentContextMenu(items, x, y, h) })
		if content.NativeContextMenus {
			surface.SetContextMenuPresenter(func(items []ui.MenuItem, x, y float64) bool { return w.presentContextMenu(items, x, y, h) })
		}
		w.native = objc.ID(objc.GetClass("NSWindow")).Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"), rect{S: size{W: float64(viewWidth), H: float64(viewHeight)}}, uint64(1|2|4|8), uint64(2), false)
		w.native.Send(sel("setCollectionBehavior:"), uint64(1<<7))
		if content.MinWidth > 0 || content.MinHeight > 0 {
			w.native.Send(sel("setContentMinSize:"), size{W: float64(content.MinWidth), H: float64(content.MinHeight)})
		}
		w.native.Send(sel("setReleasedWhenClosed:"), false)
		w.native.Send(sel("setAcceptsMouseMovedEvents:"), true)
		w.native.Send(sel("setTitle:"), stringID(content.Title))
		w.native.Send(sel("setDelegate:"), delegate)
		w.view = objc.ID(viewClass).Send(sel("alloc")).Send(sel("initWithFrame:"), rect{S: size{W: float64(viewWidth), H: float64(viewHeight)}})
		w.view.Send(sel("setAutoresizingMask:"), uint64(2|16))
		w.view.Send(sel("setImageScaling:"), uint64(2))
		tracking := objc.ID(objc.GetClass("NSTrackingArea")).Send(sel("alloc")).Send(sel("initWithRect:options:owner:userInfo:"), rect{}, uint64(1|2|0x20|0x200), w.view, objc.ID(0))
		w.view.Send(sel("addTrackingArea:"), tracking)
		tracking.Send(sel("release"))
		w.native.Send(sel("setContentView:"), w.view)
		w.view.Send(sel("release"))
		pages := content.WebViews
		if content.WebView != nil {
			pages = append([]WebViewOptions{*content.WebView}, pages...)
		}
		for _, config := range pages {
			if _, err := w.newPage(config); err != nil {
				w.closePages()
				w.native.Send(sel("close"))
				w.native.Send(sel("release"))
				surface.Close()
				content.close()
				return err
			}
		}
		w.renderer = w.content.configureRenderer(surface, openWindowGPU)
		windows[w.view] = w
		byName[name] = w
		if err := paint(w, h); err != nil {
			w.native.Send(sel("close"))
			return err
		}
		if life.Err() != nil {
			if windows[w.view] == w {
				w.native.Send(sel("close"))
			}
			return life.Err()
		}
		opened = true
		w.native.Send(sel("center"))
		w.native.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
		w.layoutWindowButtons()
		w.native.Send(sel("makeFirstResponder:"), w.view)
		app.Send(sel("activateIgnoringOtherApps:"), true)
		// Start animated windows after they are visible.
		if _, scheduled := surface.NextWakeup(); scheduled {
			repaint(w)
		}
		return nil
	}
	if options.OnOpenFiles != nil || options.OnOpenFile != nil || options.OnOpenURL != nil {
		callbacks := desktopCallbacks
		callbacks.OpenFiles = options.OnOpenFiles
		callbacks.OpenFile, callbacks.OpenURL = options.OnOpenFile, options.OnOpenURL
		callbacks.Quit = options.OnQuit
		if err := ConfigureDesktop(callbacks); err != nil {
			return err
		}
		defer func() {
			app.Send(sel("setDelegate:"), objc.ID(0))
			desktopCallbacks = DesktopCallbacks{}
		}()
	}
	if options.Window.URL != "" {
		closeShell, err := openShell(app, options.Window, options.OnQuit, h)
		if err != nil {
			return err
		}
		defer closeShell()
		defer h.closeDialog()
	} else if err := h.open(options.InitialWindow, false); err != nil {
		return err
	}
	// Readiness includes successful creation of the initial window. Callbacks
	// may enqueue work now; the native loop below will service that work.
	if options.OnReady != nil {
		options.OnReady(h)
	}
	go func() {
		<-ctx.Done()
		h.control(func() {
			h.closeDialog()
			for tray := range h.trays {
				tray.driver.dismiss()
			}
			app.Send(sel("stop:"), objc.ID(0))
			event := objc.ID(objc.GetClass("NSEvent")).Send(sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"), uint64(15), point{}, uint64(0), float64(0), int64(0), objc.ID(0), int16(0), int64(0), int64(0))
			app.Send(sel("postEvent:atStart:"), event, true)
		})
	}()
	app.Send(sel("run"))
	h.closeDialog()
	for _, w := range windows {
		w.native.Send(sel("close"))
	}
	return nil
}
func paint(w *window, h *Controller) error { return paintFrame(w, h, false) }

func paintFrame(w *window, h *Controller, animation bool) error {
	began := time.Now()
	rebuild := w.pendingMount
	if rebuild {
		animation = false
		w.pendingMount = false
	}
	if w.content.TitleBarHidden != nil {
		if hidden := w.content.TitleBarHidden(); w.titlebarHidden != hidden {
			w.setTitlebarHidden(hidden)
		}
	}
	w.layoutWindowButtons()
	if w.timer != nil {
		w.timer.Stop()
		w.frameDeadline = time.Time{}
	}
	if w.content.BeforeRender != nil {
		if err := w.content.BeforeRender(w.surface); err != nil {
			return err
		}
	}
	// Synchronous application actions may close this window while a native
	// sheet's nested event loop is running. Do not mount or present afterward.
	if windows[w.view] != w {
		return nil
	}
	patch := !rebuild && w.content.RetainOnBindingChange && w.surface.BindingsPending()
	if patch {
		if err := w.surface.FlushBindings(); err != nil {
			return err
		}
		if windows[w.view] != w {
			return nil
		}
	}
	if animation && w.content.AnimationFrame != nil {
		if err := w.content.AnimationFrame(w.surface); err != nil {
			return err
		}
		if windows[w.view] != w {
			return nil
		}
	} else if !patch {
		view := w.content.View()
		if windows[w.view] != w {
			return nil
		}
		if err := w.surface.Mount(view); err != nil {
			return err
		}
		if w.content.AfterMount != nil {
			w.content.AfterMount(w.surface)
			if windows[w.view] != w {
				return nil
			}
		}
	}
	w.surface.Advance(time.Since(w.start))
	syncNativeInputFocus(w)
	w.surface.SyncNativeViews()
	syncAccessibility(w)
	scale := windowDouble()(w.native, sel("backingScaleFactor"))
	if err := w.presentControls(scale, h); err != nil {
		return err
	}
	// The presented frame reflects every pending change; future events start
	// from a clean slate so no-op input can skip the whole pipeline.
	w.surface.TakeDirty()
	if w.imeFocus != "" {
		w.view.Send(sel("inputContext")).Send(sel("invalidateCharacterCoordinates"))
	}
	if windows[w.view] != w {
		return nil
	}
	if !w.visibleForPaint() {
		w.suspendFrames()
		return nil
	}
	w.framesSuspended = false
	var delay time.Duration
	var scheduled bool
	if w.surface.NeedsAnimation() && w.startDisplayLink() {
		// A visible window can miss ticks during display changes. Keep a
		// bounded fallback deadline, cancelled by the next real tick.
		period := w.framePeriod()
		interval := w.cadence.delay(began, time.Now(), period)
		if !w.lastTick.IsZero() && began.Sub(w.lastTick) < period {
			interval = 2 * period
		}
		delay, scheduled = w.surface.NextWakeupForFrame(interval)
	} else {
		w.stopDisplayLink()
		delay, scheduled = w.surface.NextWakeupForFrame(w.cadence.delay(began, time.Now(), w.framePeriod()))
	}
	if scheduled {
		w.frameDeadline = time.Now().Add(delay)
		if w.timer != nil {
			w.timer.Reset(delay)
			return nil
		}
		w.timer = time.AfterFunc(delay, func() {
			_, err := h.post(h.ctx, func() error {
				// Reset can race a previously queued delivery. Only the UI
				// thread consumes the current deadline, at most once.
				if windows[w.view] != w || w.frameDeadline.IsZero() || time.Now().Before(w.frameDeadline) {
					return nil
				}
				w.frameDeadline = time.Time{}
				if !w.visibleForPaint() {
					w.suspendFrames()
					return nil
				}
				return paintFrame(w, h, w.surface.NeedsAnimation())
			})
			if err != nil && h.ctx.Err() == nil {
				log.Printf("host animation scheduling: %v", err)
			}
		})
	}
	return nil
}
