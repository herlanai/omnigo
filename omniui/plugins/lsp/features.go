package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func (c *Client) query(ctx context.Context, d Document, method string, at int, options any, out any) error {
	if !c.current(d) {
		return ErrStale
	}
	params := map[string]any{"textDocument": map[string]string{"uri": d.URI}}
	if method == "formatting" {
		params["options"] = options
	} else {
		p, err := d.Position(at)
		if err != nil {
			return err
		}
		params["position"] = p
		switch method {
		case "references":
			params["context"] = map[string]any{"includeDeclaration": options}
		case "rename":
			params["newName"] = options
		}
	}
	if err := c.call(ctx, "textDocument/"+method, params, out); err != nil {
		return err
	}
	if !c.current(d) {
		return ErrStale
	}
	return nil
}

type textEdit struct {
	Annotation *string `json:"annotationId"`
	Range      *Range  `json:"range"`
	Insert     *Range  `json:"insert"`
	Replace    *Range  `json:"replace"`
	NewText    *string `json:"newText"`
}

func (d Document) edit(t textEdit) (ui.CodeEdit, error) {
	r := t.Range
	if r == nil {
		r = t.Replace
	}
	if r == nil || t.NewText == nil || t.Annotation != nil {
		return ui.CodeEdit{}, ErrRange
	}
	a, z, err := d.offsets(*r)
	return ui.CodeEdit{Start: a, End: z, Text: *t.NewText}, err
}

// Completion exposes the existing OmniGo item type and retains the exact
// source version, replacement range and additional edits (such as imports).
type Completion struct {
	Item   ui.CompletionItem
	edits  []ui.CodeEdit
	source ui.TextSnapshot
	at     int
}

// Apply commits all edits as one undo step. Check the editor's read-only
// setting in the owning UI before invoking this programmatic operation.
func (c Completion) Apply(editor *ui.CodeEditorState) error {
	if c.Item.Disabled || editor == nil || editor.Text == nil || len(c.edits) == 0 {
		return ui.ErrInvalidEdit
	}
	if anchor, at := editor.Text.Selection(); anchor != at || at != c.at || len(editor.Selections()) != 1 {
		return ui.ErrStaleEdit
	}
	return editor.ApplyEdits(c.source, c.edits)
}

type serverItem struct {
	Label            string     `json:"label"`
	Detail           string     `json:"detail"`
	InsertText       string     `json:"insertText"`
	InsertTextFormat int        `json:"insertTextFormat"`
	TextEditText     *string    `json:"textEditText"`
	TextEdit         *textEdit  `json:"textEdit"`
	Additional       []textEdit `json:"additionalTextEdits"`
}

type completionDefaults struct {
	InsertTextFormat int `json:"insertTextFormat"`
	EditRange        *struct {
		Start, End      *Position
		Insert, Replace *Range
	} `json:"editRange"`
}

// A server may send a single replacement or an insert/replace pair. Use the
// replacement span and verify that the insert span is its prefix. Neither
// span can cross lines or omit the position for which completion was asked.
func (d Document) completionEdit(it serverItem, defaults completionDefaults, start, at int) (ui.CodeEdit, error) {
	t := it.TextEdit
	if dr := defaults.EditRange; t == nil && dr != nil {
		t = &textEdit{NewText: it.TextEditText, Insert: dr.Insert, Replace: dr.Replace}
		if t.NewText == nil {
			t.NewText = &it.Label
		}
		if dr.Start != nil || dr.End != nil {
			if dr.Start == nil || dr.End == nil {
				return ui.CodeEdit{}, ErrRange
			}
			t.Range = &Range{Start: *dr.Start, End: *dr.End}
		}
	}
	if t == nil {
		text := it.InsertText
		if text == "" {
			text = it.Label
		}
		return ui.CodeEdit{Start: start, End: at, Text: text}, nil
	}
	if r := t.Range; r != nil {
		if t.Insert != nil || t.Replace != nil || r.Start.Line != r.End.Line {
			return ui.CodeEdit{}, ErrRange
		}
	} else {
		i, r := t.Insert, t.Replace
		if i == nil || r == nil || i.Start != r.Start || i.End.Line != r.End.Line ||
			r.Start.Line != r.End.Line || i.End.Character > r.End.Character {
			return ui.CodeEdit{}, ErrRange
		}
		if _, end, err := d.offsets(*i); err != nil || end < at {
			return ui.CodeEdit{}, ErrRange
		}
	}
	edit, err := d.edit(*t)
	if err != nil || edit.Start > at || edit.End < at {
		return ui.CodeEdit{}, ErrRange
	}
	return edit, nil
}

