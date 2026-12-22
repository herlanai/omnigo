//go:build !android && (amd64 || arm64)

package host

import (
	"context"
	"image"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

const (
	spiBase        = "/org/a11y/atspi/accessible"
	spiRoot        = spiBase + "/root"
	spiCachePath   = "/org/a11y/atspi/cache"
	spiPrefix      = "org.a11y.atspi."
	spiRegistry    = spiPrefix + "Registry"
	spiAccessible  = spiPrefix + "Accessible"
	spiApplication = spiPrefix + "Application"
	spiAction      = spiPrefix + "Action"
	spiComponent   = spiPrefix + "Component"
	spiText        = spiPrefix + "Text"
	spiEditable    = spiPrefix + "EditableText"
	spiProperties  = "org.freedesktop.DBus.Properties"
)

type spiRef struct {
	Bus  string
	Path dbus.ObjectPath
}
type spiServer struct {
	access *desktopAccess
	bus    string
	conn   *dbus.Conn
	parent atomic.Pointer[spiRef]
	id     atomic.Int32
	dirty  chan struct{}
}

func attachDesktopAccess(w *softwareWindow) {
	if os.Getenv("NO_AT_BRIDGE") == "1" || os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return
	}
	a := newDesktopAccess(w)
	server := &spiServer{access: a, dirty: make(chan struct{}, 1)}
	w.closeAccess = a.detach
	w.accessGeometry = func(size image.Point) {
		if size.X > 0 {
			a.size = size
		}
		if a.current.Load() != nil {
			a.origin = w.native.ClientOrigin()
		}
	}
	go server.serve()
}

// No auto-launch from a missing session bus. Failure to connect to the
// optional accessibility bus leaves the application's normal UI functional.
func spiBus(ctx context.Context) (*dbus.Conn, error) {
	session, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer session.Close()
	timeout, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var address string
	if err = session.Object("org.a11y.Bus", "/org/a11y/bus").CallWithContext(timeout, "org.a11y.Bus.GetAddress", 0).Store(&address); err != nil {
		return nil, err
	}
	return dbus.Connect(address, dbus.WithContext(ctx))
}

func (s *spiServer) serve() {
	a := s.access
	conn, err := spiBus(a.ctx)
	if err != nil {
		return
	}
	defer conn.Close()
	s.conn = conn
	native := a.native.Load()
	names := conn.Names()
	if native == nil || len(names) == 0 {
		return
	}
	s.bus = names[0]
	done, err := native.Post(a.ctx, func() error {
		w := a.window
		if w == nil {
			return context.Canceled
		}
		a.origin = w.native.ClientOrigin()
		a.snapshot()
		a.notify = func(_, _ *desktopTree) {
			select {
			case s.dirty <- struct{}{}:
			default:
			}
		}
		w.syncAccess = a.snapshot
		return nil
	})
	if err != nil {
		return
	}
	select {
	case err = <-done:
		if err != nil {
			return
		}
	case <-a.ctx.Done():
		return
	}
	defer func() {
		_, _ = native.Post(a.ctx, func() error {
			if a.window != nil {
				a.window.syncAccess = nil
				a.detach()
			}
			return nil
		})
	}()
	interfaces := []struct {
		name string
		api  any
	}{
		{spiAccessible, (*spiObject)(s)}, {spiProperties, (*spiProps)(s)},
		{spiApplication, (*spiApp)(s)}, {spiComponent, (*spiGeometry)(s)},
		{spiAction, (*spiActions)(s)}, {spiText, (*spiTextObject)(s)}, {spiEditable, (*spiEdit)(s)},
	}
	info := &introspect.Node{}
	for _, entry := range interfaces {
		if err = conn.ExportSubtree(entry.api, spiBase, entry.name); err != nil {
			return
		}
		info.Interfaces = append(info.Interfaces, introspect.Interface{Name: entry.name, Methods: introspect.Methods(entry.api)})
	}
	if err = conn.ExportSubtree(introspect.NewIntrospectable(info), spiBase, "org.freedesktop.DBus.Introspectable"); err != nil {
		return
	}
	if err = conn.Export((*spiCache)(s), spiCachePath, spiPrefix+"Cache"); err != nil {
		return
	}
	previous := a.current.Load()
	var parent spiRef
	ctx, cancel := context.WithTimeout(a.ctx, 6*time.Second)
	defer cancel()
	if err = conn.Object(spiRegistry, spiRoot).CallWithContext(ctx, spiPrefix+"Socket.Embed", 0, s.ref(0)).Store(&parent); err != nil {
		return
	}
	s.parent.Store(&parent)
	// Disconnect automatically removes this application from the registry.
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-conn.Context().Done():
			return
		case <-s.dirty:
			next := a.current.Load()
			if next != nil && next != previous {
				s.events(previous, next)
				previous = next
			}
		}
	}
}

