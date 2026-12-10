package terminal

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
)

func TestLiveSelectionCopyAndInput(t *testing.T) {
	screen, _ := NewScreen(12, 3)
	screen.Feed([]byte("hello world\r\n中文 test"))
	surface, _ := ui.NewSurface(400, 200, ui.NewTheme(false))
	defer surface.Close()
	selection := &SelectionState{}
	buffer := ui.NewTextBuffer("")
	sent := ""
	build := func(disabled bool) {
		surface.Mount(View("term", screen, ViewOptions{Selection: selection, InputBuffer: buffer, OnInput: func(b []byte) { sent += string(b) }}).Disabled(disabled))
	}
	build(false)
	advance, height, _ := ui.MonospaceFamilyMetrics("", 13)
	pointer := func(kind string, x, y float64, shift bool) {
		if err := surface.Pointer(ui.PointerEvent{Kind: kind, X: x * advance, Y: y * height, Shift: shift}); err != nil {
			t.Fatal(err)
		}
	}
	pointer("down", 0, .5, false)
	pointer("move", 5, .5, false)
	pointer("up", 5, .5, false)
	if got, ok := surface.CopySelection(); !ok || got != "hello" {
		t.Fatalf("copy=%q ok=%v", got, ok)
	}
	build(false)
	pointer("down", 4, 1.5, true)
	pointer("up", 4, 1.5, true)
	if got, ok := surface.CopySelection(); !ok || got != "hello world\n中文" {
		t.Fatalf("multi copy=%q ok=%v", got, ok)
	}
	if _, err := surface.Render(); err != nil {
		t.Fatal(err)
	}
	if sent != "" {
		t.Fatal("selection sent PTY input")
	}
	surface.TextInput("x")
	if sent != "x" {
		t.Fatal("selection blocked keyboard")
	}
	build(true)
	pointer("down", 0, .5, false)
	pointer("up", 1, .5, false)
	if _, ok := surface.CopySelection(); ok {
		t.Fatal("disabled selection copied")
	}
}

func TestHistorySnapshotStableAcrossEviction(t *testing.T) {
	screen, _ := NewScreen(8, 2)
	screen.HistoryLimit = 2
	screen.Feed([]byte("one\r\ntwo\r\nthree\r\nfour"))
	View("term", screen, ViewOptions{ScrollState: &ui.ScrollState{}})
	old := screen.historyView
	first := old[0][0].Rune
	screen.Feed([]byte("\r\nfive\r\nsix"))
	if old[0][0].Rune != first {
		t.Fatal("retained view history was mutated")
	}
	View("term", screen, ViewOptions{ScrollState: &ui.ScrollState{}})
	if len(screen.historyView) != 2 || screen.historyView[0][0].Rune != 't' {
		t.Fatalf("fresh history stale: %+v", screen.historyView)
	}
}
