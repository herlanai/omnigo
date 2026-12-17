//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"context"
	"errors"
	"image"
	"math"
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

func TestSoftwareFractionalDPI(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, err := ui.NewSurface(361, 219, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		buf := ui.NewTextBuffer("文😀")
		var clicks int
		var point ui.PointerEvent
		w := softwareWindow{surface: s, start: time.Now(), content: ContentWindowOptions{
			View: func() *ui.Element {
				return ui.Column("root", ui.Input("edit", "Text", buf), ui.Button("button", "Test", func() { clicks++ })).Padding(16).Gap(12)
			},
			HandlePointer: func(e ui.PointerEvent) bool { point = e; return false },
		}}
		if err := w.mount(); err != nil {
			t.Fatal(err)
		}
		for _, dpi := range []int{96, 120, 144, 168, 192, 216, 288, 96} {
			if !s.Focus("edit") {
				t.Fatal("focus")
			}
			s.SetComposition("pin")
			width, height := (361*dpi+95)/96, (219*dpi+95)/96
			if err := w.event(nativewindow.Event{Kind: "resize", Width: width, Height: height, DPI: dpi}); err != nil {
				t.Fatal(err)
			}
			frame, err := w.paint(width, height)
			if err != nil || frame.Bounds() != image.Rect(0, 0, width, height) || w.logical(width) != 361 || w.logical(height) != 219 {
				t.Fatalf("DPI %d dimensions: %v", dpi, err)
			}
			if s.Focused() != "edit" || buf.Composition() != "pin" {
				t.Fatal("lost preedit")
			}
			scale := float64(dpi) / 96
			st, _ := s.NativeText()
			r, _ := s.NativeTextRect(st.Selected.Location + st.Selected.Length)
			caret := w.inputRect()
			if math.Abs(float64(caret.Min.X)-r.X*scale) > 0.5 || float64(caret.Min.Y) > r.Y*scale || float64(caret.Max.Y) < (r.Y+r.H)*scale {
				t.Fatal(dpi, caret, r)
			}
			s.CancelComposition()
			b, ok := s.Bounds("button")
			if !ok {
				t.Fatal("missing button")
			}
			x, y := b.X+b.W/2, b.Y+b.H/2
			before := clicks
			for _, kind := range []string{"down", "up"} {
				if err := w.event(nativewindow.Event{Kind: kind, X: x * scale, Y: y * scale}); err != nil {
					t.Fatal(err)
				}
			}
			if clicks != before+1 || point.X != x || point.Y != y {
				t.Fatalf("DPI %d pointer %+v, clicks %d", dpi, point, clicks)
			}
			if err := w.event(nativewindow.Event{Kind: "move", X: -1, Y: -1}); err != nil || point.Kind != "leave" {
				t.Fatal("missed pointer exit", err)
			}
			// Arbitrary WM_SIZE values need not be multiples of the DPI.
			cropped, err := w.paint(width+1, height+1)
			if err != nil || cropped.Bounds() != image.Rect(0, 0, width+1, height+1) || cropped.RGBAAt(width, height).A == 0 {
				t.Fatal(dpi, "unpainted client edge", err)
			}
		}
	}
}

func TestAnimationTickRetainsMountedTree(t *testing.T) {
	s, err := ui.NewSurface(120, 90, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var built, updated, painted, after int
	w := softwareWindow{surface: s, start: time.Now(), content: ContentWindowOptions{
		View: func() *ui.Element {
			built++
			return ui.Column("root", ui.Text("v", "old").Height(24).Width(80), ui.Canvas("art", "draw", func(*ui.Painter, ui.Rect) { painted++ }).Height(32).Animate(true))
		},
		AfterMount:     func(*ui.Surface) { after++ },
		AnimationFrame: func(s *ui.Surface) error { updated++; return s.UpdateText("v", "new") },
	}}
	opts := w.options()
	if _, err := opts.Paint(120, 90); err != nil {
		t.Fatal(err)
	}
	if _, err := opts.PaintTick(120, 90); err != nil {
		t.Fatal(err)
	}
	if built != 1 || after != 1 || updated != 1 || painted != 2 || s.Accessibility()[0].Value != "new" {
		t.Fatal(built, after, updated, painted, s.Accessibility())
	}
	if _, err := opts.Paint(120, 90); err != nil {
		t.Fatal(err)
	}
	if built != 2 || after != 2 || updated != 1 || painted != 3 || s.Accessibility()[0].Value != "old" {
		t.Fatal("invalidation failed to rebuild")
	}
}
