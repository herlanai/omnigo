package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Position uses zero-based lines and UTF-16 code units.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Document is an immutable version handle. Pass the snapshot from the UI
// thread, then open, synchronize and query on workers.
type Document struct {
	URI      string          `json:"uri"`
	Version  int             `json:"version"`
	Snapshot ui.TextSnapshot `json:"-"`
}

func (d Document) lineEnd(i int) int {
	end := d.Snapshot.LineEnd(i)
	if end > 0 && d.Snapshot.ByteAt(end-1) == '\r' && d.Snapshot.ByteAt(end) == '\n' {
		end--
	}
	return end
}

// Position converts a rune offset, rejecting a position inside CRLF.
func (d Document) Position(at int) (Position, error) {
	s := d.Snapshot
	if at < 0 || at > s.Summary().Runes {
		return Position{}, ErrRange
	}
	offset := s.FromRune(at)
	line := s.LineOf(offset)
	if offset > d.lineEnd(line) {
		return Position{}, ErrRange
	}
	return Position{line, s.UTF16(offset) - s.UTF16(s.LineStart(line))}, nil
}

// Offset converts to runes. Out-of-line positions and split surrogates
// are rejected so malformed server edits cannot target an adjacent line.
func (d Document) Offset(p Position) (int, error) {
	s := d.Snapshot
	if p.Line < 0 || p.Line >= s.LineCount() || p.Character < 0 {
		return 0, ErrRange
	}
	first := s.UTF16(s.LineStart(p.Line))
	if p.Character > s.UTF16(d.lineEnd(p.Line))-first {
		return 0, ErrRange
	}
	at := s.FromUTF16(first + p.Character)
	if s.UTF16(at) != first+p.Character {
		return 0, ErrRange
	}
	return s.RuneOffset(at), nil
}

func (d Document) offsets(r Range) (int, int, error) {
	a, err := d.Offset(r.Start)
	if err != nil {
		return 0, 0, err
	}
	z, err := d.Offset(r.End)
	if err != nil || a > z {
		return 0, 0, ErrRange
	}
	return a, z, nil
}

func (c *Client) matches(d Document) bool {
	current, ok := c.documents[d.URI]
	return ok && current.Version == d.Version && current.Snapshot.Same(d.Snapshot)
}
func (c *Client) current(d Document) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.matches(d)
}

var ErrSync = errors.New("lsp: document sync is unavailable or busy")

// Queue document notifications while committing the version. No blocking
// transport calls under the mutex. Queue saturation leaves the old version
// valid for a later retry.
func (c *Client) documentEvent(ctx context.Context, method string, params any, prev, next Document) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	data, err := encode(packet{Method: method, Params: raw})
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := c.Err(); err != nil {
		return err
	}
	if prev.URI != "" {
		if !c.matches(prev) {
			return ErrStale
		}
	} else if _, ok := c.documents[next.URI]; ok {
		return ErrStale
	}
	select {
	case c.out <- outgoing{data: data}:
	default:
		return ErrSync
	}
	if next.URI != "" {
		c.documents[next.URI] = next
	} else {
		delete(c.documents, prev.URI)
	}
	delete(c.diagnostics, prev.URI)
	return nil
}

func (c *Client) nextVersion() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.version++
	return c.version
}

func (c *Client) OpenDocument(ctx context.Context, uri, language string, text ui.TextSnapshot) (Document, error) {
	if uri == "" || !utf8.ValidString(uri) || language == "" {
		return Document{}, ErrProtocol
	}
	if text.Len() > maxMessage {
		return Document{}, ErrLimit
	}
	d := Document{uri, c.nextVersion(), text}
	params := map[string]any{"textDocument": map[string]any{"uri": uri, "languageId": language, "version": d.Version, "text": text.String()}}
	if err := c.documentEvent(ctx, "textDocument/didOpen", params, Document{}, d); err != nil {
		return Document{}, err
	}
	return d, nil
}

