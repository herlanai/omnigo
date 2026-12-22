package lsp

import (
	"context"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClangd(t *testing.T) {
	path := os.Getenv("OMNIGO_TEST_CLANGD")
	if path == "" {
		t.Skip("set OMNIGO_TEST_CLANGD to the absolute clangd path")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	root := url.URL{Scheme: "file", Path: filepath.ToSlash(t.TempDir())}
	c, err := Start(ctx, root.String(), path, "--background-index=false", "--clang-tidy=false", "--log=error")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	source := "int twice(int arg){return arg*2;}\nint main(){return twice(1);}\n"
	b := ui.NewTextBuffer(source)
	d, err := c.OpenDocument(ctx, root.String()+"/demo.cpp", "cpp", b.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	at := strings.LastIndex(source, "twice") + 2
	hover, err := c.Hover(ctx, d, at)
	if err != nil || !strings.Contains(hover, "twice") {
		t.Fatal("hover", err, hover)
	}
	positions, err := c.Definition(ctx, d, at)
	if err != nil || len(positions) == 0 || positions[0].Range.Start.Line != 0 {
		t.Fatal("definitions", err, positions)
	}
	refs, err := c.References(ctx, d, at, true)
	if err != nil || len(refs) < 2 {
		t.Fatal("references", err, refs)
	}
	rename, err := c.Rename(ctx, d, at, "doubled")
	if err != nil || len(rename) != 2 {
		t.Fatal("rename", err, rename)
	}
	editor := &ui.CodeEditorState{Text: b}
	if err := editor.ApplyEdits(d.Snapshot, rename); err != nil || strings.Count(b.String(), "doubled") != 2 || !b.Undo() {
		t.Fatal("rename transaction", err, b.String())
	}
	edits, err := c.Format(ctx, d, 2, true)
	if err != nil || len(edits) == 0 {
		t.Fatal("format", err, edits)
	}
	b.ReplaceRange(at, at+3, "")
	b.Select(at, at)
	d, err = c.Sync(ctx, d.Capture(b))
	if err != nil {
		t.Fatal(err)
	}
	items, err := c.Complete(ctx, d, at)
	if err != nil || len(items) == 0 {
		t.Fatal("completion", err, len(items))
	}
	found := false
	var popup ui.CompletionState
	for _, item := range BindCompletions(&popup, editor, items) {
		if strings.Contains(item.Label, "twice") && !item.Disabled {
			if !popup.Apply(b, item) {
				t.Fatal("completion")
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing completion: %v", items[0].Item)
	}
	b.Set("int demo() { return missing_symbol; }")
	d, err = c.Sync(ctx, d.Capture(b))
	if err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case <-c.Updates():
			diagnostics, err := c.Diagnostics(d)
			if err != nil {
				t.Fatal(err)
			}
			if len(diagnostics) == 0 {
				continue
			}
			if !strings.Contains(diagnostics[0].Message, "missing_symbol") {
				continue
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		break
	}
	if err := c.CloseDocument(ctx, d); err != nil {
		t.Fatal(err)
	}
	if err := c.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}
func TestClangdWorkspaceRename(t *testing.T) {
	if os.Getenv("OMNIGO_TEST_CLANGD") == "" {
		t.Skip("set OMNIGO_TEST_CLANGD to the absolute clangd path")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := url.URL{Scheme: "file", Path: filepath.ToSlash(dir)}
	h, cpp := "inline int twice(int x){return x*2;}\n", "#include \"util.h\"\nint main(){return twice(1);}\n"
	for name, data := range map[string]string{"util.h": h, "main.cpp": cpp} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Start(ctx, root.String(), os.Getenv("OMNIGO_TEST_CLANGD"), "--background-index=false", "--clang-tidy=false", "--log=error")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	a, b := ui.NewTextBuffer(h), ui.NewTextBuffer(cpp)
	d1, err := c.OpenDocument(ctx, root.String()+"/util.h", "cpp", a.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	d2, err := c.OpenDocument(ctx, root.String()+"/main.cpp", "cpp", b.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []Document{d1, d2} {
		v, err := c.Hover(ctx, d, strings.Index(d.Snapshot.String(), "twice"))
		if err != nil || !strings.Contains(v, "twice") {
			t.Fatal(v, err)
		}
	}
	plan, err := c.RenameWorkspace(ctx, d2, strings.Index(cpp, "twice"), "doubled", d1)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes()) != 2 {
		t.Fatal("count", len(plan.Changes()))
	}
	if err := plan.Apply(map[string]*ui.CodeEditorState{d1.URI: {Text: a}, d2.URI: {Text: b}}); err != nil {
		t.Fatal(err)
	}
	if a.String() != strings.Replace(h, "twice", "doubled", 1) || b.String() != strings.Replace(cpp, "twice", "doubled", 1) {
		t.Fatal("rename")
	}
	if !a.Undo() || !b.Undo() {
		t.Fatal("undo")
	}
	data, err := os.ReadFile(filepath.Join(dir, "util.h"))
	if err != nil || string(data) != h {
		t.Fatal("unexpected disk mutation", err)
	}
}
