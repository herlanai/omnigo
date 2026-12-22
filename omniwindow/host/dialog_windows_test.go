//go:build amd64 || arm64

package host

import (
	"context"
	"errors"
	"testing"
	"unsafe"

	"github.com/herlanai/omnigo/omniwindow"
)

func TestWindowsDialogLayoutAndCancellation(t *testing.T) {
	var ofn filePanel
	if unsafe.Sizeof(ofn) != 152 || unsafe.Offsetof(ofn.flags) != 96 || unsafe.Offsetof(ofn.defaultExt) != 104 {
		t.Fatal("unexpected OPENFILENAMEW layout")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if out := desktopDialog(ctx, dialogRequest{}); !errors.Is(out.err, context.Canceled) {
		t.Fatal(out)
	}
	if out := winAlert(omniwindow.MessageDialogOptions{Buttons: []string{"Custom"}}); !errors.Is(out.err, ErrUnsupported) {
		t.Fatal(out)
	}
	if out := winFile(omniwindow.FileDialogOptions{Directory: true}, false); !errors.Is(out.err, ErrUnsupported) {
		t.Fatal(out)
	}
}
