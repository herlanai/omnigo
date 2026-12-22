package lsp

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// FileEdit uses rune offsets relative to Document.Snapshot.
type FileEdit struct {
	Document Document
	Edits    []ui.CodeEdit
}

// WorkspaceEdit is an immutable rename response for explicitly supplied open
// documents. It confers no filesystem access and cannot execute commands.
type WorkspaceEdit struct {
	client *Client
	source Document
	files  []FileEdit
}

// Changes returns a copy for application review, ordered by URI.
func (w WorkspaceEdit) Changes() []FileEdit {
	out := slices.Clone(w.files)
	for i := range out {
		out[i].Edits = slices.Clone(out[i].Edits)
	}
	return out
}

func (w WorkspaceEdit) current() bool {
	if w.client == nil {
		return false
	}
	c := w.client
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.matches(w.source) {
		return false
	}
	for _, f := range w.files {
		if !c.matches(f.Document) {
			return false
		}
	}
	return true
}

// Apply runs on the UI goroutine. Supply only currently writable editors.
// A missing editor, version mismatch or invalid edit rejects the whole plan.
// Keep document synchronization serialized until this call returns, then
// synchronize every changed document on a worker.
func (w WorkspaceEdit) Apply(writable map[string]*ui.CodeEditorState) error {
	if !w.current() {
		return ErrStale
	}
	src := writable[w.source.URI]
	if src == nil || src.Text == nil {
		return ErrWorkspace
	}
	if !src.Text.Snapshot().Same(w.source.Snapshot) {
		return ui.ErrStaleEdit
	}
	batch := make([]ui.DocumentEdits, 0, len(w.files))
	for _, file := range w.files {
		e := writable[file.Document.URI]
		if e == nil || e.Text == nil {
			return ErrWorkspace
		}
		batch = append(batch, ui.DocumentEdits{Editor: e, Expected: file.Document.Snapshot, Edits: file.Edits})
	}
	return ui.ApplyDocumentEdits(batch)
}

type workspaceResponse struct {
	Changes         map[string][]textEdit `json:"changes"`
	DocumentChanges []struct {
		Kind     string `json:"kind"`
		Document struct {
			URI     string `json:"uri"`
			Version *int   `json:"version"`
		} `json:"textDocument"`
		Edits []textEdit `json:"edits"`
	} `json:"documentChanges"`
}

// RenameWorkspace requests a rename within source and the listed additional
// documents. Unlisted URIs and create, rename or delete operations fail closed.
func (c *Client) RenameWorkspace(ctx context.Context, source Document, at int, name string, additional ...Document) (WorkspaceEdit, error) {
	if name == "" || !utf8.ValidString(name) {
		return WorkspaceEdit{}, ErrRange
	}
	allowed := map[string]Document{source.URI: source}
	for _, d := range additional {
		if _, ok := allowed[d.URI]; ok {
			return WorkspaceEdit{}, ErrWorkspace
		}
		if !c.current(d) {
			return WorkspaceEdit{}, ErrStale
		}
		allowed[d.URI] = d
	}
	var out workspaceResponse
	if err := c.query(ctx, source, "rename", at, name, &out); err != nil {
		return WorkspaceEdit{}, err
	}
	return c.renamePlan(source, allowed, out)
}

func (c *Client) renamePlan(source Document, allowed map[string]Document, out workspaceResponse) (WorkspaceEdit, error) {
	if len(out.DocumentChanges) != 0 && len(out.Changes) != 0 {
		return WorkspaceEdit{}, ErrWorkspace
	}
	w := WorkspaceEdit{client: c, source: source}
	seen := make(map[string]bool)
	add := func(uri string, version *int, edits []textEdit) error {
		d, ok := allowed[uri]
		if !ok || seen[uri] {
			return ErrWorkspace
		}
		if version != nil && *version != d.Version {
			return ErrStale
		}
		seen[uri] = true
		for _, e := range edits {
			if e.Annotation != nil || e.Replace != nil {
				return ErrWorkspace
			}
		}
		list, err := d.edits(edits)
		if err != nil {
			return err
		}
		w.files = append(w.files, FileEdit{d, list})
		return nil
	}
	for uri, edits := range out.Changes {
		if err := add(uri, nil, edits); err != nil {
			return WorkspaceEdit{}, err
		}
	}
	for _, change := range out.DocumentChanges {
		if change.Kind != "" {
			return WorkspaceEdit{}, ErrWorkspace
		}
		if err := add(change.Document.URI, change.Document.Version, change.Edits); err != nil {
			return WorkspaceEdit{}, err
		}
	}
	slices.SortFunc(w.files, func(a, b FileEdit) int { return strings.Compare(a.Document.URI, b.Document.URI) })
	if !w.current() {
		return WorkspaceEdit{}, ErrStale
	}
	return w, nil
}
