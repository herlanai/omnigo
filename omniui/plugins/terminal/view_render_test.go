package terminal

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTerminalCursorShapesAndFlatFocusAtDPI(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		for _, mode := range []string{"2", "4", "6"} {
			screen, _ := NewScreen(10, 3)
			screen.Feed([]byte("\x1b[2;4H\x1b[" + mode + " q"))
			bg, fg := color.NRGBA{240, 240, 240, 255}, color.NRGBA{10, 20, 30, 255}
			s, _ := ui.NewSurface(200, 100, ui.NewTheme(false))
			defer s.Close()
			s.Mount(View("term", screen, ViewOptions{Background: &bg, Foreground: &fg, OnInput: func([]byte) {}}))
			s.Focus("term")
			advance, height, _ := ui.MonospaceFamilyMetrics("", 13)
			frame, err := s.RenderScaled(scale, nil)
			if err != nil {
				t.Fatal(err)
			}
			sample := func(x, y float64) color.NRGBA {
				return color.NRGBAModel.Convert(frame.At(int(x*scale), int(y*scale))).(color.NRGBA)
			}
			if got := sample(1, 1); got != bg {
				t.Fatalf("scale=%v generic focus frame leaked: %v", scale, got)
			}
			x, y := 3*advance, height
			inside := sample(x+advance/2, y+height/2)
			if mode == "2" && inside != fg {
				t.Fatalf("block cursor not filled: %v", inside)
			}
			if mode != "2" && inside != bg {
				t.Fatalf("bar/underline filled whole cell: %v", inside)
			}
			if mode == "4" && sample(x+advance/2, y+height-1) != fg {
				t.Fatal("underline absent")
			}
			if mode == "6" && sample(x+1, y+height/2) != fg {
				t.Fatal("bar absent")
			}
			s.SetActive(false)
			frame, err = s.RenderScaled(scale, nil)
			if err != nil {
				t.Fatal(err)
			}
			if sample(x+advance/2, y+height/2) != bg {
				t.Fatal("inactive cursor must be hollow")
			}
		}
	}
}
func TestTerminalPowerlineWideCellsAndBlink(t *testing.T) {
	screen, _ := NewScreen(12, 3)
	screen.Feed([]byte("\x1b[31m\ue0b0\x1b[0m中A\r\n┌──┐\r\n└──┘\x1b[?25l"))
	s, _ := ui.NewSurface(300, 100, ui.NewTheme(false))
	defer s.Close()
	s.Mount(View("term", screen, ViewOptions{}))
	advance, height, _ := ui.MonospaceFamilyMetrics("", 13)
	for _, scale := range []float64{1, 2} {
		frame, err := s.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := color.NRGBAModel.Convert(frame.At(int(advance*.25*scale), int(height*.5*scale))).(color.NRGBA)
		if got != ansiColors[1] {
			t.Fatalf("powerline triangle missing scale=%v pixel=%v", scale, got)
		}
	}
	screen.Feed([]byte("\x1b[?25h\x1b[1 q\x1b[1;9H"))
	s.Mount(View("term", screen, ViewOptions{OnInput: func([]byte) {}}))
	s.Focus("term")
	s.Advance(0)
	on, _ := s.Render()
	s.Advance(700 * time.Millisecond)
	off, _ := s.Render()
	x, y := int(8.5*advance), int(height/2)
	if on.RGBAAt(x, y) == off.RGBAAt(x, y) {
		t.Fatal("blinking active block did not change")
	}
}
func TestTerminalBlinkWakeups(t *testing.T) {
	screen, _ := NewScreen(10, 3)
	s, _ := ui.NewSurface(200, 100, ui.NewTheme(false))
	defer s.Close()
	options := ViewOptions{OnInput: func([]byte) {}}
	if err := s.Mount(View("term", screen, options)); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.NextWakeup(); ok {
		t.Fatal("unfocused terminal waking")
	}
	if !s.Focus("term") {
		t.Fatal("focus")
	}
	s.Advance(200 * time.Millisecond)
	if delay, ok := s.NextWakeup(); !ok || delay != 400*time.Millisecond || s.NeedsAnimation() {
		t.Fatalf("blink delay %v", delay)
	}
	s.TakeDirty()
	s.Advance(500 * time.Millisecond)
	if s.TakeDirty() {
		t.Fatal("redrew inside blink interval")
	}
	s.Advance(600 * time.Millisecond)
	if !s.TakeDirty() {
		t.Fatal("blink missed")
	}
	s.SetActive(false)
	if _, ok := s.NextWakeup(); ok {
		t.Fatal("inactive terminal waking")
	}
	s.SetActive(true)
	screen.Feed([]byte("\x1b[2 q"))
	s.Mount(View("term", screen, options))
	if _, ok := s.NextWakeup(); ok {
		t.Fatal("steady cursor waking")
	}
}

