//go:build amd64 || arm64

package host

import (
	"image"
	"math"
	"runtime"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	uiaPointer     = 0x80004003
	uiaMissing     = 0x80040201
	uiaDisabled    = 0x80040200
	uiaUnsupported = 0x80040204
)

const (
	uiaSimple = iota
	uiaFragment
	uiaRoot
	uiaInvoke
	uiaToggle
	uiaValue
	uiaCount
)

var uiaDLL = windows.NewLazySystemDLL("UIAutomationCore.dll")
var uiaReturn = uiaDLL.NewProc("UiaReturnRawElementProvider")
var uiaHost = uiaDLL.NewProc("UiaHostProviderFromHwnd")
var uiaListening = uiaDLL.NewProc("UiaClientsAreListening")
var uiaEvent = uiaDLL.NewProc("UiaRaiseAutomationEvent")
var uiaChange = uiaDLL.NewProc("UiaRaiseAutomationPropertyChangedEvent")
var uiaStructure = uiaDLL.NewProc("UiaRaiseStructureChangedEvent")
var automationDLL = windows.NewLazySystemDLL("oleaut32.dll")
var uiaAllocate = automationDLL.NewProc("SysAllocStringLen")
var uiaFree = automationDLL.NewProc("SysFreeString")

func attachDesktopAccess(w *softwareWindow) {
	a := newDesktopAccess(w)
	host := &uiaWindow{access: a, hwnd: w.native.HWND(), providers: make(map[uint32]*uiaProvider)}
	// Don't materialize a tree or load UIAutomationCore until a client asks.
	w.accessGeometry = func(size image.Point) {
		if size.X > 0 {
			a.size = size
		}
		if a.current.Load() != nil {
			a.origin = w.native.ClientOrigin()
		}
	}
	w.native.SetAutomationProvider(func(wp, lp uintptr) uintptr {
		if w.closed || uiaReturn.Find() != nil {
			return 0
		}
		if w.syncAccess == nil {
			a.origin = w.native.ClientOrigin()
			a.snapshot()
			a.notify = host.events
			w.syncAccess = a.snapshot
		}
		root := host.obtain(accessRoot, uiaSimple)
		if root == nil {
			return 0
		}
		defer uiaRelease(root)
		result, _, _ := uiaReturn.Call(host.hwnd, wp, lp, uintptr(unsafe.Pointer(root)))
		return result
	})
	w.closeAccess = func() {
		w.native.SetAutomationProvider(nil)
		active := a.current.Load() != nil
		a.detach()
		if active {
			uiaReturn.Call(host.hwnd, 0, 0, 0)
		}
	}
}

type uiaWindow struct {
	access    *desktopAccess
	hwnd      uintptr
	mu        sync.Mutex
	providers map[uint32]*uiaProvider
}
type uiaPart struct {
	vtable   *uintptr
	provider *uiaProvider
}
type uiaProvider struct {
	parts [uiaCount]uiaPart
	host  *uiaWindow
	key   uint32
	refs  uint32
	pin   runtime.Pinner
}

var uiaObjects sync.Map

func uiaSupports(key uint32, n *desktopNode, kind int) bool {
	if n == nil {
		return false
	}
	switch kind {
	case uiaSimple, uiaFragment:
		return true
	case uiaRoot:
		return key == accessRoot
	case uiaInvoke:
		return n.CanPress
	case uiaToggle:
		return n.CanPress && (n.Role == "checkbox" || n.Role == "switch" || n.Role == "menuitemcheckbox")
	case uiaValue:
		return n.text != nil || n.Role == "textbox" || n.Role == "searchbox"
	}
	return false
}
func (h *uiaWindow) obtain(key uint32, kind int) *uiaPart {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !uiaSupports(key, h.access.current.Load().node(key), kind) {
		return nil
	}
	p := h.providers[key]
	if p == nil {
		p = &uiaProvider{host: h, key: key}
		table := uiaMethods()
		for i, v := range table {
			if len(v) > 0 {
				p.parts[i] = uiaPart{&v[0], p}
				p.pin.Pin(&v[0])
			}
		}
		p.pin.Pin(p)
		h.providers[key] = p
		uiaObjects.Store(p, p)
	}
	p.refs++
	return &p.parts[kind]
}
func (p *uiaPart) tree() (*desktopTree, *desktopNode) {
	t := p.provider.host.access.current.Load()
	return t, t.node(p.provider.key)
}
func uiaGUID(raw string) windows.GUID {
	v, e := windows.GUIDFromString("{" + raw + "}")
	if e != nil {
		panic(e)
	}
	return v
}

