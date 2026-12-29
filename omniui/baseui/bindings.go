package baseui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/herlanai/omnigo/omniui/state"
)

// A builder replaces this immutable description on each setter, so reusing
// the builder cannot redirect the subscriptions of an already mounted view.
type bindingSpec struct {
	text     state.Value[string]
	disabled state.Value[bool]
	value    state.Value[float64]
	width    state.Value[float64]
	height   state.Value[float64]
}

func (e *Element) editBindings() *bindingSpec {
	b := new(bindingSpec)
	if e.bindings != nil {
		*b = *e.bindings
	}
	e.bindings = b
	return b
}

// BindText binds the caption and the implicit accessibility label of a Text,
// Button or Badge. An explicit Label is preserved. A nil value removes the binding.
func (e *Element) BindText(source state.Value[string]) *Element {
	e.editBindings().text = source
	return e
}

// BindDisabled binds the disabled state, including inheritance by children.
func (e *Element) BindDisabled(source state.Value[bool]) *Element {
	e.editBindings().disabled = source
	return e
}

// BindValue binds a Slider or Progress value. A slider's change callback
// must still update the underlying model.
func (e *Element) BindValue(source state.Value[float64]) *Element {
	e.editBindings().value = source
	return e
}

// BindWidth follows a nonnegative width in logical pixels. Zero has the
// same automatic sizing behavior as Width(0). Pass nil to remove the binding.
func (e *Element) BindWidth(source state.Value[float64]) *Element {
	e.editBindings().width = source
	return e
}

// BindHeight follows a nonnegative height in logical pixels. Zero has the
// same automatic sizing behavior as Height(0). Pass nil to remove the binding.
func (e *Element) BindHeight(source state.Value[float64]) *Element {
	e.editBindings().height = source
	return e
}

type bindingValues struct {
	text          string
	disabled      bool
	value         float64
	width, height float64
}

func (e *Element) readBindings() (v bindingValues, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("baseui: binding %q: %v", e.id, p)
		}
	}()
	b := e.bindings
	v = bindingValues{text: e.text, disabled: e.disabled, value: e.value, width: e.width, height: e.height}
	if b.text != nil {
		switch e.kind {
		case TextKind, ButtonKind, BadgeKind:
			v.text = b.text.Get()
		default:
			return v, fmt.Errorf("baseui: BindText requires Text, Button or Badge (%s)", e.id)
		}
	}
	if b.disabled != nil {
		v.disabled = b.disabled.Get()
	}
	if b.width != nil {
		v.width = b.width.Get()
		if !finite(v.width) || v.width < 0 {
			return v, fmt.Errorf("baseui: invalid bound width (%s)", e.id)
		}
	}
	if b.height != nil {
		v.height = b.height.Get()
		if !finite(v.height) || v.height < 0 {
			return v, fmt.Errorf("baseui: invalid bound height (%s)", e.id)
		}
	}
	if b.value != nil {
		v.value = b.value.Get()
		switch e.kind {
		case SliderKind:
			if _, err = Snap(v.value, e.min, e.max, e.step); err != nil {
				return v, err
			}
		case ProgressKind:
			if !finite(v.value) || v.value < 0 || v.value > 1 {
				return v, fmt.Errorf("baseui: progress must be in [0,1] (%s)", e.id)
			}
		default:
			return v, fmt.Errorf("baseui: BindValue requires Slider or Progress (%s)", e.id)
		}
	}
	return v, nil
}

func (e *Element) applyBindings(v bindingValues) {
	if e.bindings.text != nil && !e.explicitLabel && e.label == e.text {
		e.label = v.text
	}
	e.text, e.disabled, e.value = v.text, v.disabled, v.value
	e.width, e.height = v.width, v.height
}

type bindingSet struct {
	stop        []func()
	nodes       []mountedBinding
	head        *mountedBinding
	wakePending bool
}

type mountedBinding struct {
	element *Element
	next    *mountedBinding
	queued  bool
	staged  bindingValues
}