func (s *spiServer) ref(key uint32) spiRef {
	if key == 0 {
		return spiRef{s.bus, spiRoot}
	}
	return spiRef{s.bus, dbus.ObjectPath(spiBase + "/" + strconv.FormatUint(uint64(key), 10))}
}
func spiNull() spiRef { return spiRef{"", "/org/a11y/atspi/null"} }
func (s *spiServer) parentOf(n *desktopNode) spiRef {
	if n.key == 0 {
		if p := s.parent.Load(); p != nil {
			return *p
		}
		return spiRef{spiRegistry, spiRoot}
	}
	return s.ref(n.parent)
}
func spiError(v string) *dbus.Error {
	return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{v})
}
func spiNode(s *spiServer, m dbus.Message) (*desktopTree, *desktopNode, *dbus.Error) {
	path, _ := m.Headers[dbus.FieldPath].Value().(dbus.ObjectPath)
	t := s.access.current.Load()
	if t != nil {
		if path == spiRoot {
			return t, spiRootNode(t), nil
		}
		key, err := strconv.ParseUint(strings.TrimPrefix(string(path), spiBase+"/"), 10, 32)
		if n := t.node(uint32(key)); err == nil && n != nil {
			return t, n, nil
		}
	}
	return nil, nil, dbus.NewError("org.freedesktop.DBus.Error.UnknownObject", []any{"stale accessible"})
}
func spiRootNode(t *desktopTree) *desktopNode {
	app := &desktopNode{index: -1, children: []uint32{accessRoot}}
	app.Role = "application"
	app.Label = t.nodes[0].Label
	app.rect = t.nodes[0].rect
	return app
}
func spiInterfaces(n *desktopNode) []string {
	out := []string{spiAccessible, spiComponent}
	if n.key == 0 {
		return append(out, spiApplication)
	}
	if n.CanPress || n.CanAdjust {
		out = append(out, spiAction)
	}
	if n.text != nil || n.Role == "text" || n.Role == "heading" || n.Role == "label" {
		out = append(out, spiText)
	}
	if n.text != nil && n.text.Editable && !n.ReadOnly {
		out = append(out, spiEditable)
	}
	return out
}
func spiRole(n *desktopNode) uint32 {
	if r, ok := spiRoles[n.Role]; ok {
		return r
	}
	return 39
}

var spiRoles = map[string]uint32{
	"application": 75, "window": 23, "alert": 2, "checkbox": 7, "switch": 7, "menuitemcheckbox": 8, "combobox": 11, "dialog": 16, "image": 27, "label": 29,
	"list": 31, "listitem": 32, "menu": 33, "menubar": 34, "menuitem": 35, "tab": 37, "tablist": 38, "progressbar": 42, "button": 43, "radio": 44, "menuitemradio": 45,
	"scrollbar": 48, "separator": 50, "slider": 51, "spinbutton": 52, "table": 55, "grid": 55, "cell": 56, "text": 61, "toolbar": 63, "tooltip": 64, "tree": 65, "treegrid": 66,
	"textbox": 79, "searchbox": 79, "heading": 83, "link": 88, "row": 90, "treeitem": 91,
}

