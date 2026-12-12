//go:build (windows || (linux && !android)) && (amd64 || arm64)

package omnigo

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/host"
)

// Exercise the public application path including dispatch, child creation,
// actual native handles and UI-owned teardown. No timers drive the interaction.
func TestNativeGoWindow(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("requires Win32 or X11")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var main WindowEnvironment
	var order []string
	var applied bool
	var roots, children int
	app, err := New(Options{
		GoWindow: func(env WindowEnvironment) (ContentWindowOptions, error) {
			id := "main"
			if env.Dark {
				id = "child"
				children++
			} else {
				main = env
				roots++
			}
			return ContentWindowOptions{Title: id, Width: 360, Height: 220, MinWidth: 240, MinHeight: 120,
				View: func() *ui.Element { return ui.Column("root", ui.Text("label", id)).Padding(10) },
				AfterMount: func(s *ui.Surface) {
					if env.NativeHandle() == 0 {
						t.Error("no native handle")
					}
					if _, ok := s.Bounds("label"); !ok {
						t.Error("missing mounted label")
					}
				},
				Close: func() {
					if env.Context.Err() == nil {
						t.Error("context outlived window")
					}
					order = append(order, id)
				}}, nil
		},
		OnReady: func(app *Application) {
			if !host.OnUIThread() || host.ActiveNativeWindow() != main.NativeHandle() {
				t.Error("wrong UI thread or focused handle")
			}
			main.SetTitle("OmniGo test")
			main.RunTask(func() func() {
				if host.OnUIThread() || host.ActiveNativeWindow() != 0 {
					t.Error("worker on UI thread")
				}
				err := app.OpenContentWindow(ctx, "child", true)
				if err == nil {
					err = app.OpenContentWindow(ctx, "child", true)
				}
				return func() {
					if err != nil {
						t.Error(err)
					}
					applied = true
					main.Close()
				}
			})
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !applied || roots != 1 || children != 1 || !slices.Equal(order, []string{"child", "main"}) {
		t.Fatal(applied, roots, children, order)
	}
}
