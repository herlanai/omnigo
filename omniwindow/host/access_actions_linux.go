//go:build !android && (amd64 || arm64)

package host

import (
	"image"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type spiActionItem struct{ Name, Description, Key string }
type spiActions spiServer

func spiActionList(n *desktopNode) []spiActionItem {
	var out []spiActionItem
	if n.CanPress {
		out = append(out, spiActionItem{Name: "press", Description: n.Description})
	}
	if n.CanAdjust {
		out = append(out, spiActionItem{Name: "increment"}, spiActionItem{Name: "decrement"})
	}
	return out
}
func (s *spiActions) GetActions(m dbus.Message) ([]spiActionItem, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return nil, e
	}
	return spiActionList(n), nil
}
func (s *spiActions) action(m dbus.Message, i int32) (*desktopNode, spiActionItem, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return nil, spiActionItem{}, e
	}
	items := spiActionList(n)
	if i < 0 || int(i) >= len(items) {
		return nil, spiActionItem{}, spiError("action unavailable")
	}
	return n, items[i], nil
}
func (s *spiActions) GetName(m dbus.Message, i int32) (string, *dbus.Error) {
	_, v, e := s.action(m, i)
	return v.Name, e
}
func (s *spiActions) GetLocalizedName(m dbus.Message, i int32) (string, *dbus.Error) {
	return s.GetName(m, i)
}
func (s *spiActions) GetDescription(m dbus.Message, i int32) (string, *dbus.Error) {
	_, v, e := s.action(m, i)
	return v.Description, e
}
func (s *spiActions) GetKeyBinding(m dbus.Message, i int32) (string, *dbus.Error) {
	_, v, e := s.action(m, i)
	return v.Key, e
}
func (s *spiActions) DoAction(m dbus.Message, i int32) (bool, *dbus.Error) {
	n, v, e := s.action(m, i)
	if e != nil {
		return false, e
	}
	return s.access.perform(n.key, v.Name, "") == nil, nil
}

type spiGeometry spiServer
type spiRect struct{ X, Y, W, H int32 }

func (s *spiGeometry) point(m dbus.Message, x, y int32, space uint32) (*desktopTree, *desktopNode, image.Point, *dbus.Error) {
	t, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return nil, nil, image.Point{}, e
	}
	pt := image.Pt(int(x), int(y))
	switch space {
	case 0:
		pt = pt.Sub(t.origin)
	case 1:
	case 2:
		if p := t.node(n.parent); p != nil {
			pt = pt.Add(p.rect.Min)
		}
	default:
		return nil, nil, image.Point{}, spiError("unknown coordinate space")
	}
	return t, n, pt, nil
}
func (s *spiGeometry) Contains(m dbus.Message, x, y int32, space uint32) (bool, *dbus.Error) {
	_, n, p, e := s.point(m, x, y, space)
	if e != nil {
		return false, e
	}
	return p.In(n.rect), nil
}
func (s *spiGeometry) GetAccessibleAtPoint(m dbus.Message, x, y int32, space uint32) (spiRef, *dbus.Error) {
	t, n, p, e := s.point(m, x, y, space)
	if e != nil {
		return spiNull(), e
	}
	k := t.hit(p, max(accessRoot, n.key))
	if k == 0 {
		return spiNull(), nil
	}
	return (*spiServer)(s).ref(k), nil
}
func (s *spiGeometry) GetExtents(m dbus.Message, space uint32) (spiRect, *dbus.Error) {
	_, n, p, e := s.point(m, 0, 0, space)
	if e != nil {
		return spiRect{}, e
	}
	r := n.rect.Sub(p)
	return spiRect{int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy())}, nil
}
func (s *spiGeometry) GetPosition(m dbus.Message, space uint32) (int32, int32, *dbus.Error) {
	r, e := s.GetExtents(m, space)
	return r.X, r.Y, e
}
func (s *spiGeometry) GetSize(m dbus.Message) (int32, int32, *dbus.Error) {
	r, e := s.GetExtents(m, 1)
	return r.W, r.H, e
}
func (s *spiGeometry) GrabFocus(m dbus.Message) (bool, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return false, e
	}
	return s.access.perform(n.key, "focus", "") == nil, nil
}
func (s *spiGeometry) GetLayer(m dbus.Message) (uint32, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return 0, e
	}
	if n.key <= accessRoot {
		return 7, nil
	}
	return 3, nil
}
func (s *spiGeometry) GetAlpha(m dbus.Message) (float64, *dbus.Error) {
	_, _, e := spiNode((*spiServer)(s), m)
	return 1, e
}