// Attach only after the entire candidate tree passed Mount validation.
func (s *Surface) replaceBindings(bound []*Element) {
	if s.bindings != nil {
		for _, stop := range s.bindings.stop {
			stop()
		}
		s.bindings = nil
	}
	if len(bound) == 0 {
		return
	}
	set := &bindingSet{nodes: make([]mountedBinding, len(bound)), stop: make([]func(), 0, len(bound))}
	s.bindings = set
	for i, e := range bound {
		node := &set.nodes[i]
		node.element = e
		notify := func() {
			if !node.queued {
				node.next = set.head
				set.head = node
				node.queued = true
			}
			if !set.wakePending && s.bindingWake != nil {
				set.wakePending = true
				s.bindingWake()
			}
		}
		b := e.bindings
		if b.text != nil {
			set.stop = append(set.stop, state.Subscribe(b.text, notify))
		}
		if b.disabled != nil {
			set.stop = append(set.stop, state.Subscribe(b.disabled, notify))
		}
		if b.value != nil {
			set.stop = append(set.stop, state.Subscribe(b.value, notify))
		}
		if b.width != nil {
			set.stop = append(set.stop, state.Subscribe(b.width, notify))
		}
		if b.height != nil {
			set.stop = append(set.stop, state.Subscribe(b.height, notify))
		}
	}
}

// SetBindingInvalidator installs the host's UI-thread wakeup hook. It must
// schedule a later refresh, never synchronously call Mount or FlushBindings.
func (s *Surface) SetBindingInvalidator(wake func()) {
	if s.closed {
		return
	}
	s.bindingWake = wake
	if s.BindingsPending() && wake != nil {
		s.bindings.wakePending = true
		wake()
	}
}

// BindingsPending reports changed signals on the mounted snapshot.
func (s *Surface) BindingsPending() bool { return s.bindings != nil && s.bindings.head != nil }

// FlushBindings applies pending changes as a batch on the owning UI thread.
// If reading a memo or validating a value fails, the previous snapshot stays
// intact and the next write schedules a retry.
func (s *Surface) FlushBindings() error {
	if s.closed {
		return errors.New("baseui: closed surface")
	}
	if !s.BindingsPending() {
		return nil
	}
	set := s.bindings
	set.wakePending = false
	remount := false
	for n := set.head; n != nil; n = n.next {
		v, err := n.element.readBindings()
		if err != nil {
			return err
		}
		n.staged = v
		if n.element.disabled != v.disabled {
			remount = true
		}
	}
	// Disabled ancestors affect inherited flags, layers, IME, pointer capture
	// and focus. Reuse Mount's full reconciliation without calling View.
	if remount {
		return s.Mount(s.root)
	}
	layout, dirty := false, false
	for n := set.head; n != nil; {
		e, v := n.element, n.staged
		resized := e.width != v.width || e.height != v.height
		if resized || e.text != v.text || e.value != v.value {
			if resized || (e.text != v.text && !s.captionFits(e, v.text)) {
				layout = true
			}
			e.applyBindings(v)
			dirty = true
		}
		n.queued = false
		next := n.next
		n.next = nil
		n.staged = bindingValues{}
		n = next
	}
	set.head = nil
	if layout {
		s.relayout()
		s.syncHover()
	} else if dirty {
		s.touch()
	}
	return nil
}

// A growing row child gets its width from the available space, not from
// its text. An unwrapped label's height depends only on its line count.
func (s *Surface) captionFits(e *Element, next string) bool {
	if e.measureContent != nil {
		return false
	}
	if e.height == 0 && e.kind == TextKind && (e.wrap || strings.Count(e.text, "\n") != strings.Count(next, "\n")) {
		return false
	}
	if e.width > 0 {
		return true
	}
	if e.grow <= 0 || isAbsolute(e) {
		return false
	}
	i, ok := s.index[e.id]
	if !ok {
		return false
	}
	parent, ok := s.index[s.entries[i].parent]
	return ok && s.entries[parent].element.kind == RowKind
}
