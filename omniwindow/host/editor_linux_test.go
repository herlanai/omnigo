//go:build linux && !android && (amd64 || arm64)

package host

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"slices"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
)

// Exercise the real X11 event path using an independent client. This test
// owns the display's CLIPBOARD and must run only on an isolated X server.
func TestNativeX11Editor(t *testing.T) {
	if os.Getenv("OMNIGO_ISOLATED_X11") != "1" {
		t.Skip("requires disposable DISPLAY")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	peer, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	setup := x.Setup(peer)
	mapping, err := x.GetKeyboardMapping(peer, setup.MinKeycode, byte(setup.MaxKeycode-setup.MinKeycode+1)).Reply()
	if err != nil {
		t.Fatal(err)
	}
	code := func(letter rune) x.Keycode {
		for i, sym := range mapping.Keysyms {
			if sym == x.Keysym(letter) {
				return setup.MinKeycode + x.Keycode(i/int(mapping.KeysymsPerKeycode))
			}
		}
		t.Fatalf("missing symbol %q", letter)
		return 0
	}
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 11, G: 22, B: 33, A: 255})
	var icon bytes.Buffer
	if err := png.Encode(&icon, img); err != nil {
		t.Fatal(err)
	}
	const source = "测试😀"
	buffer := ui.NewTextBuffer(source)
	var edits []string
	buffer.OnChange = func(value string) { edits = append(edits, value) }
	var services WindowServices
	var once bool
	var undos int
	err = Run(ctx, Options{Icon: icon.Bytes(), InitialWindow: "editor",
		CreateWindow: func(_ string, _ bool, env WindowServices) (ContentWindowOptions, error) {
			services = env
			return ContentWindowOptions{Width: 360, Height: 180, Title: "X11",
				View: func() *ui.Element { return ui.Input("edit", "Edit", buffer) },
				AfterMount: func(s *ui.Surface) {
					if once {
						return
					}
					once = true
					if !s.Focus("edit") {
						t.Fatal("focus")
					}
					buffer.Select(0, 3)
				},
				HandleKey: func(e ui.KeyEvent) bool {
					if e.Up && e.Key == "Z" {
						undos++
						if undos == 2 {
							env.Close()
						}
					}
					return false
				},
			}, nil
		},
		OnReady: func(*Controller) {
			id := x.Window(services.NativeHandle())
			const property = "_NET_WM_ICON"
			atom, err := x.InternAtom(peer, false, uint16(len(property)), property).Reply()
			if err != nil {
				t.Fatal(err)
			}
			v, err := x.GetProperty(peer, false, id, atom.Atom, x.AtomCardinal, 0, 3).Reply()
			if err != nil || v.Format != 32 || len(v.Value) != 12 || xgb.Get32(v.Value) != 16 || xgb.Get32(v.Value[8:]) != 0xff0b1621 {
				t.Fatal("invalid native icon", err, v)
			}
			for _, letter := range "xvzz" {
				event := x.KeyPressEvent{Root: setup.DefaultScreen(peer).Root, Event: id, Detail: code(letter), State: x.ModMaskControl, SameScreen: true}
				if err := x.SendEventChecked(peer, false, id, x.EventMaskKeyPress, string(event.Bytes())).Check(); err != nil {
					t.Fatal(err)
				}
				if err := x.SendEventChecked(peer, false, id, x.EventMaskKeyRelease, string(x.KeyReleaseEvent(event).Bytes())).Check(); err != nil {
					t.Fatal(err)
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(edits, []string{"", source, "", source}) {
		t.Fatalf("cut/paste/undo %q", edits)
	}
}
