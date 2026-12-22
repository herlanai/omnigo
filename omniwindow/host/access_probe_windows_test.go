//go:build amd64 || arm64

package host

import (
	"context"
	"fmt"
	"image"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

type probeCOM struct{ table *[64]uintptr }

//go:uintptrescapes
func (p *probeCOM) invoke(slot int, args ...uintptr) error {
	if p == nil {
		return fmt.Errorf("nil UIA client interface on slot %d", slot)
	}
	hr, _, _ := syscall.SyscallN(p.table[slot], append([]uintptr{uintptr(unsafe.Pointer(p))}, args...)...)
	if int32(hr) < 0 {
		return fmt.Errorf("UIA slot %d returned %08x", slot, uint32(hr))
	}
	return nil
}
func (p *probeCOM) release() {
	if p != nil {
		_ = p.invoke(2)
	}
}

// Use the public UIA client in a dedicated MTA. No direct Go provider
// methods may substitute for actual OS discovery and actions in this test.
func probeAccessibility(ctx context.Context, hwnd uintptr) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	com := windows.NewLazySystemDLL("ole32.dll")
	if hr, _, _ := com.NewProc("CoInitializeEx").Call(0, 0); int32(hr) < 0 {
		return fmt.Errorf("MTA init: %x", hr)
	}
	defer com.NewProc("CoUninitialize").Call()
	class := uiaGUID("FF48DBA4-60EF-4201-AA87-54103EEF594E")
	iid := uiaGUID("30CBE57D-D9D0-452A-AB13-7AC5AC4825EE")
	var client, root *probeCOM
	hr, _, _ := com.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&client)))
	if int32(hr) < 0 {
		return fmt.Errorf("UIA client creation: %x", hr)
	}
	defer client.release()
	if err := client.invoke(6, hwnd, uintptr(unsafe.Pointer(&root))); err != nil {
		return err
	}
	defer root.release()
	for _, id := range []string{"press", "disabled", "edit"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		match := variant(id)
		var condition, element, pattern *probeCOM
		err := client.invoke(23, 30011, uintptr(unsafe.Pointer(&match)), uintptr(unsafe.Pointer(&condition)))
		uiaFree.Call(match.Data)
		if err != nil {
			return err
		}
		defer condition.release()
		if err = root.invoke(5, 4, uintptr(unsafe.Pointer(condition)), uintptr(unsafe.Pointer(&element))); err != nil || element == nil {
			return fmt.Errorf("UIA missing %q: %v", id, err)
		}
		defer element.release()
		var bounds [4]int32
		if err = element.invoke(43, uintptr(unsafe.Pointer(&bounds))); err != nil || bounds[0] >= bounds[2] || bounds[1] >= bounds[3] {
			return fmt.Errorf("UIA bounds %s: %v %v", id, bounds, err)
		}
		var enabled uiaVariant
		if err = element.invoke(10, 30010, uintptr(unsafe.Pointer(&enabled))); err != nil || enabled.Kind != 11 || (enabled.Data != 0) != (id != "disabled") {
			return fmt.Errorf("UIA enabled %s: %+v %v", id, enabled, err)
		}
		patternID := uintptr(10000)
		if id == "edit" {
			patternID = 10002
		}
		if err = element.invoke(16, patternID, uintptr(unsafe.Pointer(&pattern))); err != nil || pattern == nil {
			return fmt.Errorf("UIA pattern %s: %v", id, err)
		}
		defer pattern.release()
		switch id {
		case "edit":
			if err = element.invoke(3); err != nil {
				return fmt.Errorf("focus: %w", err)
			}
			text := uiaBSTR("After 你好")
			err = pattern.invoke(3, text)
			uiaFree.Call(text)
			if err != nil {
				return fmt.Errorf("set value: %w", err)
			}
			var value *uint16
			if err = pattern.invoke(4, uintptr(unsafe.Pointer(&value))); err != nil {
				return err
			}
			got := windows.UTF16PtrToString(value)
			uiaFree.Call(uintptr(unsafe.Pointer(value)))
			if got != "After 你好" {
				return fmt.Errorf("UIA value readback %q", got)
			}
		case "press":
			if err = pattern.invoke(3); err != nil {
				return fmt.Errorf("invoke: %w", err)
			}
		case "disabled":
			if err = pattern.invoke(3); err == nil {
				return fmt.Errorf("UIA accepted disabled invoke")
			}
		}
	}
	return nil
}

func TestAutomationCallbackLayout(t *testing.T) {
	if unsafe.Sizeof(uiaVariant{}) != 24 || unsafe.Offsetof(uiaVariant{}.Data) != 8 {
		t.Fatal("unexpected VARIANT layout")
	}
	if uiaPointAddress() == 0 || uiaPointCallback == 0 {
		t.Fatal("missing double callback")
	}
	// Exercise the actual floating point ABI without depending on window
	// visibility, pointer position, or foreground application permissions.
	host := &uiaWindow{access: &desktopAccess{}, providers: make(map[uint32]*uiaProvider)}
	host.access.current.Store(&desktopTree{
		origin: image.Pt(-100, 20),
		byKey: map[uint32]*desktopNode{
			accessRoot: {key: accessRoot, rect: image.Rect(0, 0, 100, 100), children: []uint32{2}},
			2:          {key: 2, rect: image.Rect(8, 12, 16, 24)},
		},
	})
	root := host.obtain(accessRoot, uiaRoot)
	defer uiaRelease(root)
	var hit func(*uiaPart, float64, float64, **uiaPart) uintptr
	purego.RegisterFunc(&hit, uiaPointAddress())
	var obj *uiaPart
	if hr := hit(root, -91.5, 32.25, &obj); hr != 0 || obj == nil || obj.provider.key != 2 {
		t.Fatalf("floating point callback returned %x, %v", hr, obj)
	}
	defer uiaRelease(obj)
	host.access.detach()
	var rect [4]float64
	if hr := uiaBounds(obj, &rect); hr != uiaMissing {
		t.Fatalf("detached provider returned %x", hr)
	}
}
