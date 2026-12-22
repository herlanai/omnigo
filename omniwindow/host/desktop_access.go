//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"context"
	"errors"
	"image"
	"math"
	"sync/atomic"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/nativewindow"
)

// Accessible objects use monotonically allocated identities. A stale client
// cannot act on a different element reusing the same ID after removal.
const accessRoot uint32 = 1

type desktopNode struct {
	ui.Accessibility
	key, parent uint32
	index       int
	children    []uint32
	rect        image.Rectangle // physical client pixels
	text        *ui.NativeTextState
}
type desktopTree struct {
	byKey  map[uint32]*desktopNode
	byID   map[string]uint32
	nodes  []desktopNode
	origin image.Point
	focus  uint32
}

func (t *desktopTree) node(key uint32) *desktopNode {
	if t == nil {
		return nil
	}
	return t.byKey[key]
}
func (t *desktopTree) hit(p image.Point, root uint32) uint32 {
	n := t.node(root)
	if n == nil || !p.In(n.rect) {
		return 0
	}
	for {
		child := uint32(0)
		for i := len(n.children) - 1; i >= 0; i-- {
			if c := t.node(n.children[i]); c != nil && p.In(c.rect) {
				child = c.key
				break
			}
		}
		if child == 0 {
			return n.key
		}
		n = t.node(child)
	}
}

type desktopAccess struct {
	current atomic.Pointer[desktopTree]
	ctx     context.Context
	native  atomic.Pointer[nativewindow.Window]
	// Only UI callbacks access the fields below.
	window       *softwareWindow
	next         uint32
	revision     uint64
	scale        float64
	size, origin image.Point
	scratch      []ui.Accessibility
	notify       func(*desktopTree, *desktopTree)
}

func newDesktopAccess(w *softwareWindow) *desktopAccess {
	a := &desktopAccess{ctx: w.ctx, window: w, next: accessRoot}
	a.native.Store(w.native)
	a.size = image.Pt(w.content.Width, w.content.Height)
	return a
}
func (a *desktopAccess) detach() {
	// OS clients may keep a provider alive. Do not retain the native window,
	// its application callbacks, and its closed surface through that provider.
	a.native.Store(nil)
	a.window = nil
	a.current.Store(nil)
	a.notify = nil
	a.scratch = nil
}
func (a *desktopAccess) snapshot() {
	w := a.window
	if w == nil {
		return
	}
	revision, scale := w.surface.AccessibilityRevision(), w.scale()
	old := a.current.Load()
	sameWindow := a.scale == scale && old != nil && old.origin == a.origin && old.nodes[0].rect.Max == a.size && old.nodes[0].Label == w.content.Title
	if sameWindow && revision != 0 && a.revision == revision {
		return
	}
	a.revision, a.scale = revision, scale
	previous := len(a.scratch)
	a.scratch = w.surface.AppendAccessibility(a.scratch[:0])
	if len(a.scratch) < previous {
		clear(a.scratch[len(a.scratch):previous])
	}
	// Remounting increments the revision even when exposed data is unchanged.
	// Avoid allocating another immutable tree or raising duplicate events.
	if sameWindow && len(old.nodes) == len(a.scratch)+1 {
		same := true
		for i, v := range a.scratch {
			n := &old.nodes[i+1]
			if n.Accessibility != v {
				same = false
				break
			}
			if n.text != nil {
				// A selection or marked range can move without changing Value.
				if text, ok := w.surface.AccessibleText(v.ID); !ok || text != *n.text {
					same = false
					break
				}
			}
		}
		if same {
			return
		}
	}
	tree := &desktopTree{nodes: make([]desktopNode, len(a.scratch)+1), byKey: make(map[uint32]*desktopNode, len(a.scratch)+1), byID: make(map[string]uint32, len(a.scratch)), origin: a.origin}
	tree.nodes[0] = desktopNode{key: accessRoot, rect: image.Rectangle{Max: a.size}, Accessibility: ui.Accessibility{Role: "window", Label: w.content.Title, Bounds: ui.Rect{W: float64(a.size.X) / scale, H: float64(a.size.Y) / scale}}}
	tree.byKey[accessRoot] = &tree.nodes[0]
	px := func(v float64) int { return int(math.Round(v * scale)) }
	for i, state := range a.scratch {
		var key uint32
		if old != nil {
			if prev := old.node(old.byID[state.ID]); prev != nil && prev.Role == state.Role {
				key = prev.key
			}
		}
		if key == 0 {
			a.next++
			key = a.next
		}
		parent := tree.byKey[tree.byID[state.Parent]]
		if parent == nil {
			parent = &tree.nodes[0]
		}
		r := state.Bounds
		node := &tree.nodes[i+1]
		*node = desktopNode{key: key, Accessibility: state, parent: parent.key, index: len(parent.children), rect: image.Rect(px(r.X), px(r.Y), px(r.X+r.W), px(r.Y+r.H))}
		if state.Role == "textbox" || state.Role == "searchbox" || state.Role == "combobox" {
			if text, ok := w.surface.AccessibleText(state.ID); ok {
				node.text = &text
			}
		}
		if state.Focused {
			tree.focus = key
		}
		parent.children = append(parent.children, key)
		tree.byKey[key] = node
		tree.byID[state.ID] = key
	}
	a.current.Store(tree)
	if a.notify != nil {
		a.notify(old, tree)
	}
}

func (a *desktopAccess) perform(key uint32, action, value string) error {
	return a.mutate(key, func(s *ui.Surface, n *desktopNode) error {
		return s.AccessibilityAction(n.ID, action, value)
	})
}

// External AT-SPI and UIA callers access immutable snapshots. Marshal only
// actions to the owning UI queue and revalidate identity at execution time.
func (a *desktopAccess) mutate(key uint32, change func(*ui.Surface, *desktopNode) error) error {
	apply := func() error {
		w := a.window
		if w == nil || w.closed || a.ctx.Err() != nil {
			return errors.New("accessibility: window closed")
		}
		a.snapshot()
		n := a.current.Load().node(key)
		if n == nil || key == accessRoot || n.Disabled {
			return errors.New("accessibility: element unavailable")
		}
		if err := change(w.surface, n); err != nil {
			return err
		}
		if err := w.mount(); err != nil {
			return err
		}
		a.snapshot()
		if w.native != nil {
			w.native.Invalidate()
		}
		return nil
	}
	if OnUIThread() {
		return apply()
	}
	native := a.native.Load()
	if native == nil {
		return errors.New("accessibility: window closed")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Second)
	defer cancel()
	result, err := native.Post(ctx, apply)
	if err != nil {
		return err
	}
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