var uiaInterfaces = map[windows.GUID]int{
	uiaGUID("00000000-0000-0000-C000-000000000046"): uiaSimple,
	uiaGUID("D6DD68D1-86FD-4332-8666-9ABEDEA2D24C"): uiaSimple,
	uiaGUID("F7063DA8-8359-439C-9297-BBC5299A7D87"): uiaFragment,
	uiaGUID("620CE2A5-AB8F-40A9-86CB-DE3C75599B58"): uiaRoot,
	uiaGUID("54FCB24B-E18E-47A2-B4D3-ECCBE77599A2"): uiaInvoke,
	uiaGUID("56D00BD0-C4F4-433C-A836-1A52A57E0892"): uiaToggle,
	uiaGUID("C7935180-6FB3-4201-B174-7DF73ADBF64A"): uiaValue,
}

func uiaQuery(p *uiaPart, iid *windows.GUID, out **uiaPart) uintptr {
	if out == nil || iid == nil {
		return uiaPointer
	}
	*out = nil
	kind, ok := uiaInterfaces[*iid]
	_, n := p.tree()
	if !ok || (kind != uiaSimple && !uiaSupports(p.provider.key, n, kind)) {
		return 0x80004002
	}
	uiaAddRef(p)
	*out = &p.provider.parts[kind]
	return 0
}
func uiaAddRef(v *uiaPart) uintptr {
	p := v.provider
	p.host.mu.Lock()
	defer p.host.mu.Unlock()
	p.refs++
	return uintptr(p.refs)
}
func uiaRelease(v *uiaPart) uintptr {
	p := v.provider
	p.host.mu.Lock()
	defer p.host.mu.Unlock()
	p.refs--
	if p.refs == 0 {
		delete(p.host.providers, p.key)
		uiaObjects.Delete(p)
		p.pin.Unpin()
	}
	return uintptr(p.refs)
}

// One process-wide set of callback slots services all native objects. Each
// interface points back to the same identity, including IUnknown.
var uiaMethods func() [uiaCount][]uintptr

func init() {
	uiaMethods = sync.OnceValue(func() [uiaCount][]uintptr {
		cb := windows.NewCallback
		methods := func(slots ...uintptr) []uintptr {
			return append([]uintptr{cb(uiaQuery), cb(uiaAddRef), cb(uiaRelease)}, slots...)
		}
		return [uiaCount][]uintptr{
			uiaSimple:   methods(cb(uiaOptions), cb(uiaPattern), cb(uiaProperty), cb(uiaNativeHost)),
			uiaFragment: methods(cb(uiaNavigate), cb(uiaRuntimeID), cb(uiaBounds), cb(uiaEmbedded), cb(uiaSetFocus), cb(uiaGetRoot)),
			uiaRoot:     methods(uiaPointAddress(), cb(uiaGetFocus)),
			uiaInvoke:   methods(cb(uiaPress)),
			uiaToggle:   methods(cb(uiaPress), cb(uiaToggleState)),
			uiaValue:    methods(cb(uiaSetValue), cb(uiaGetValue), cb(uiaReadOnly)),
		}
	})
}

func uiaOptions(_ *uiaPart, out *int32) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = 2 // ProviderOptions_ServerSideProvider
	return 0
}
func uiaPattern(p *uiaPart, pattern int32, out **uiaPart) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = nil
	var kind int
	switch pattern {
	case 10000:
		kind = uiaInvoke
	case 10002:
		kind = uiaValue
	case 10015:
		kind = uiaToggle
	default:
		return 0
	}
	*out = p.provider.host.obtain(p.provider.key, kind)
	return 0
}
func uiaNativeHost(p *uiaPart, out *uintptr) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = 0
	_, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	if n.key != accessRoot {
		return 0
	}
	result, _, _ := uiaHost.Call(p.provider.host.hwnd, uintptr(unsafe.Pointer(out)))
	return result
}

// VARIANT is 24 bytes on both supported 64-bit Windows ABIs.
type uiaVariant struct {
	Kind        uint16
	_           [3]uint16
	Data, Extra uintptr
}

