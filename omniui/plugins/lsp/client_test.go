package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestUTF16Coordinates(t *testing.T) {
	d := Document{Snapshot: ui.NewTextBuffer("a😀b\r\n阿拉伯\n").Snapshot()}
	for _, row := range []struct {
		r int
		p Position
	}{{0, Position{}}, {2, Position{0, 3}}, {3, Position{0, 4}}, {5, Position{1, 0}}, {8, Position{1, 3}}, {9, Position{2, 0}}} {
		pos, err := d.Position(row.r)
		got, e := d.Offset(row.p)
		if pos != row.p || got != row.r || err != nil || e != nil {
			t.Fatal(row, pos, got, err, e)
		}
	}
	for _, p := range []Position{{0, 2}, {0, 5}, {-1, 0}, {2, 1}, {0, -1}, {1, 4}} {
		if _, err := d.Offset(p); !errors.Is(err, ErrRange) {
			t.Fatal(p)
		}
	}
	if _, err := d.Position(4); !errors.Is(err, ErrRange) {
		t.Fatal("CRLF")
	}
}

func TestInvalidFrame(t *testing.T) {
	for _, input := range []string{"Content-Length: 1\r\nContent-Length: 1\r\n\r\nx", "Content-Length: 999999999\r\n\r\n", "Content-Length: 2\r\n\r\n{}", "\r\n", "Content-Length: 17\r\n\r\na"} {
		if _, err := readPacket(bufio.NewReader(strings.NewReader(input))); err == nil {
			t.Fatal(input)
		}
	}
}

func TestClientRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, server := net.Pipe()
	defer server.Close()
	seen := make(chan packet, 32)
	eof := make(chan struct{})
	go func() {
		defer close(eof)
		defer server.Close()
		r := bufio.NewReader(server)
		send := func(p packet) {
			data, err := encode(p)
			if err != nil {
				t.Error(err)
				return
			}
			for len(data) > 0 {
				n, err := server.Write(data[:min(len(data), 7)])
				if err != nil {
					return
				}
				data = data[n:]
			}
		}
		for {
			p, err := readPacket(r)
			if err != nil {
				return
			}
			seen <- p
			switch p.Method {
			case "initialize":
				send(packet{ID: p.ID, Result: json.RawMessage(`{"capabilities":{"textDocumentSync":{"change":2}}}`)})
			case "textDocument/completion":
				send(packet{ID: p.ID, Result: json.RawMessage(`{"items":[{"label":"补全","textEdit":{"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":2}},"newText":"word"},"additionalTextEdits":[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"import\n"}]},{"label":"disabled","insertTextFormat":2}]}`)})
			case "textDocument/didChange":
				for _, v := range []string{"2", "1"} {
					send(packet{Method: "textDocument/publishDiagnostics", Params: json.RawMessage(`{"uri":"file:///x","version":` + v + `,"diagnostics":[{"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":2}},"message":"v` + v + `","severity":1}]}`)})
				}
			case "shutdown":
				send(packet{ID: p.ID, Result: json.RawMessage("null")})
			case "exit":
				return
			}
		}
	}()
	c, err := Connect(ctx, client, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	await := func(method string) packet {
		t.Helper()
		for {
			select {
			case p := <-seen:
				if p.Method == method {
					return p
				}
			case <-ctx.Done():
				t.Fatal("missing message", method)
			}
		}
	}
	b := ui.NewTextBuffer("😀\nwo")
	d, err := c.OpenDocument(ctx, "file:///x", "go", b.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	b.ReplaceRange(0, 1, "中")
	next, err := c.Sync(ctx, d.Capture(b))
	if err != nil {
		t.Fatal(err)
	}
	p := await("textDocument/didChange")
	if !strings.Contains(string(p.Params), `"character":2`) || !strings.Contains(string(p.Params), `"text":"中"`) {
		t.Fatal(string(p.Params))
	}
	if _, err := c.ChangeDocument(ctx, d, b.Snapshot()); err != ErrStale {
		t.Fatal(err)
	}
	select {
	case <-c.Updates():
	case <-ctx.Done():
		t.Fatal("missing diagnostics")
	}
	b.Select(4, 4)
	items, err := c.Complete(ctx, next, 4)
	if err != nil || len(items) != 2 || !items[1].Item.Disabled {
		t.Fatal(items, err)
	}
	got, err := c.Diagnostics(next)
	if err != nil || len(got) != 1 || got[0].Message != "v2" || got[0].Start != 2 {
		t.Fatal(got, err)
	}
	editor := &ui.CodeEditorState{Text: b}
	if err := items[0].Apply(editor); err != nil || b.String() != "import\n中\nword" {
		t.Fatal(err, b.String())
	}
	if err := items[0].Apply(editor); err != ui.ErrStaleEdit || !b.Undo() || b.String() != "中\nwo" {
		t.Fatal(err)
	}
	child, stop := context.WithCancel(ctx)
	result := make(chan error, 1)
	go func() { _, err := c.Hover(child, next, 1); result <- err }()
	requested := await("textDocument/hover")
	stop()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if p := await("$/cancelRequest"); !strings.Contains(string(p.Params), string(requested.ID)) {
		t.Fatal(p)
	}
	if err := c.CloseDocument(ctx, next); err != nil {
		t.Fatal(err)
	}
	if err := c.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	<-eof
}
func TestCloseUnblocksInitialization(t *testing.T) {
	local, remote := net.Pipe()
	defer remote.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := Connect(ctx, local, ""); done <- err }()
	one := make([]byte, 1)
	if _, err := io.ReadFull(remote, one); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
