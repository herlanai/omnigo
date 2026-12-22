//go:build ios && cgo

package mobile

/*
#include <stdint.h>
uintptr_t omniKeyboardShow(uintptr_t, char*, int, int, int, int, int);
void omniKeyboardHide(uintptr_t);
*/
import "C"

import (
	"errors"
	"runtime/cgo"
	"unsafe"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type keyboardCallback func(ui.NativeTextState, error)

//export omniKeyboardEvent
func omniKeyboardEvent(token C.uintptr_t, text *C.char, length, start, size, mark, n C.int) {
	emit := cgo.Handle(token).Value().(keyboardCallback)
	emit(ui.NativeTextState{Text: C.GoStringN(text, length), Selected: ui.TextRange{Location: int(start), Length: int(size)}, Marked: ui.TextRange{Location: int(mark), Length: int(n)}, Editable: true}, nil)
}

func nativeKeyboard(state ui.NativeTextState, multi, secure bool, emit func(ui.NativeTextState, error)) (func(), error) {
	flag := func(ok bool) C.int {
		if ok {
			return 1
		}
		return 0
	}
	token := cgo.NewHandle(keyboardCallback(emit))
	r := state.Selected
	editor := C.omniKeyboardShow(C.uintptr_t(token), (*C.char)(unsafe.Pointer(unsafe.StringData(state.Text))), C.int(len(state.Text)), C.int(r.Location), C.int(r.Length), flag(multi), flag(secure))
	if editor == 0 {
		token.Delete()
		return nil, errors.New("mobile: cannot activate iOS keyboard")
	}
	return func() { C.omniKeyboardHide(editor); token.Delete() }, nil
}