type spiTextObject spiServer
type spiEdit spiServer

// Send only the changed runes on D-Bus. Re-announcing an entire document on
// every keystroke both overwhelms speech clients and duplicates its contents.
func spiTextChanges(before, after string) (start int32, removed, added string) {
	for len(before) != 0 && len(after) != 0 {
		_, size := utf8.DecodeRuneInString(before)
		if !strings.HasPrefix(after, before[:size]) {
			break
		}
		before, after = before[size:], after[size:]
		start++
	}
	for len(before) != 0 && len(after) != 0 {
		_, size := utf8.DecodeLastRuneInString(before)
		if !strings.HasSuffix(after, before[len(before)-size:]) {
			break
		}
		before, after = before[:len(before)-size], after[:len(after)-size]
	}
	return start, before, after
}

// AT-SPI counts characters, the native text API counts UTF-16 units, and
// strings use byte indices. Avoid allocating the entire document as []rune.
func spiTextRange(text string, start, end int32) (string, ui.TextRange, bool) {
	if start < 0 || (end != -1 && end < start) {
		return "", ui.TextRange{}, false
	}
	var index int32
	left, location, units := 0, 0, 0
	for pos := 0; ; {
		if index == start {
			left, location = pos, units
		}
		if index == end || (end == -1 && pos == len(text) && index >= start) {
			return text[left:pos], ui.TextRange{Location: location, Length: units - location}, true
		}
		if pos == len(text) {
			return "", ui.TextRange{}, false
		}
		r, size := utf8.DecodeRuneInString(text[pos:])
		pos += size
		units += utf16.RuneLen(r)
		index++
	}
}

func spiTextData(n *desktopNode) (string, int32, int32) {
	if n.text == nil {
		return n.Value, 0, 0
	}
	text, r := n.text.Text, n.text.Selected
	var begin, end int32
	units := 0
	for _, v := range text {
		if units < r.Location {
			begin++
		}
		if units >= r.Location+r.Length {
			break
		}
		end++
		units += utf16.RuneLen(v)
	}
	return text, begin, end
}
func (s *spiTextObject) GetText(m dbus.Message, start, end int32) (string, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return "", e
	}
	text := n.Value
	if n.text != nil {
		text = n.text.Text
	}
	if start == 0 && end == -1 {
		return text, nil
	}
	value, _, ok := spiTextRange(text, start, end)
	if !ok {
		return "", spiError("invalid character range")
	}
	return value, nil
}
func (s *spiTextObject) GetCharacterAtOffset(m dbus.Message, index int32) (int32, *dbus.Error) {
	text, e := s.GetText(m, index, index+1)
	if e != nil {
		return 0, e
	}
	r, _ := utf8.DecodeRuneInString(text)
	return r, nil
}
func (s *spiTextObject) GetNSelections(m dbus.Message) (int32, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return 0, e
	}
	_, a, b := spiTextData(n)
	if a == b {
		return 0, nil
	}
	return 1, nil
}
func (s *spiTextObject) GetSelection(m dbus.Message, index int32) (int32, int32, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return -1, -1, e
	}
	_, a, b := spiTextData(n)
	if index != 0 || a == b {
		return -1, -1, spiError("invalid selection")
	}
	return a, b, nil
}
func (s *spiTextObject) SetSelection(m dbus.Message, index, start, end int32) (bool, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return false, e
	}
	if start < 0 || index != 0 || end < start || n.text == nil {
		return false, nil
	}
	err := s.access.mutate(n.key, func(surface *ui.Surface, live *desktopNode) error {
		if live.text == nil || live.text.Text != n.text.Text {
			return spiError("stale text")
		}
		_, selection, ok := spiTextRange(live.text.Text, start, end)
		if !ok {
			return spiError("invalid text range")
		}
		return surface.SelectAccessibleText(n.ID, selection)
	})
	return err == nil, nil
}
func (s *spiTextObject) SetCaretOffset(m dbus.Message, offset int32) (bool, *dbus.Error) {
	return s.SetSelection(m, 0, offset, offset)
}
func (s *spiEdit) SetTextContents(m dbus.Message, value string) (bool, *dbus.Error) {
	_, n, e := spiNode((*spiServer)(s), m)
	if e != nil {
		return false, e
	}
	if n.text == nil || !n.text.Editable || len(value) > 1<<20 {
		return false, nil
	}
	return s.access.perform(n.key, "value", value) == nil, nil
}
