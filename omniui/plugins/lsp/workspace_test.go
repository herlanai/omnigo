package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestWorkspaceRename(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, peer := net.Pipe()
	defer peer.Close()
	go func() {
		defer peer.Close()
		reader := bufio.NewReader(peer)
		for {
			p, err := readPacket(reader)
			if err != nil {
				return
			}
			var result string
			switch p.Method {
			case "initialize":
				result = `{"capabilities":{"textDocumentSync":1}}`
			case "textDocument/rename":
				result = `{"documentChanges":[
					{"textDocument":{"uri":"file:///b","version":2},"edits":[{"range":{"start":{"line":0,"character":2},"end":{"line":0,"character":5}},"newText":"next"}]},
					{"textDocument":{"uri":"file:///a","version":1},"edits":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":3}},"newText":"next"}]}]}`
			default:
				continue
			}
			data, err := encode(packet{ID: p.ID, Result: json.RawMessage(result)})
			if err != nil {
				return
			}
			if _, err = peer.Write(data); err != nil {
				return
			}
		}
	}()
	c, err := Connect(ctx, conn, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	a, b := ui.NewTextBuffer("old"), ui.NewTextBuffer("😀old")
	d1, err := c.OpenDocument(ctx, "file:///a", "go", a.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	d2, err := c.OpenDocument(ctx, "file:///b", "go", b.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Rename(ctx, d1, 0, "next"); !errors.Is(err, ErrWorkspace) {
		t.Fatalf("single document %v", err)
	}
	plan, err := c.RenameWorkspace(ctx, d1, 0, "next", d2)
	if err != nil {
		t.Fatal(err)
	}
	preview := plan.Changes()
	if len(preview) != 2 || preview[0].Document.URI != d1.URI || preview[1].Edits[0].Start != 1 {
		t.Fatal(preview)
	}
	preview[0].Edits[0].Text = "do not commit this"
	editors := map[string]*ui.CodeEditorState{d1.URI: {Text: a}}
	if err := plan.Apply(editors); !errors.Is(err, ErrWorkspace) {
		t.Fatal("missing", err)
	}
	editors[d2.URI] = &ui.CodeEditorState{Text: b}
	b.Limit = 4
	if err := plan.Apply(editors); !errors.Is(err, ui.ErrEditLimit) {
		t.Fatal("limit", err)
	}
	b.Limit = 0
	b.SetComposition("ni")
	if err := plan.Apply(editors); !errors.Is(err, ui.ErrMarkedText) {
		t.Fatal("composition", err)
	}
	b.CancelComposition()
	b.ReplaceRange(1, 2, "x")
	if err := plan.Apply(editors); !errors.Is(err, ui.ErrStaleEdit) {
		t.Fatal("stale", err)
	}
	if !b.Undo() || a.Undo() || a.String() != "old" {
		t.Fatal("partial change")
	}
	notified := 0
	observe := func(string) {
		notified++
		if a.String() != "next" || b.String() != "😀next" {
			t.Fatal("partial notification")
		}
	}
	a.OnChange, b.OnChange = observe, observe
	if err := plan.Apply(editors); err != nil || notified != 2 {
		t.Fatal("apply", err, notified)
	}
	a.OnChange, b.OnChange = nil, nil
	if !a.Undo() || !b.Undo() || a.String() != "old" || b.String() != "😀old" {
		t.Fatal("undo")
	}
	if err := c.CloseDocument(ctx, d2); err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(editors); !errors.Is(err, ErrStale) {
		t.Fatal("closed target", err)
	}
}

func TestRenameInvalidWorkspace(t *testing.T) {
	d := Document{"file:///a", 1, ui.NewTextBuffer("abc").Snapshot()}
	c := &Client{documents: map[string]Document{d.URI: d}}
	for _, test := range []struct {
		raw  string
		want error
	}{
		{`{"changes":{"file:///a":[]}}`, nil},
		{`{"documentChanges":[{"kind":"delete","uri":"file:///a"}]}`, ErrWorkspace},
		{`{"documentChanges":[{"textDocument":{"uri":"file:///a","version":2},"edits":[]}]}`, ErrStale},
		{`{"changes":{"file:///a":[]},"documentChanges":[{"textDocument":{"uri":"file:///a"},"edits":[]}]}`, ErrWorkspace},
		{`{"changes":{"file:///a":[{"range":{"start":{},"end":{"character":1}}}]}}`, ErrRange},
		{`{"changes":{"file:///a":[{"annotationId":"confirm","range":{},"newText":"a"}]}}`, ErrWorkspace},
	} {
		var response workspaceResponse
		if err := json.Unmarshal([]byte(test.raw), &response); err != nil {
			t.Fatal(err)
		}
		if _, err := c.renamePlan(d, c.documents, response); !errors.Is(err, test.want) {
			t.Fatal(test.raw, err)
		}
	}
}
