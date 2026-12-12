//go:build linux && !android && (amd64 || arm64)

package clipboard

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
)

// X11 selections are served on demand, including while the UI is idle. Keep
// this connection independent of the host's Xlib event loop. Only materialized
// bytes cross the boundary. Application callbacks stay on the caller's thread.
type xSelection struct {
	conn                               *xgb.Conn
	owner                              x.Window
	selection, targets, incr, property x.Atom
	formats                            map[string][]x.Atom
	chunk                              int
	done                               chan struct{}

	mu        sync.Mutex
	offered   map[x.Atom][]byte
	requestor x.Window
	incoming  chan xgb.Event
	transfers map[x.Window]*xTransfer
	closed    bool
}

type xTransfer struct {
	target, property x.Atom
	data             []byte
	timer            *time.Timer
}

const selectionTimeout = 2 * time.Second

func openAdapter(o Options) (adapter, error) {
	if o.Owner != 0 || o.Name != "" {
		return nil, ErrUnsupported
	}
	return openSelection("CLIPBOARD")
}

func openSelection(name string) (*xSelection, error) {
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("clipboard: open X11: %w", err)
	}
	s := &xSelection{conn: conn, done: make(chan struct{}), formats: make(map[string][]x.Atom), transfers: make(map[x.Window]*xTransfer)}
	defer func() {
		if err != nil {
			conn.Close()
		}
	}()
	// XChangeProperty's header is six 32-bit words.
	s.chunk = min(128<<10, int(x.Setup(conn).MaximumRequestLength)*4-24)
	if s.chunk < 1024 {
		err = ErrUnsupported
		return nil, err
	}
	s.owner, err = s.window()
	if err != nil {
		return nil, err
	}
	atom := func(n string) x.Atom {
		if err != nil {
			return 0
		}
		var a *x.InternAtomReply
		a, err = x.InternAtom(conn, false, uint16(len(n)), n).Reply()
		if err != nil {
			return 0
		}
		return a.Atom
	}
	s.selection = atom(name)
	s.targets = atom("TARGETS")
	s.property = atom("_OMNIGO_SELECTION")
	s.incr = atom("INCR")
	s.formats[Text] = []x.Atom{atom("UTF8_STRING"), atom("text/plain;charset=utf-8"), atom(Text), x.AtomString}
	for _, f := range []string{HTML, Markdown, PNG, URIList} {
		s.formats[f] = []x.Atom{atom(f)}
	}
	if err != nil {
		return nil, err
	}
	go s.serve()
	return s, nil
}

func (s *xSelection) window() (x.Window, error) {
	id, err := x.NewWindowId(s.conn)
	if err != nil {
		return 0, err
	}
	return id, x.CreateWindowChecked(s.conn, 0, id, x.Setup(s.conn).DefaultScreen(s.conn).Root, 0, 0, 1, 1, 0, x.WindowClassInputOnly, 0, x.CwEventMask, []uint32{x.EventMaskPropertyChange}).Check()
}