func TestTerminalViewportMetricsStable(t *testing.T) {
	for _, family := range []string{"", "system-monospace"} {
		a, h, _ := ui.MonospaceFamilyMetrics(family, 13)
		for i := 0; i < 100; i++ {
			cols, rows := ViewportCells(family, 13, 80*a+viewportScrollbarWidth+.01, 24*h+.01)
			if cols != 80 || rows != 24 {
				t.Fatalf("grid=%dx%d", cols, rows)
			}
		}
	}
}
func BenchmarkTerminalGridRender(b *testing.B) {
	screen, _ := NewScreen(80, 24)
	for i := 0; i < 24; i++ {
		screen.Feed([]byte("\x1b[32mfixed cells 中文 \x1b[1mBold\x1b[0m terminal content 0123456789\r\n"))
	}
	s, _ := ui.NewSurface(800, 500, ui.NewTheme(false))
	defer s.Close()
	s.Mount(View("term", screen, ViewOptions{}))
	s.Render()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := s.Render(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestTerminalBranchIconAndVisualFixtures(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, scale := range []float64{1, 2} {
			screen, _ := NewScreen(82, 17)
			source := "\x1b[32momnigo\x1b[0m \x1b[35m\ue0a0 main\x1b[0m $ ls\r\n" +
				"AGENTS.md          LICENSE              go.mod          omniui\r\n" +
				"CHANGELOG.md       README.md            go.sum          omniweb\r\n" +
				"CONTRIBUTING.md    applications         internal        omniwindow\r\n" +
				"assets             examples             scripts         tools\r\n" +
				"\r\n\x1b[32momnigo\x1b[0m \x1b[35m\ue0a0 main\x1b[0m $ " +
				"\x1b[2 q"
			screen.Feed([]byte(source))
			theme := ui.NewTheme(dark)
			surface, _ := ui.NewSurface(760, 360, theme)
			bg, fg := color.NRGBA{255, 255, 255, 255}, color.NRGBA{30, 30, 30, 255}
			if dark {
				bg = color.NRGBA{30, 31, 31, 255}
				fg = color.NRGBA{225, 225, 225, 255}
			}
			surface.Mount(View("term", screen, ViewOptions{Background: &bg, Foreground: &fg, FontFamily: "system-monospace", OnInput: func([]byte) {}, ScrollState: &ui.ScrollState{}}))
			surface.Focus("term")
			frame, err := surface.RenderScaled(scale, nil)
			if err != nil {
				t.Fatal(err)
			}
			advance, height, _ := ui.MonospaceFamilyMetrics("system-monospace", 13)
			// U+E0A0 is the eighth cell after "omnigo ": it must contain our thin
			// branch geometry, rather than a missing-font rectangular replacement.
			ink := 0
			for y := int(height * .15 * scale); y < int(height*.85*scale); y++ {
				for x := int((7.1 * advance) * scale); x < int((7.9*advance)*scale); x++ {
					pixel := color.NRGBAModel.Convert(frame.At(x, y)).(color.NRGBA)
					if pixel.R > pixel.G+30 && pixel.B > pixel.G+30 {
						ink++
					}
				}
			}
			if ink < 3 {
				t.Fatalf("branch glyph missing dark=%v scale=%v", dark, scale)
			}
			if dir := os.Getenv("OMNICODE_TERMINAL_RENDER_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				name := fmt.Sprintf("terminal-grid-dark-%t-%gx.png", dark, scale)
				f, err := os.Create(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, frame)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			surface.Close()
		}
	}
}

func TestTerminalEmptyViewportFocusRoutesToGrid(t *testing.T) {
	screen, _ := NewScreen(20, 2)
	scroll := &ui.ScrollState{}
	sent := ""
	surface, _ := ui.NewSurface(400, 500, ui.NewTheme(false))
	defer surface.Close()
	view := View("term", screen, ViewOptions{ScrollState: scroll, OnInput: func(data []byte) { sent += string(data) }}).Width(400).Height(500)
	if err := surface.Mount(view); err != nil {
		t.Fatal(err)
	}
	grid, _ := surface.Bounds("term")
	if grid.H >= 400 {
		t.Fatal("fixture must have empty viewport below grid")
	}
	surface.Pointer(ui.PointerEvent{Kind: "down", X: 100, Y: 350})
	surface.Pointer(ui.PointerEvent{Kind: "up", X: 100, Y: 350})
	if surface.Focused() != "term" {
		t.Fatalf("blank viewport focused %q instead of terminal", surface.Focused())
	}
	surface.TextInput("echo ok")
	surface.Key(ui.KeyEvent{Key: "Enter"})
	if sent != "echo ok\r" {
		t.Fatalf("blank viewport input=%q", sent)
	}
}