func uiaBSTR(value string) uintptr {
	u := utf16.Encode([]rune(value))
	b, _, _ := uiaAllocate.Call(uintptr(unsafe.Pointer(unsafe.SliceData(u))), uintptr(len(u)))
	return b
}
func variant(value any) uiaVariant {
	switch v := value.(type) {
	case bool:
		var bits uintptr
		if v {
			bits = 65535
		}
		return uiaVariant{Kind: 11, Data: bits}
	case int32:
		return uiaVariant{Kind: 3, Data: uintptr(v)}
	case string:
		return uiaVariant{Kind: 8, Data: uiaBSTR(v)}
	}
	return uiaVariant{}
}

var uiaControlTypes = map[string]int32{
	"button": 50000, "calendar": 50001, "checkbox": 50002, "switch": 50002, "combobox": 50003, "textbox": 50004, "searchbox": 50004, "link": 50005,
	"image": 50006, "listitem": 50007, "list": 50008, "menu": 50009, "menubar": 50010, "menuitem": 50011, "menuitemcheckbox": 50011, "menuitemradio": 50011,
	"progressbar": 50012, "radio": 50013, "scrollbar": 50014, "slider": 50015, "spinbutton": 50016, "tablist": 50018, "tab": 50019,
	"text": 50020, "label": 50020, "heading": 50020, "toolbar": 50021, "tooltip": 50022, "tree": 50023, "treeitem": 50024, "group": 50026, "separator": 50038,
	"grid": 50028, "row": 50029, "document": 50030, "window": 50032, "dialog": 50032, "table": 50036,
}

func uiaProperty(p *uiaPart, id int32, out *uiaVariant) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = uiaVariant{}
	t, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	switch id {
	case 30003:
		kind := uiaControlTypes[n.Role]
		if kind == 0 {
			kind = 50026
		}
		*out = variant(kind)
	case 30005:
		*out = variant(n.Label)
	case 30008:
		*out = variant(n.Focused)
	case 30009:
		*out = variant(n.CanFocus && !n.Disabled)
	case 30010:
		*out = variant(!n.Disabled)
	case 30011:
		*out = variant(n.ID)
	case 30012:
		*out = variant(n.Role)
	case 30013:
		*out = variant(n.Description)
	case 30016, 30017:
		*out = variant(true)
	case 30022:
		*out = variant(n.rect.Intersect(t.nodes[0].rect).Empty())
	case 30024:
		*out = variant("OmniGo")
	case 30086:
		if uiaSupports(n.key, n, uiaToggle) {
			*out = variant(toggleValue(n))
		}
	}
	return 0
}
func uiaNavigate(p *uiaPart, dir int32, out **uiaPart) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = nil
	t, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	var key uint32
	switch dir {
	case 0:
		key = n.parent
	case 1, 2:
		if parent := t.node(n.parent); parent != nil {
			i := n.index + 1
			if dir == 2 {
				i = n.index - 1
			}
			if i >= 0 && i < len(parent.children) {
				key = parent.children[i]
			}
		}
	case 3, 4:
		if len(n.children) > 0 {
			i := 0
			if dir == 4 {
				i = len(n.children) - 1
			}
			key = n.children[i]
		}
	default:
		return 0x80070057
	}
	if key != 0 {
		*out = p.provider.host.obtain(key, uiaFragment)
	}
	return 0
}
func uiaRuntimeID(p *uiaPart, out *uintptr) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = 0
	_, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	if n.key == accessRoot {
		return 0
	}
	array, _, _ := automationDLL.NewProc("SafeArrayCreateVector").Call(3, 0, 2)
	if array == 0 {
		return 0x8007000e
	}
	for i, v := range []int32{3, int32(n.key)} {
		index := int32(i)
		hr, _, _ := automationDLL.NewProc("SafeArrayPutElement").Call(array, uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&v)))
		if int32(hr) < 0 {
			automationDLL.NewProc("SafeArrayDestroy").Call(array)
			return hr
		}
	}
	*out = array
	return 0
}
func uiaBounds(p *uiaPart, out *[4]float64) uintptr {
	if out == nil {
		return uiaPointer
	}
	t, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	rect := n.rect.Add(t.origin)
	*out = [4]float64{float64(rect.Min.X), float64(rect.Min.Y), float64(rect.Dx()), float64(rect.Dy())}
	return 0
}
func uiaEmbedded(_ *uiaPart, out *uintptr) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = 0
	return 0
}
func uiaGetRoot(p *uiaPart, out **uiaPart) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = p.provider.host.obtain(accessRoot, uiaRoot)
	if *out == nil {
		return uiaMissing
	}
	return 0
}
func uiaGetFocus(p *uiaPart, out **uiaPart) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = nil
	t, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	if t.focus != 0 {
		*out = p.provider.host.obtain(t.focus, uiaFragment)
	}
	return 0
}

