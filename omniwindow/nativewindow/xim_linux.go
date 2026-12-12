//go:build linux && (amd64 || arm64)

package nativewindow

import (
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
)

// XIM uses native longs for styles, int for Bool and 32-bit wchar_t on
// both supported Linux ABIs. All callback payloads are borrowed until return.
type ximStyles struct {
	count  uint16
	styles *uintptr
}

type ximText struct {
	length   uint16
	feedback *uintptr
	wide     int32
	data     unsafe.Pointer
}

type ximDraw struct {
	caret, first, remove int32
	text                 *ximText
}

type ximCallback struct{ client, fn uintptr }

type ximAPI struct {
	values       func(uintptr, string, **ximStyles, uintptr) uintptr
	nested       func(int32, string, *ximCallback, string, *ximCallback, string, *ximCallback, string, *ximCallback, uintptr) unsafe.Pointer
	createInline func(uintptr, string, uintptr, string, uintptr, string, uintptr, string, unsafe.Pointer, uintptr) uintptr
	reset        func(uintptr) unsafe.Pointer
	free         func(unsafe.Pointer) int32
	codeset      func(int32) string
}

func (a *ximAPI) bind(bind func(any, string)) {
	bind(&a.values, "XGetIMValues")
	bind(&a.nested, "XVaCreateNestedList")
	bind(&a.createInline, "XCreateIC")
	bind(&a.reset, "Xutf8ResetIC")
	bind(&a.free, "XFree")
	bind(&a.codeset, "nl_langinfo")
}

// Xlib owns client_data until XDestroyIC. Supply only numeric XIDs and
// allocate the process-lifetime purego trampolines once, not per window.
var ximWindows sync.Map
var ximFunctions = sync.OnceValue(func() [4]uintptr {
	return [4]uintptr{
		purego.NewCallback(ximStart), purego.NewCallback(ximUpdate),
		purego.NewCallback(ximDone), purego.NewCallback(ximCaret),
	}
})

const maxPreedit = 4096

func (w *xhost) openInputContext() uintptr {
	a := &w.api
	var styles *ximStyles
	if a.values(w.im, "queryInputStyle", &styles, 0) == 0 && styles != nil {
		defer a.ximAPI.free(unsafe.Pointer(styles))
		if styles.styles != nil && styles.count <= 1024 {
			all := unsafe.Slice(styles.styles, int(styles.count))
			if strings.EqualFold(a.codeset(14), "UTF-8") { // nl_langinfo(CODESET)
				for _, style := range []uintptr{0x402, 0x802} { // PreeditCallbacks + StatusNothing/None
					if slices.Contains(all, style) {
						if ic := w.inlineContext(style); ic != 0 {
							return ic
						}
					}
				}
			}
			// Fall back to an IM-managed preedit, or no preedit, when
			// callbacks are unsupported or the locale is not UTF-8.
			for _, style := range []uintptr{0x408, 0x808, 0x810} {
				if slices.Contains(all, style) {
					if ic := a.createIC(w.im, "inputStyle", style, "clientWindow", w.window, "focusWindow", w.window, 0); ic != 0 {
						return ic
					}
				}
			}
			return 0
		}
	}
	return a.createIC(w.im, "inputStyle", 0x408, "clientWindow", w.window, "focusWindow", w.window, 0)
}

func (w *xhost) inlineContext(style uintptr) uintptr {
	a := &w.api.ximAPI
	for i, fn := range ximFunctions() {
		w.callbacks[i] = ximCallback{w.window, fn}
	}
	c := &w.callbacks
	list := a.nested(0, "preeditStartCallback", &c[0], "preeditDrawCallback", &c[1], "preeditDoneCallback", &c[2], "preeditCaretCallback", &c[3], 0)
	if list == nil {
		return 0
	}
	defer a.free(list)
	ximWindows.Store(w.window, w)
	ic := a.createInline(w.im, "inputStyle", style, "clientWindow", w.window, "focusWindow", w.window, "preeditAttributes", list, 0)
	if ic == 0 {
		ximWindows.Delete(w.window)
	}
	return ic
}

func ximStart(_, id, _ uintptr) int32 {
	ximDone(0, id, 0)
	return maxPreedit
}

func ximDone(_, id, _ uintptr) {
	if value, ok := ximWindows.Load(id); ok {
		value.(*xhost).updatePreedit(nil)
	}
}

func ximCaret(_, id uintptr, position *int32) {
	// The Go text buffer currently displays its marked caret at the end.
	if value, ok := ximWindows.Load(id); ok && position != nil {
		*position = int32(len(value.(*xhost).preedit))
	}
}

func ximUpdate(_, id uintptr, d *ximDraw) {
	value, ok := ximWindows.Load(id)
	if !ok || d == nil {
		return
	}
	w := value.(*xhost)
	first, n := int(d.first), int(d.remove)
	if first < 0 || first > len(w.preedit) || n < 0 || n > len(w.preedit)-first {
		return
	}
	var insert []rune
	if d.text != nil {
		if d.text.data == nil {
			return
		} // feedback-only change
		insert, ok = d.text.runes()
		if !ok {
			return
		}
	}
	if len(w.preedit)-n+len(insert) > maxPreedit {
		return
	}
	w.updatePreedit(slices.Replace(slices.Clone(w.preedit), first, first+n, insert...))
}

func (w *xhost) updatePreedit(next []rune) {
	if slices.Equal(w.preedit, next) {
		return
	}
	w.preedit = next
	w.events = append(w.events, Event{Kind: "composition", Text: string(next)})
}

func (t *ximText) runes() ([]rune, bool) {
	if t.length > maxPreedit {
		return nil, false
	}
	if t.wide != 0 {
		src := unsafe.Slice((*rune)(t.data), int(t.length))
		for _, r := range src {
			if r == 0 || !utf8.ValidRune(r) {
				return nil, false
			}
		}
		return slices.Clone(src), true
	}
	// length counts characters, not bytes. Read one complete UTF-8 rune
	// at a time, without requiring a trailing NUL in the borrowed buffer.
	out := make([]rune, 0, t.length)
	offset := 0
	for range t.length {
		var buf [utf8.UTFMax]byte
		for i := range buf {
			buf[i] = *(*byte)(unsafe.Add(t.data, offset))
			offset++
			if buf[i] == 0 {
				return nil, false
			}
			if utf8.FullRune(buf[:i+1]) {
				r, size := utf8.DecodeRune(buf[:i+1])
				if r == utf8.RuneError && size == 1 {
					return nil, false
				}
				out = append(out, r)
				break
			}
		}
	}
	return out, true
}
