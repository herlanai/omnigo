//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/nativewindow"
)

func TestSoftwareSurfaceInputResizeAndTeardown(t *testing.T) {
	for _, dark := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		s, err := ui.NewSurface(360, 240, ui.NewTheme(dark))
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		buffer := ui.NewTextBuffer("")
		count, closed := 0, 0
		readOnly := false
		w := &softwareWindow{ctx: ctx, cancel: cancel, start: time.Now(), surface: s, content: ContentWindowOptions{
			View: func() *ui.Element {
				snapshot := count
				return ui.Column("root", ui.Button("add", "Add", func() { count = snapshot + 1 }), ui.Input("edit", "Edit", buffer).ReadOnly(readOnly), ui.Button("disabled", "Disabled", func() { t.Fatal("disabled") }).Disabled(true)).Gap(8).Padding(16)
			},
			HandleText: func(v string) bool { return v == "blocked" },
			Close: func() {
				closed++
				if ctx.Err() == nil {
					t.Fatal("worker context outlived close")
				}
			},
		}}
		if err := w.mount(); err != nil {
			t.Fatal(err)
		}
		send := func(e nativewindow.Event) {
			t.Helper()
			if err := w.event(e); err != nil {
				t.Fatal(err)
			}
		}
		click := func(id string, blur bool) {
			r, ok := s.Bounds(id)
			if !ok {
				t.Fatal(id)
			}
			e := nativewindow.Event{Kind: "down", X: r.X + r.W/2, Y: r.Y + r.H/2}
			send(e)
			if blur {
				send(nativewindow.Event{Kind: "blur"})
				send(nativewindow.Event{Kind: "focus"})
			}
			e.Kind = "up"
			send(e)
		}
		click("add", true)
		click("add", false)
		click("add", false)
		click("disabled", false)
		if count != 2 {
			t.Fatalf("stale view or uncancelled click: %d", count)
		}
		if !s.Focus("edit") {
			t.Fatal("focus")
		}
		send(nativewindow.Event{Kind: "composition", Text: "ni"})
		if buffer.Composition() != "ni" || buffer.String() != "" {
			t.Fatal("composition committed early")
		}
		send(nativewindow.Event{Kind: "blur"})
		if buffer.Composition() != "" {
			t.Fatal("marked text survived blur")
		}
		send(nativewindow.Event{Kind: "focus"})
		send(nativewindow.Event{Kind: "resize", Width: 420, Height: 300})
		send(nativewindow.Event{Kind: "text", Text: "你"})
		send(nativewindow.Event{Kind: "text", Text: "blocked"})
		readOnly = true
		first, err := w.paint(420, 300)
		if err != nil || first.Bounds() != image.Rect(0, 0, 420, 300) {
			t.Fatal(err)
		}
		send(nativewindow.Event{Kind: "text", Text: "rejected"})
		if buffer.String() != "你" {
			t.Fatal(buffer.String())
		}
		next, err := w.paint(420, 300)
		if err != nil || first != next {
			t.Fatal("failed frame reuse", err)
		}
		failure := errors.New("before render")
		w.content.BeforeRender = func(*ui.Surface) error { return failure }
		if _, err := w.paint(420, 300); !errors.Is(err, failure) {
			t.Fatal(err)
		}
		w.close()
		w.close()
		if closed != 1 || w.frame != nil {
			t.Fatal("incorrect close")
		}
	}
}

func TestSoftwareInputRectangle(t *testing.T) {
	s, err := ui.NewSurface(400, 220, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	w := softwareWindow{surface: s}
	b := ui.NewTextBuffer("A😀")
	if err := s.Mount(ui.Column("form", ui.Input("input", "Edit", b), ui.Input("other", "Read", b).ReadOnly(true)).Padding(12)); err != nil {
		t.Fatal(err)
	}
	if !w.inputRect().Empty() || !s.Focus("input") {
		t.Fatal("initial focus")
	}
	start := w.inputRect()
	if start.Empty() {
		t.Fatal("missing caret for supplementary character")
	}
	s.SetComposition("pin")
	marked := w.inputRect()
	if marked.Min.X <= start.Min.X || marked.Min.Y != start.Min.Y {
		t.Fatal(start, marked)
	}
	s.CancelComposition()
	if w.inputRect() != start {
		t.Fatal("cancelled composition displaced insertion point")
	}
	if !s.Focus("other") || !w.inputRect().Empty() {
		t.Fatal("unexpected read-only IME target")
	}
}
