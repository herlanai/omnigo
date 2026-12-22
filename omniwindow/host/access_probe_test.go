//go:build (windows || (linux && !android)) && (amd64 || arm64)

package host

import (
	"context"
	"os"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

const accessProbeTitle = "OmniGo Accessible Controls Probe"

func TestDesktopAccessibilityNative(t *testing.T) {
	if os.Getenv("OMNIGO_DESKTOP_PROBE") != "1" {
		t.Skip("requires OS accessibility services and display")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	done := make(chan error, 1)
	var hwnd uintptr
	var clicks int
	buffer := ui.NewTextBuffer("Before")
	err := Run(ctx, Options{InitialWindow: "access", CreateWindow: func(_ string, _ bool, env WindowServices) (ContentWindowOptions, error) {
		return ContentWindowOptions{Title: accessProbeTitle, Width: 560, Height: 390, DisableGPU: true, AfterMount: func(*ui.Surface) { hwnd = env.NativeHandle() }, View: func() *ui.Element {
			return ui.Column("column",
				ui.Button("press", "Activate", func() { clicks++ }),
				ui.Button("disabled", "Disabled", func() { clicks += 100 }).Disabled(true),
				ui.Input("edit", "Document", buffer),
			).Padding(16).Gap(8)
		}}, nil
	}, OnReady: func(h *Controller) {
		handle := hwnd
		go func() {
			done <- probeAccessibility(ctx, handle)
			cancel()
		}()
	}})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case problem := <-done:
		if problem != nil {
			t.Fatal(problem)
		}
	default:
		t.Fatal("probe ended without OS accessibility result")
	}
	if clicks != 1 || buffer.String() != "After 你好" {
		t.Fatalf("native action result clicks=%d text=%q", clicks, buffer.String())
	}
}