func spiStates(n *desktopNode) []uint32 {
	state := uint64(1 << 30)
	flag := func(bit uint, b bool) {
		if b {
			state |= 1 << bit
		}
	}
	flag(4, n.Checked)
	flag(7, n.text != nil && n.text.Editable)
	flag(8, !n.Disabled)
	flag(9, n.HasPopup)
	flag(10, n.Expanded)
	flag(11, n.CanFocus)
	flag(12, n.Focused)
	flag(17, n.Multiline)
	flag(23, n.Selected)
	flag(24, !n.Disabled)
	flag(25, !n.rect.Empty())
	flag(26, n.text != nil && !n.Multiline)
	flag(32, n.Mixed)
	flag(36, n.Invalid)
	flag(38, n.text != nil)
	flag(41, n.Role == "checkbox" || n.Role == "switch" || n.Role == "radio")
	flag(42, n.HasPopup)
	flag(43, n.ReadOnly)
	return []uint32{uint32(state), uint32(state >> 32)}
}

type spiObject spiServer

func (s *spiObject) GetChildAtIndex(m dbus.Message, i int32) (spiRef, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return spiNull(), e
	}
	if i < 0 || int(i) >= len(n.children) {
		return spiNull(), spiError("invalid child index")
	}
	return (*spiServer)(s).ref(n.children[i]), nil
}
func (s *spiObject) GetChildren(m dbus.Message) ([]spiRef, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return nil, e
	}
	out := make([]spiRef, len(n.children))
	for i, key := range n.children {
		out[i] = (*spiServer)(s).ref(key)
	}
	return out, nil
}
func (s *spiObject) GetIndexInParent(m dbus.Message) (int32, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return -1, e
	}
	return int32(n.index), nil
}

type spiRelation struct {
	Kind    uint32
	Targets []spiRef
}

func (s *spiObject) GetRelationSet(m dbus.Message) ([]spiRelation, *dbus.Error) {
	t, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return nil, e
	}
	if k := t.byID[n.DescribedBy]; k != 0 {
		return []spiRelation{{18, []spiRef{(*spiServer)(s).ref(k)}}}, nil
	}
	return nil, nil
}
func (s *spiObject) GetRole(m dbus.Message) (uint32, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return 0, e
	}
	return spiRole(n), nil
}
func (s *spiObject) GetRoleName(m dbus.Message) (string, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return "", e
	}
	return n.Role, nil
}
func (s *spiObject) GetLocalizedRoleName(m dbus.Message) (string, *dbus.Error) {
	return s.GetRoleName(m)
}
func (s *spiObject) GetState(m dbus.Message) ([]uint32, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return nil, e
	}
	return spiStates(n), nil
}
func (s *spiObject) GetAttributes(m dbus.Message) (map[string]string, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return nil, e
	}
	return map[string]string{"id": n.ID, "toolkit": "OmniGo", "xml-roles": n.Role}, nil
}
func (s *spiObject) GetApplication(m dbus.Message) (spiRef, *dbus.Error) {
	_, _, e := spiNode((*spiServer)(s), m)
	return (*spiServer)(s).ref(0), e
}
func (s *spiObject) GetInterfaces(m dbus.Message) ([]string, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return nil, e
	}
	return spiInterfaces(n), nil
}

type spiApp spiServer

func (s *spiApp) GetLocale(category uint32) (string, *dbus.Error) { return os.Getenv("LANG"), nil }

type spiProps spiServer

func (s *spiProps) GetAll(m dbus.Message, iface string) (map[string]dbus.Variant, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return nil, e
	}
	props := map[string]dbus.Variant{"version": dbus.MakeVariant(uint32(1))}
	add := func(k string, v any) { props[k] = dbus.MakeVariant(v) }
	switch iface {
	case spiAccessible:
		add("Name", n.Label)
		add("Description", n.Description)
		add("Parent", (*spiServer)(s).parentOf(n))
		add("ChildCount", int32(len(n.children)))
		add("Locale", os.Getenv("LANG"))
		add("AccessibleId", n.ID)
	case spiApplication:
		add("Id", s.id.Load())
		add("ToolkitName", "OmniGo")
		add("Version", "1")
		add("ToolkitVersion", "1")
		add("AtspiVersion", "2.1")
		add("InterfaceVersion", uint32(1))
	case spiAction:
		add("NActions", int32(len(spiActionList(n))))
	case spiText:
		value, _, end := spiTextData(n)
		add("CharacterCount", int32(utf8.RuneCountInString(value)))
		add("CaretOffset", end)
	case spiComponent, spiEditable:
	default:
		return nil, spiError("unknown interface")
	}
	return props, nil
}
func (s *spiProps) Get(m dbus.Message, iface, property string) (dbus.Variant, *dbus.Error) {
	all, e := s.GetAll(m, iface)
	if e != nil {
		return dbus.Variant{}, e
	}
	v, ok := all[property]
	if !ok {
		return dbus.Variant{}, spiError("unknown property")
	}
	return v, nil
}
func (s *spiProps) Set(m dbus.Message, iface, property string, value dbus.Variant) *dbus.Error {
	id, ok := value.Value().(int32)
	if m.Headers[dbus.FieldPath].Value() == dbus.ObjectPath(spiRoot) && iface == spiApplication && property == "Id" && ok {
		s.id.Store(id)
		return nil
	}
	return spiError("read-only property")
}