func (s *xSelection) write(items []map[string][]byte) error {
	if len(items) > 1 {
		return ErrUnsupported
	}
	payload := make(map[x.Atom][]byte)
	for _, item := range items {
		for f, data := range item {
			targets := s.formats[f]
			if len(targets) == 0 {
				return ErrUnsupported
			}
			if f == Text && !utf8.Valid(data) {
				return ErrFormat
			}
			for _, t := range targets {
				if t == x.AtomString {
					// XA_STRING is Latin-1. Never label arbitrary UTF-8 as STRING.
					if latin, ok := latin1(data); ok {
						payload[t] = latin
					}
					continue
				}
				payload[t] = data
			}
		}
	}
	owner := s.owner
	if len(items) == 0 {
		owner = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := x.SetSelectionOwnerChecked(s.conn, owner, s.selection, x.TimeCurrentTime).Check(); err != nil {
		return err
	}
	current, err := x.GetSelectionOwner(s.conn, s.selection).Reply()
	if err != nil {
		return err
	}
	if current.Owner != owner {
		return errors.New("clipboard: X11 ownership changed during write")
	}
	s.offered = payload
	return nil
}

func latin1(data []byte) ([]byte, bool) {
	for i, c := range data {
		if c < utf8.RuneSelf {
			continue
		}
		out := append([]byte(nil), data[:i]...)
		for _, r := range string(data[i:]) {
			if r > 255 {
				return nil, false
			}
			out = append(out, byte(r))
		}
		return out, true
	}
	return data, true
}

func (s *xSelection) close() {
	s.mu.Lock()
	s.closed = true
	for w, t := range s.transfers {
		t.timer.Stop()
		delete(s.transfers, w)
	}
	s.offered = nil
	s.mu.Unlock()
	s.conn.Close()
	<-s.done
}

func (s *xSelection) serve() {
	defer close(s.done)
	for {
		ev, err := s.conn.WaitForEvent()
		if err != nil {
			continue
		}
		if ev == nil {
			return
		}
		s.mu.Lock()
		if !s.closed {
			s.handle(ev)
		}
		s.mu.Unlock()
	}
}

func (s *xSelection) handle(ev xgb.Event) {
	switch e := ev.(type) {
	case x.SelectionClearEvent:
		// A queued clear from an earlier write must not drop a newer snapshot.
		if e.Selection == s.selection {
			if cur, err := x.GetSelectionOwner(s.conn, s.selection).Reply(); err == nil && cur.Owner != s.owner {
				s.offered = nil
			}
		}
	case x.SelectionRequestEvent:
		if e.Owner == s.owner && e.Selection == s.selection {
			s.respond(e)
		}
	case x.SelectionNotifyEvent:
		if e.Requestor == s.requestor && e.Selection == s.selection {
			s.deliver(e)
		}
	case x.PropertyNotifyEvent:
		if e.Window == s.requestor && e.Atom == s.property && e.State == x.PropertyNewValue {
			s.deliver(e)
		}
		if t := s.transfers[e.Window]; t != nil && t.property == e.Atom && e.State == x.PropertyDelete {
			n := min(s.chunk, len(t.data))
			err := s.put(e.Window, t.property, t.target, 8, t.data[:n])
			t.data = t.data[n:]
			if n == 0 || err != nil {
				s.end(e.Window)
			}
		}
	case x.DestroyNotifyEvent:
		if t := s.transfers[e.Window]; t != nil {
			t.timer.Stop()
			delete(s.transfers, e.Window)
		}
	}
}

func (s *xSelection) deliver(e xgb.Event) {
	select {
	case s.incoming <- e:
	default:
	} // Excess or stale notifications cannot stall ownership.
}

func (s *xSelection) put(w x.Window, p, t x.Atom, bits byte, data []byte) error {
	return x.ChangePropertyChecked(s.conn, x.PropModeReplace, w, p, t, bits, uint32(len(data)/(int(bits)/8)), data).Check()
}

func (s *xSelection) respond(e x.SelectionRequestEvent) {
	prop := e.Property
	if prop == 0 {
		prop = e.Target
	}
	reply := x.SelectionNotifyEvent{Requestor: e.Requestor, Target: e.Target, Selection: e.Selection, Time: e.Time}
	if e.Requestor != s.owner && len(s.offered) > 0 && s.send(e.Requestor, prop, e.Target) {
		reply.Property = prop
	}
	_ = x.SendEventChecked(s.conn, false, e.Requestor, 0, string(reply.Bytes())).Check()
}

func (s *xSelection) send(w x.Window, p, t x.Atom) bool {
	if t == s.targets {
		data := make([]byte, 4*(len(s.offered)+1))
		xgb.Put32(data, uint32(s.targets))
		i := 4
		for a := range s.offered {
			xgb.Put32(data[i:], uint32(a))
			i += 4
		}
		return s.put(w, p, x.AtomAtom, 32, data) == nil
	}
	data, ok := s.offered[t]
	if !ok {
		return false
	}
	if len(data) <= s.chunk {
		return s.put(w, p, t, 8, data) == nil
	}
	if len(s.transfers) >= 8 || s.transfers[w] != nil {
		return false
	}
	if err := x.ChangeWindowAttributesChecked(s.conn, w, x.CwEventMask, []uint32{x.EventMaskPropertyChange | x.EventMaskStructureNotify}).Check(); err != nil {
		return false
	}
	transfer := &xTransfer{target: t, property: p, data: data}
	s.transfers[w] = transfer
	transfer.timer = time.AfterFunc(15*time.Second, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.transfers[w] == transfer {
			s.end(w)
		}
	})
	var size [4]byte
	xgb.Put32(size[:], uint32(len(data)))
	if s.put(w, p, s.incr, 32, size[:]) != nil {
		s.end(w)
		return false
	}
	return true
}