// The Windows callback API in Go cannot consume floating-point arguments.
// The architecture-specific entry point just forwards the bit patterns.
func uiaPointAddress() uintptr

var uiaPointCallback = windows.NewCallback(func(p *uiaPart, x, y uintptr, out **uiaPart) uintptr {
	if out == nil {
		return uiaPointer
	}
	*out = nil
	t, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	point := image.Pt(int(math.Floor(math.Float64frombits(uint64(x)))), int(math.Floor(math.Float64frombits(uint64(y))))).Sub(t.origin)
	if key := t.hit(point, n.key); key != 0 {
		*out = p.provider.host.obtain(key, uiaFragment)
	}
	return 0
})

func uiaAct(p *uiaPart, op, value string) uintptr {
	_, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	if n.Disabled {
		return uiaDisabled
	}
	if p.provider.host.access.perform(n.key, op, value) != nil {
		return uiaUnsupported
	}
	return 0
}
func uiaPress(p *uiaPart) uintptr    { return uiaAct(p, "press", "") }
func uiaSetFocus(p *uiaPart) uintptr { return uiaAct(p, "focus", "") }
func uiaSetValue(p *uiaPart, value *uint16) uintptr {
	if value == nil {
		return uiaPointer
	}
	text := windows.UTF16PtrToString(value)
	if len(text) > 1<<20 {
		return 0x80070057
	}
	return uiaAct(p, "value", text)
}
func uiaGetValue(p *uiaPart, out *uintptr) uintptr {
	if out == nil {
		return uiaPointer
	}
	_, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	*out = uiaBSTR(n.Value)
	return 0
}
func uiaReadOnly(p *uiaPart, out *int32) uintptr {
	if out == nil {
		return uiaPointer
	}
	_, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	*out = 0
	if n.ReadOnly || n.Disabled {
		*out = 1
	}
	return 0
}
func toggleValue(n *desktopNode) int32 {
	if n.Mixed {
		return 2
	}
	if n.Checked {
		return 1
	}
	return 0
}
func uiaToggleState(p *uiaPart, out *int32) uintptr {
	if out == nil {
		return uiaPointer
	}
	_, n := p.tree()
	if n == nil {
		return uiaMissing
	}
	*out = toggleValue(n)
	return 0
}

func (h *uiaWindow) events(old, next *desktopTree) {
	if old == nil {
		return
	}
	if listening, _, _ := uiaListening.Call(); listening == 0 {
		return
	}
	structural := len(old.nodes) != len(next.nodes)
	for i := range next.nodes {
		n := &next.nodes[i]
		before := old.node(n.key)
		if before == nil || before.parent != n.parent || before.index != n.index {
			structural = true
			continue
		}
		if before.Accessibility == n.Accessibility {
			continue
		}
		obj := h.obtain(n.key, uiaSimple)
		if obj == nil {
			continue
		}
		ptr := uintptr(unsafe.Pointer(obj))
		if n.Focused && !before.Focused {
			uiaEvent.Call(ptr, 20005)
		}
		change := func(property uintptr, previous, current any) {
			if previous == current {
				return
			}
			a, b := variant(previous), variant(current)
			uiaChange.Call(ptr, property, uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&b)))
			if a.Kind == 8 {
				uiaFree.Call(a.Data)
				uiaFree.Call(b.Data)
			}
		}
		change(30005, before.Label, n.Label)
		change(30010, !before.Disabled, !n.Disabled)
		if uiaSupports(n.key, n, uiaValue) {
			change(30045, before.Value, n.Value)
		}
		if uiaSupports(n.key, n, uiaToggle) {
			change(30086, toggleValue(before), toggleValue(n))
		}
		uiaRelease(obj)
	}
	if structural {
		if root := h.obtain(accessRoot, uiaSimple); root != nil {
			uiaStructure.Call(uintptr(unsafe.Pointer(root)), 2, 0, 0)
			uiaRelease(root)
		}
	}
}
