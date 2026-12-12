//go:build linux && !android && (amd64 || arm64)

package nativewindow

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/herlanai/omnigo/omniwindow"
	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
)

// Requires a disposable X server with Fcitx 5, US keyboard and Pinyin
// (Ctrl+Space toggle, first candidate for nihao is 你好).
func TestNativeX11Pinyin(t *testing.T) {
	mode := os.Getenv("OMNIGO_TEST_XIM_PINYIN")
	if os.Getenv("OMNIGO_ISOLATED_X11") != "1" || (mode != "inline" && mode != "server") {
		t.Skip("requires isolated Pinyin session")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	peer, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	setup := x.Setup(peer)
	keys, err := x.GetKeyboardMapping(peer, setup.MinKeycode, byte(setup.MaxKeycode-setup.MinKeycode+1)).Reply()
	if err != nil {
		t.Fatal(err)
	}
	var w *Window
	send := func(sym x.Keysym, mask uint16) error {
		for i, s := range keys.Keysyms {
			if s != sym {
				continue
			}
			e := x.KeyPressEvent{Root: setup.DefaultScreen(peer).Root, Event: x.Window(w.NativeHandle()), Detail: setup.MinKeycode + x.Keycode(i/int(keys.KeysymsPerKeycode)), State: mask, SameScreen: true}
			if err := x.SendEventChecked(peer, false, e.Event, x.EventMaskKeyPress, string(e.Bytes())).Check(); err != nil {
				return err
			}
			return x.SendEventChecked(peer, false, e.Event, x.EventMaskKeyRelease, string(x.KeyReleaseEvent(e).Bytes())).Check()
		}
		return fmt.Errorf("missing keysym %d", sym)
	}
	var sent, marked, committed bool
	var cleared int
	w, err = New(Options{
		Window: omniwindow.WindowOptions{Width: 360, Height: 180},
		Event: func(e Event) error {
			switch e.Kind {
			case "focus":
				if sent {
					return nil
				}
				sent = true
				if _, inline := ximWindows.Load(w.NativeHandle()); inline != (mode == "inline") {
					return fmt.Errorf("expected %s mode, inline callbacks enabled: %t", mode, inline)
				}
				if err := send(32, x.ModMaskControl); err != nil {
					return err
				}
				for _, r := range "ni\x1bnihao " {
					if r == 27 {
						r = 0xff1b
					} // XK_Escape cancels the first composition.
					if err := send(x.Keysym(r), 0); err != nil {
						return err
					}
				}
			case "composition":
				t.Logf("preedit %q", e.Text)
				if marked && e.Text == "" {
					cleared++
				}
				marked = e.Text != ""
			case "text":
				t.Logf("commit %q", e.Text)
				if marked || (mode == "inline" && cleared != 2) || (mode == "server" && cleared != 0) {
					return fmt.Errorf("preedit still active: %t, cleared %d times in %s mode", marked, cleared, mode)
				}
				if e.Text != "你好" || committed {
					return fmt.Errorf("unexpected commit %q", e.Text)
				}
				committed = true
				_, err := w.Close(ctx)
				return err
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Run(ctx); err != nil || !committed {
		t.Fatal(err, sent, marked, committed)
	}
}