func (s *xSelection) end(w x.Window) {
	s.transfers[w].timer.Stop()
	delete(s.transfers, w)
	if w != s.requestor {
		_ = x.ChangeWindowAttributesChecked(s.conn, w, x.CwEventMask, []uint32{0}).Check()
	}
}

// A fresh requestor isolates late replies after timeout, cancellation or a
// rejected format. INCR advances only after we consume and delete each chunk.
func (s *xSelection) receive(ctx context.Context, target x.Atom, budget int) ([]byte, error) {
	w, err := s.window()
	if err != nil {
		return nil, err
	}
	events := make(chan xgb.Event, 8)
	s.mu.Lock()
	s.requestor, s.incoming = w, events
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.requestor, s.incoming = 0, nil
		s.mu.Unlock()
		x.DestroyWindow(s.conn, w)
	}()
	if err = x.ConvertSelectionChecked(s.conn, w, s.selection, target, s.property, x.TimeCurrentTime).Check(); err != nil {
		return nil, err
	}
	var out []byte
	incremental := false
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.done:
			return nil, ErrClosed
		case ev := <-events:
			if !incremental {
				e, ok := ev.(x.SelectionNotifyEvent)
				if !ok || e.Target != target {
					continue
				}
				if e.Property != s.property {
					return nil, ErrFormat
				}
			} else if _, ok := ev.(x.PropertyNotifyEvent); !ok {
				continue
			}
			value, err := x.GetProperty(s.conn, true, w, s.property, x.AtomAny, 0, uint32((budget-len(out))/4+1)).Reply()
			if err != nil {
				return nil, err
			}
			if value.BytesAfter != 0 {
				return nil, errors.New("clipboard: X11 data exceeds budget")
			}
			if !incremental && value.Type == s.incr {
				// Some owners, including xclip, omit the optional size estimate.
				if value.Format != 32 || (len(value.Value) != 0 && (len(value.Value) != 4 || xgb.Get32(value.Value) > uint32(budget))) {
					return nil, ErrFormat
				}
				incremental = true
				continue
			}
			if value.Format != 8 || value.Type != target {
				return nil, ErrFormat
			}
			if len(value.Value) > budget-len(out) {
				return nil, errors.New("clipboard: X11 data exceeds budget")
			}
			out = append(out, value.Value...)
			if !incremental || len(value.Value) == 0 {
				return out, nil
			}
		}
	}
}

func (s *xSelection) read(ctx context.Context, wanted []string) ([]map[string][]byte, error) {
	if len(wanted) == 0 {
		wanted = []string{Text, HTML, Markdown, PNG, URIList}
	}
	ctx, cancel := context.WithTimeout(ctx, selectionTimeout)
	defer cancel()
	item := make(map[string][]byte)
	remaining := MaxBytes
	owner, err := x.GetSelectionOwner(s.conn, s.selection).Reply()
	if err != nil {
		return nil, err
	}
	if owner.Owner == 0 {
		return nil, nil
	}
	seen := make(map[string]bool)
	for _, f := range wanted {
		if seen[f] {
			continue
		}
		seen[f] = true
		for _, t := range s.formats[f] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			data, err := s.receive(ctx, t, remaining)
			if errors.Is(err, ErrFormat) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if t == x.AtomString {
				decoded := make([]byte, 0, len(data))
				for _, c := range data {
					if len(decoded)+utf8.RuneLen(rune(c)) > remaining {
						return nil, errors.New("clipboard: decoded text exceeds budget")
					}
					decoded = utf8.AppendRune(decoded, rune(c))
				}
				data = decoded
			}
			if f == Text && !utf8.Valid(data) {
				continue
			}
			item[f] = data
			remaining -= len(data)
			break
		}
	}
	current, err := x.GetSelectionOwner(s.conn, s.selection).Reply()
	if err != nil {
		return nil, err
	}
	if owner.Owner != current.Owner {
		return nil, errors.New("clipboard: X11 owner changed during read")
	}
	return []map[string][]byte{item}, nil
}