func (c *Client) ChangeDocument(ctx context.Context, d Document, text ui.TextSnapshot) (Document, error) {
	if !c.current(d) {
		return Document{}, ErrStale
	}
	if d.Snapshot.Same(text) {
		return d, nil
	}
	if c.syncKind != 1 && c.syncKind != 2 {
		return Document{}, ErrSync
	}
	if text.Len() > maxMessage {
		return Document{}, ErrLimit
	}
	next := Document{d.URI, c.nextVersion(), text}
	change := map[string]any{"text": text.String()}
	if c.syncKind == 2 {
		end, err := d.Position(d.Snapshot.Summary().Runes)
		if err != nil {
			return Document{}, err
		}
		change["range"] = Range{End: end}
	}
	params := map[string]any{"textDocument": next, "contentChanges": []any{change}}
	if err := c.documentEvent(ctx, "textDocument/didChange", params, d, next); err != nil {
		return Document{}, err
	}
	return next, nil
}

// Change captures immutable data only. The buffer itself stays on the UI.
type Change struct {
	previous Document
	snapshot ui.TextSnapshot
	edit     ui.CodeEdit
	direct   bool
}

func (d Document) Capture(b *ui.TextBuffer) Change {
	edit, direct := b.LastCodeEdit(d.Snapshot)
	return Change{d, b.Snapshot(), edit, direct}
}

// Sync sends one incremental replacement if possible. Undo, parallel edits
// and missed versions fall back to a full refresh with the same snapshot.
func (c *Client) Sync(ctx context.Context, change Change) (Document, error) {
	d, s, edit := change.previous, change.snapshot, change.edit
	if !c.current(d) {
		return Document{}, ErrStale
	}
	if !change.direct || c.syncKind != 2 {
		return c.ChangeDocument(ctx, d, s)
	}
	a, err := d.Position(edit.Start)
	if err != nil {
		return c.ChangeDocument(ctx, d, s)
	}
	z, err := d.Position(edit.End)
	if err != nil {
		return c.ChangeDocument(ctx, d, s)
	}
	next := Document{d.URI, c.nextVersion(), s}
	params := map[string]any{"textDocument": next, "contentChanges": []any{map[string]any{"range": Range{a, z}, "text": edit.Text}}}
	if err := c.documentEvent(ctx, "textDocument/didChange", params, d, next); err != nil {
		return Document{}, err
	}
	return next, nil
}

func (c *Client) CloseDocument(ctx context.Context, d Document) error {
	if d.URI == "" {
		return ErrStale
	}
	return c.documentEvent(ctx, "textDocument/didClose", map[string]any{"textDocument": map[string]string{"uri": d.URI}}, d, Document{})
}

type diagnostic struct {
	Range    Range  `json:"range"`
	Severity int    `json:"severity"`
	Message  string `json:"message"`
}

func (c *Client) publish(raw json.RawMessage) {
	var update struct {
		URI         string       `json:"uri"`
		Version     *int         `json:"version"`
		Diagnostics []diagnostic `json:"diagnostics"`
	}
	if json.Unmarshal(raw, &update) != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.documents[update.URI]
	if !ok || update.Version != nil && *update.Version != d.Version {
		return
	}
	c.diagnostics[d.URI] = update.Diagnostics
	select {
	case c.updates <- struct{}{}:
	default:
	}
}

// Updates coalesces diagnostic notifications. Inspect all open documents
// after a signal. Use Done to detect termination.
func (c *Client) Updates() <-chan struct{} { return c.updates }

func (c *Client) Diagnostics(d Document) ([]ui.CodeDiagnostic, error) {
	c.mu.Lock()
	if !c.matches(d) {
		c.mu.Unlock()
		return nil, ErrStale
	}
	list := c.diagnostics[d.URI]
	c.mu.Unlock()
	result := make([]ui.CodeDiagnostic, 0, len(list))
	for _, item := range list {
		a, z, err := d.offsets(item.Range)
		if err != nil {
			continue
		}
		result = append(result, ui.CodeDiagnostic{Start: a, End: z, Severity: item.Severity, Message: item.Message})
	}
	return result, nil
}
