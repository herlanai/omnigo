//go:build android && cgo

// Package mobilebridge marshals UI operations to the Activity supplied by
// x/mobile. The companion Java class is added by omni mobile build.
package mobilebridge

/*
#include <stdint.h>
#include <stdlib.h>
int omniInit(uintptr_t,uintptr_t);
int omniPower(uintptr_t,uintptr_t);
int omniGlyph(uintptr_t,int,float,int32_t*,int);
int omniDispatch(uintptr_t,uintptr_t,char*,int64_t,uint16_t*,int,int32_t*,int);
*/
import "C"

import (
	"errors"
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/mobile/app"
)

type Event struct {
	Text                    string
	Start, End, Mark, Limit int
	Err                     error
}

var serial atomic.Int64
var listeners sync.Map

// Listen registers a callback on the Android main thread. It must not wait
// for the mobile event goroutine or access the canvas.
func Listen(fn func(Event)) int64 {
	id := serial.Add(1)
	listeners.Store(id, fn)
	return id
}
func Forget(id int64) { listeners.Delete(id) }

//export omniAndroidEvent
func omniAndroidEvent(id C.int64_t, text *C.uint16_t, length, a, b, m, n C.int) {
	f, ok := listeners.Load(int64(id))
	if !ok {
		return
	}
	ev := Event{Text: string(utf16.Decode(unsafe.Slice((*uint16)(unsafe.Pointer(text)), int(length)))), Start: int(a), End: int(b), Mark: int(m), Limit: int(n)}
	if a < 0 {
		ev.Err = errors.New("mobile: Android UI: " + ev.Text)
	}
	f.(func(Event))(ev)
}

var loadOnce sync.Once
var ready bool

func withBridge(run func(uintptr, uintptr) error) error {
	return app.RunOnJVM(func(_, env, ctx uintptr) error {
		if ctx == 0 {
			return errors.New("mobile: no native Android activity")
		}
		loadOnce.Do(func() { ready = C.omniInit(C.uintptr_t(env), C.uintptr_t(ctx)) != 0 })
		if !ready {
			return errors.New("mobile: Android bridge unavailable, rebuild with omni mobile build")
		}
		return run(env, ctx)
	})
}

// Glyph reads a bounded system glyph bitmap on a cache miss. The array
// starts with left, top, width and advance, followed by Android ARGB pixels.
func Glyph(r rune, size float64, dst []int32) int {
	var n int
	_ = withBridge(func(env, _ uintptr) error {
		n = int(C.omniGlyph(C.uintptr_t(env), C.int(r), C.float(size), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(dst))), C.int(len(dst))))
		return nil
	})
	return n
}

func Dispatch(op string, id int64, text string, args ...int32) error {
	return withBridge(func(env, ctx uintptr) error {
		name := C.CString(op)
		defer C.free(unsafe.Pointer(name))
		value := utf16.Encode([]rune(text))
		if C.omniDispatch(C.uintptr_t(env), C.uintptr_t(ctx), name, C.int64_t(id), (*C.uint16_t)(unsafe.Pointer(unsafe.SliceData(value))), C.int(len(value)), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(args))), C.int(len(args))) == 0 {
			return errors.New("mobile: Android bridge unavailable, rebuild with omni mobile build")
		}
		return nil
	})
}

func Power() (int, error) {
	value := 0
	err := withBridge(func(env, ctx uintptr) error {
		result := C.omniPower(C.uintptr_t(env), C.uintptr_t(ctx))
		if result < 0 {
			return errors.New("mobile: power service unavailable")
		}
		value = int(result)
		return nil
	})
	return value, err
}
