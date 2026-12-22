package state

// Value is a readable, observable signal or memo.
type Value[T any] interface {
	Source
	Get() T
}

type observer struct {
	notify  func()
	signals []map[*observer]struct{}
	visited map[Source]bool
}

// Subscribe marks a consumer dirty synchronously after each changed Set,
// including inside Batch. It does not evaluate memos. The callback must only
// schedule work, never mutate sources or subscriptions. Call the returned
// function on the UI goroutine to detach. It is safe to call it repeatedly.
func Subscribe(source Source, notify func()) func() {
	if source == nil || notify == nil {
		panic("state: Subscribe requires a source and callback")
	}
	o := &observer{notify: notify}
	source.observe(o)
	o.visited = nil
	return o.stop
}

func (o *observer) stop() {
	for _, signals := range o.signals {
		delete(signals, o)
	}
	o.signals = nil
	o.notify = nil
}

func (s *Signal[T]) observe(o *observer) {
	if s.observers == nil {
		s.observers = make(map[*observer]struct{})
	}
	if _, ok := s.observers[o]; !ok {
		s.observers[o] = struct{}{}
		o.signals = append(o.signals, s.observers)
	}
}

func (m *Derived[T]) observe(o *observer) {
	if o.visited == nil {
		o.visited = make(map[Source]bool)
	}
	if o.visited[m] {
		return
	}
	o.visited[m] = true
	for _, input := range m.deps {
		input.observe(o)
	}
}
