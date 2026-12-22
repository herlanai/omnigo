//go:build ios && cgo

package mobilekit

/*
#cgo CFLAGS: -fblocks
#cgo LDFLAGS: -framework UIKit -framework WebKit -framework CoreGraphics
#include <stdint.h>
#include <stdlib.h>
uintptr_t omniPageNew(char*,uintptr_t);
void omniPagePlace(uintptr_t,double,double,double,double,double,double,double,double,int);
void omniPageFocus(uintptr_t);
void omniPageClose(uintptr_t);
void omniSelectionFeedback(void);
void omniCopyText(char*);
int omniPower(void);
void omniKeepScreenOn(int);
int omniShareText(char*);
*/
import "C"
import (
	"errors"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"runtime/cgo"
	"unsafe"
)

func init() {
	power = func() (PowerState, error) { return unpackPower(int(C.omniPower())), nil }
	keepScreen = func(enabled bool) error {
		var value C.int
		if enabled {
			value = 1
		}
		C.omniKeepScreenOn(value)
		return nil
	}
	share = func(text string) error {
		v := C.CString(text)
		defer C.free(unsafe.Pointer(v))
		if C.omniShareText(v) == 0 {
			return errors.New("mobilekit: no available presenter")
		}
		return nil
	}
	createPage = func(text string, done func(error)) (pageDriver, error) {
		markup := C.CString(text)
		defer C.free(unsafe.Pointer(markup))
		handle := cgo.NewHandle(done)
		id := C.omniPageNew(markup, C.uintptr_t(handle))
		if id == 0 {
			handle.Delete()
			return nil, errors.New("mobilekit: no active iOS window")
		}
		return &iosPage{id, handle}, nil
	}
	feedback = func() error { C.omniSelectionFeedback(); return nil }
	copyText = func(text string) error {
		v := C.CString(text)
		defer C.free(unsafe.Pointer(v))
		C.omniCopyText(v)
		return nil
	}
}

//export omniPageDidLoad
func omniPageDidLoad(token C.uintptr_t, problem *C.char) {
	var err error
	if problem != nil {
		err = errors.New(C.GoString(problem))
	}
	cgo.Handle(token).Value().(func(error))(err)
}

type iosPage struct {
	id     C.uintptr_t
	handle cgo.Handle
}

func (p *iosPage) place(b, c ui.Rect, show bool) {
	visible := C.int(0)
	if show {
		visible = 1
	}
	C.omniPagePlace(p.id, C.double(b.X), C.double(b.Y), C.double(b.W), C.double(b.H), C.double(c.X), C.double(c.Y), C.double(c.W), C.double(c.H), visible)
}
func (p *iosPage) focus() { C.omniPageFocus(p.id) }
func (p *iosPage) close() { C.omniPageClose(p.id); p.handle.Delete() }
