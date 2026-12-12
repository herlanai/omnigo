//go:build darwin && !ios && (amd64 || arm64)

package gpu

import (
	"os"
	"runtime"
	"testing"
)

func TestMetalNativePixels(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("explicit native Metal test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	checkNativePixels(t, d)
}
