//go:build windows && (amd64 || arm64)

package host

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"
	"unicode/utf16"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"golang.org/x/sys/windows"
)

// No keystrokes or clipboard operations are directed at other applications.
// WM_CHAR tests UTF-16 delivery, independently of the installed IME.
func TestNativeWin32Editor(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("requires Win32")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	user := windows.NewLazySystemDLL("user32.dll")
	send, post := user.NewProc("SendMessageW"), user.NewProc("PostMessageW")
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 100, G: 255, A: 200})
	var icon bytes.Buffer
	if err := png.Encode(&icon, img); err != nil {
		t.Fatal(err)
	}
	const text = "输入😀"
	buffer := ui.NewTextBuffer("")
	var hwnd uintptr
	var closeAttempts int
	err := Run(ctx, Options{InitialWindow: "editor", Icon: icon.Bytes(),
		CreateWindow: func(_ string, _ bool, env WindowServices) (ContentWindowOptions, error) {
			return ContentWindowOptions{Title: "Win32 editor", Width: 360, Height: 180,
				View: func() *ui.Element { return ui.Input("edit", "Edit", buffer) },
				AfterMount: func(s *ui.Surface) {
					if hwnd != 0 {
						return
					}
					hwnd = env.NativeHandle()
					if hwnd == 0 || !s.Focus("edit") {
						t.Fatal("missing editor focus or HWND")
					}
				},
				CanClose: func() bool { closeAttempts++; return closeAttempts == 2 },
			}, nil
		},
		OnReady: func(*Controller) {
			for _, size := range []uintptr{0, 1} {
				if icon, _, _ := send.Call(hwnd, 0x7f, size, 0); icon == 0 {
					t.Errorf("missing WM_GETICON size %d", size)
				}
			}
			submit := func(message, wp uintptr) {
				if ok, _, err := post.Call(hwnd, message, wp, 0); ok == 0 {
					t.Fatal(err)
				}
			}
			submit(0x10, 0)
			for _, unit := range utf16.Encode([]rune(text)) {
				submit(0x102, uintptr(unit))
			}
			submit(0x10, 0)
		},
	})
	if err != nil || buffer.String() != text || closeAttempts != 2 {
		t.Fatal(err, buffer.String(), closeAttempts)
	}
}
