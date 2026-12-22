// Package state provides typed, UI-goroutine-local state. Create signals and
// memos once in the window factory. Read them in View and write in callbacks.
package state

// Scope groups changes for a single observer. Its zero value is usable.
type Scope struct {
	Invalidate func()
	depth      int
	dirty      bool
}

// Batch makes writes visible immediately and notifies once at the end of
// the outermost batch. It does not roll back writes on panic.
func (s *Scope) Batch(fn func()) {
	s.depth++
	defer func() { s.depth--; s.flush() }()
	fn()
}

func (s *Scope) flush() {
	if s.depth == 0 && s.dirty {
		s.dirty = false
		if s.Invalidate != nil {
			s.Invalidate()
		}
	}
}

// Source is a signal or memo used by a derived value.
type Source interface {
	revision() uint64
	observe(*observer)
}

// Signal holds a comparable value. Do not copy a signal after first use.
type Signal[T comparable] struct {
	scope     *Scope
	value     T
	version   uint64
	observers map[*observer]struct{}
}

// New creates a signal. A nil scope skips window-wide invalidation while
// direct subscribers still receive changes.
func New[T comparable](scope *Scope, initial T) *Signal[T] {
	return &Signal[T]{scope: scope, value: initial}
}

func (s *Signal[T]) Get() T           { return s.value }
func (s *Signal[T]) revision() uint64 { return s.version }

// Set reports whether the value changed.
func (s *Signal[T]) Set(value T) bool {
	if s.value == value {
		return false
	}
	s.value = value
	s.version++
	for o := range s.observers {
		o.notify()
	}
	if s.scope != nil {
		s.scope.dirty = true
		s.scope.flush()
	}
	return true
}

// Derived caches the result of a pure computation. Its observers listen
// directly to its underlying signals, leaving evaluation lazy.
type Derived[T any] struct {
	compute func() T
	deps    []Source
	seen    []uint64
	value   T
	version uint64
	busy    bool
}

// Memo computes on first read and after any listed input changes. Include
// every signal or memo the function reads. Computations must not write state.
func Memo[T any](compute func() T, inputs ...Source) *Derived[T] {
	return &Derived[T]{compute: compute, deps: append([]Source(nil), inputs...), seen: make([]uint64, len(inputs))}
}

func (m *Derived[T]) revision() uint64 { m.Get(); return m.version }

func (m *Derived[T]) Get() T {
	if m.busy {
		panic("state: cyclic memo")
	}
	m.busy = true
	defer func() { m.busy = false }()
	changed := m.version == 0
	for i, d := range m.deps {
		if d.revision() != m.seen[i] {
			changed = true
			break
		}
	}
	if changed {
		value := m.compute()
		for i, d := range m.deps {
			m.seen[i] = d.revision()
		}
		m.value = value
		m.version++
	}
	return m.value
}