// Complete accepts both CompletionItem[] and CompletionList. Snippets are
// not advertised. If a server sends one anyway it is disabled, never pasted
// as literal placeholder syntax.
func (c *Client) Complete(ctx context.Context, d Document, at int) ([]Completion, error) {
	var raw json.RawMessage
	if err := c.query(ctx, d, "completion", at, nil, &raw); err != nil {
		return nil, err
	}
	return decodeCompletions(d, at, raw)
}

func decodeCompletions(d Document, at int, raw json.RawMessage) ([]Completion, error) {
	var items []serverItem
	var defaults completionDefaults
	if len(raw) > 0 && raw[0] == '{' {
		var list struct {
			Items    []serverItem       `json:"items"`
			Defaults completionDefaults `json:"itemDefaults"`
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		items, defaults = list.Items, list.Defaults
	} else if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	pos := d.Snapshot.FromRune(at)
	before := d.Snapshot.Slice(d.Snapshot.LineStart(d.Snapshot.LineOf(pos)), pos)
	start := at
	for len(before) > 0 {
		r, n := utf8.DecodeLastRuneInString(before)
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && r != '_' {
			break
		}
		start--
		before = before[:len(before)-n]
	}
	out := make([]Completion, 0, len(items))
	for i, it := range items {
		if it.Label == "" {
			continue
		}
		edit, err := d.completionEdit(it, defaults, start, at)
		if err != nil {
			continue
		}
		format := it.InsertTextFormat
		if format == 0 {
			format = defaults.InsertTextFormat
		}
		item := Completion{Item: ui.CompletionItem{
			ID: fmt.Sprintf("lsp-%d", i), Label: it.Label, Detail: it.Detail,
			InsertText: edit.Text, Disabled: format != 0 && format != 1,
			Range: &ui.CodeSelection{Anchor: edit.Start, Caret: edit.End},
		}, edits: []ui.CodeEdit{edit}, source: d.Snapshot, at: at}
		for _, extra := range it.Additional {
			edit, err = d.edit(extra)
			if err != nil {
				item.Item.Disabled = true
				break
			}
			item.edits = append(item.edits, edit)
		}
		out = append(out, item)
	}
	return out, nil
}

// Hover returns plain or Markdown source for rendering by the application.
// HTML and server commands are never executed.
func (c *Client) Hover(ctx context.Context, d Document, at int) (string, error) {
	var result struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := c.query(ctx, d, "hover", at, nil, &result); err != nil {
		return "", err
	}
	if len(result.Contents) == 0 {
		return "", nil
	}
	items := []json.RawMessage{result.Contents}
	if result.Contents[0] == '[' {
		if err := json.Unmarshal(result.Contents, &items); err != nil {
			return "", err
		}
	}
	var out []string
	for _, item := range items {
		var value string
		if json.Unmarshal(item, &value) != nil {
			var marked struct {
				Value string `json:"value"`
			}
			if err := json.Unmarshal(item, &marked); err != nil {
				return "", err
			}
			value = marked.Value
		}
		out = append(out, value)
	}
	return strings.Join(out, "\n\n"), nil
}

type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

// Definition returns locations only. The application decides which URIs
// are allowed to be opened and how to obtain their contents.
func (c *Client) Definition(ctx context.Context, d Document, at int) ([]Location, error) {
	var raw json.RawMessage
	if err := c.query(ctx, d, "definition", at, nil, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if raw[0] != '[' {
		raw = append(append([]byte{'['}, raw...), ']')
	}
	var items []struct {
		Location
		TargetURI string `json:"targetUri"`
		Target    Range  `json:"targetSelectionRange"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	out := make([]Location, 0, len(items))
	for _, it := range items {
		if it.TargetURI != "" {
			it.Location = Location{it.TargetURI, it.Target}
		}
		if it.URI != "" {
			out = append(out, it.Location)
		}
	}
	return out, nil
}

// Format returns edits for editor.ApplyEdits(d.Snapshot, edits).
func (c *Client) Format(ctx context.Context, d Document, tabSize int, spaces bool) ([]ui.CodeEdit, error) {
	if tabSize <= 0 {
		return nil, ErrRange
	}
	var list []textEdit
	if err := c.query(ctx, d, "formatting", 0, map[string]any{"tabSize": tabSize, "insertSpaces": spaces}, &list); err != nil {
		return nil, err
	}
	return d.edits(list)
}

func (d Document) edits(list []textEdit) ([]ui.CodeEdit, error) {
	out := make([]ui.CodeEdit, len(list))
	for i, e := range list {
		var err error
		out[i], err = d.edit(e)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// References returns locations without opening any files.
func (c *Client) References(ctx context.Context, d Document, at int, includeDeclaration bool) ([]Location, error) {
	var out []Location
	if err := c.query(ctx, d, "references", at, includeDeclaration, &out); err != nil {
		return nil, err
	}
	return out, nil
}

var ErrWorkspace = errors.New("lsp: rename requires workspace operations")

// Rename returns the complete edit list for a rename confined to this
// document. Cross-file edits and resource operations are rejected as a
// unit. No files are read or written by the client.
func (c *Client) Rename(ctx context.Context, d Document, at int, name string) ([]ui.CodeEdit, error) {
	plan, err := c.RenameWorkspace(ctx, d, at, name)
	if err != nil || len(plan.files) == 0 {
		return nil, err
	}
	return plan.files[0].Edits, nil
}

// BindCompletions connects a response to BaseUI's CompletionMenu and
// CompletionPopup. Call once per response on the UI goroutine. Results
// for an old buffer, selection or IME composition are discarded.
func BindCompletions(state *ui.CompletionState, editor *ui.CodeEditorState, list []Completion) []ui.CompletionItem {
	if state == nil {
		return nil
	}
	*state = ui.CompletionState{}
	if editor == nil || editor.Text == nil || len(list) == 0 {
		return nil
	}
	source := editor.Text.Snapshot()
	a, c := editor.Text.Selection()
	if a != c || len(editor.Selections()) != 1 || editor.Text.Composition() != "" {
		return nil
	}
	byID := make(map[string]Completion, len(list))
	items := make([]ui.CompletionItem, 0, len(list))
	for _, item := range list {
		if !item.source.Same(source) || item.at != c || item.Item.ID == "" {
			continue
		}
		if _, exists := byID[item.Item.ID]; exists {
			continue
		}
		items = append(items, item.Item)
		byID[item.Item.ID] = item
	}
	if len(items) == 0 {
		return nil
	}
	buffer := editor.Text
	state.BeginProvider(buffer, source, func(item ui.CompletionItem) bool {
		completion, ok := byID[item.ID]
		if !ok || item != completion.Item || len(completion.edits) == 0 || item.Range == nil {
			return false
		}
		main := completion.edits[0]
		return item.Range.Anchor == main.Start && item.Range.Caret == main.End &&
			editor.Text == buffer && completion.Apply(editor) == nil
	})
	return items
}