type spiCache spiServer
type spiCacheItem struct {
	Ref, Application, Parent spiRef
	Index, Count             int32
	Interfaces               []string
	Name                     string
	Role                     uint32
	Description              string
	States                   []uint32
}

func (s *spiServer) item(n *desktopNode) spiCacheItem {
	return spiCacheItem{s.ref(n.key), s.ref(0), s.parentOf(n), int32(n.index), int32(len(n.children)), spiInterfaces(n), n.Label, spiRole(n), n.Description, spiStates(n)}
}
func (s *spiCache) GetItems() ([]spiCacheItem, *dbus.Error) {
	t := s.access.current.Load()
	if t == nil {
		return nil, spiError("window closed")
	}
	items := make([]spiCacheItem, 0, len(t.nodes)+1)
	items = append(items, (*spiServer)(s).item(spiRootNode(t)))
	for i := range t.nodes {
		items = append(items, (*spiServer)(s).item(&t.nodes[i]))
	}
	return items, nil
}

func (s *spiServer) events(old, next *desktopTree) {
	event := func(key uint32, kind, detail string, v, w int32, value any) {
		_ = s.conn.Emit(s.ref(key).Path, spiPrefix+"Event.Object."+kind, detail, v, w, dbus.MakeVariant(value), map[string]dbus.Variant{})
	}
	if old != nil {
		for _, n := range old.nodes {
			if next.node(n.key) == nil {
				event(n.parent, "ChildrenChanged", "remove", int32(n.index), 0, s.ref(n.key))
				_ = s.conn.Emit(spiCachePath, spiPrefix+"Cache.RemoveAccessible", s.ref(n.key))
			}
		}
	}
	for i := range next.nodes {
		n := &next.nodes[i]
		before := old.node(n.key)
		if before == nil {
			_ = s.conn.Emit(spiCachePath, spiPrefix+"Cache.AddAccessible", s.item(n))
			event(n.parent, "ChildrenChanged", "add", int32(n.index), 0, s.ref(n.key))
			continue
		}
		if before.Label != n.Label {
			event(n.key, "PropertyChange", "accessible-name", 0, 0, n.Label)
		}
		if n.text != nil && before.text != nil {
			if before.text.Text != n.text.Text {
				start, removed, added := spiTextChanges(before.text.Text, n.text.Text)
				if removed != "" {
					event(n.key, "TextChanged", "delete", start, int32(utf8.RuneCountInString(removed)), removed)
				}
				if added != "" {
					event(n.key, "TextChanged", "insert", start, int32(utf8.RuneCountInString(added)), added)
				}
			}
			if before.text.Selected != n.text.Selected {
				_, _, caret := spiTextData(n)
				event(n.key, "TextCaretMoved", "", caret, 0, int32(0))
				if before.text.Selected.Length != 0 || n.text.Selected.Length != 0 {
					event(n.key, "TextSelectionChanged", "", 0, 0, int32(0))
				}
			}
		} else if before.Value != n.Value {
			event(n.key, "PropertyChange", "accessible-value", 0, 0, n.Value)
		}
		for _, state := range []struct {
			name      string
			prev, now bool
		}{
			{"focused", before.Focused, n.Focused}, {"checked", before.Checked, n.Checked}, {"enabled", !before.Disabled, !n.Disabled}, {"selected", before.Selected, n.Selected}, {"expanded", before.Expanded, n.Expanded},
		} {
			if state.prev != state.now {
				v := int32(0)
				if state.now {
					v = 1
				}
				event(n.key, "StateChanged", state.name, v, 0, int32(0))
			}
		}
	}
}
