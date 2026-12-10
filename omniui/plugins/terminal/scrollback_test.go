package terminal

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
)

func TestLiveScrollbackWheelTailAndKeyboard(t *testing.T) {
	screen, _ := NewScreen(20, 4)
	for i := 0; i < 20; i++ {
		screen.Feed([]byte(fmt.Sprintf("row %d\r\n", i)))
	}
	scroll := &ui.ScrollState{}
	var sent string
	surface, _ := ui.NewSurface(300, 100, ui.NewTheme(false))
	defer surface.Close()
	build := func() *ui.Element {
		return View("vt", screen, ViewOptions{ScrollState: scroll, OnInput: func(v []byte) { sent += string(v) }})
	}
	if e := surface.Mount(build()); e != nil {
		t.Fatal(e)
	}
	_, tail := scroll.Limits()
	if tail <= 0 || scroll.Y != tail {
		t.Fatalf("initial tail: %v/%v", scroll.Y, tail)
	}
	if !surface.Focus("vt") {
		t.Fatal("cannot focus live canvas")
	}
	if scroll.Y != tail {
		t.Fatal("focus jumped scrollback")
	}
	surface.Wheel(ui.WheelEvent{X: 50, Y: 30, DeltaY: -120})
	away := scroll.Y
	if away >= tail {
		t.Fatal("wheel did not expose history")
	}
	screen.Feed([]byte("new output\r\n"))
	surface.Mount(build())
	if scroll.Y != away {
		t.Fatal("incoming output stole scrollback position")
	}
	surface.Key(ui.KeyEvent{Key: "Tab"})
	surface.Key(ui.KeyEvent{Key: "C", Ctrl: true})
	surface.TextInput("echo 你好")
	if sent != "\t\x03echo 你好" {
		t.Fatalf("input lost in scrollback: %q", sent)
	}
	_, tail = scroll.Limits()
	if scroll.Y != tail {
		t.Fatal("input did not return to live tail")
	}
	screen.Feed([]byte("next\r\n"))
	surface.Mount(build())
	_, tail = scroll.Limits()
	if scroll.Y != tail {
		t.Fatal("live tail stopped following")
	}
	if _, e := surface.Render(); e != nil {
		t.Fatal(e)
	}
}
