//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"context"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/state"
	"github.com/herlanai/omnigo/omniwindow/nativewindow"
)

func TestSoftwareBindingRefresh(t *testing.T) {
	s, _ := ui.NewSurface(320, 200, ui.NewTheme(false))
	ctx, cancel := context.WithCancel(t.Context())
	value := state.New(nil, "Old")
	builds := 0
	w := &softwareWindow{surface: s, ctx: ctx, cancel: cancel, start: time.Now(), content: ContentWindowOptions{
		RetainOnBindingChange: true,
		HandleKey:             func(ui.KeyEvent) bool { value.Set("New"); return true },
		View:                  func() *ui.Element { builds++; return ui.Text("value", "").BindText(value).Width(120) },
	}}
	defer w.close()
	if err := w.mount(); err != nil {
		t.Fatal(err)
	}
	if err := w.event(nativewindow.Event{Kind: "key", Key: "Enter"}); err != nil {
		t.Fatal(err)
	}
	if frame, err := w.paint(320, 200); err != nil || frame == nil || builds != 1 || s.Accessibility()[0].Value != "New" {
		t.Fatal("stale or rebuilt", builds, err)
	}
	value.Set("Third")
	w.services(&Controller{}).Invalidate()
	if _, err := w.paint(320, 200); err != nil || builds != 2 {
		t.Fatal("force rebuild ignored", builds, err)
	}
}

func TestSoftwareShortcutPriority(t *testing.T) {
	s, err := ui.NewSurface(320, 200, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var state ui.ShortcutRecorderState
	var intercepted bool
	w := &softwareWindow{surface: s, ctx: ctx, cancel: cancel, start: time.Now(), content: ContentWindowOptions{
		View:      func() *ui.Element { return ui.ShortcutRecorder("key", "Record", &state) },
		HandleKey: func(ui.KeyEvent) bool { intercepted = true; return true },
	}}
	defer w.close()
	if err := w.mount(); err != nil {
		t.Fatal(err)
	}
	if err := s.AccessibilityAction("key", "press", ""); err != nil {
		t.Fatal(err)
	}
	k := nativewindow.Event{Kind: "key", Key: "V", Command: true, Ctrl: true}
	if err := w.event(k); err != nil || intercepted || state.Shortcut.Accelerator() != "Ctrl+V" {
		t.Fatal(err, intercepted, state)
	}
	if err := w.event(k); err != nil || !intercepted {
		t.Fatal("normal handler not restored", err)
	}
}
