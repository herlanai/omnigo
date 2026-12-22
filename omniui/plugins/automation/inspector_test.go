package automation

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestInspectorRoutingAndLifetime(t *testing.T) {
	var i Inspector
	makeWindow := func(label string, count *int) *ui.Surface {
		s, err := ui.NewSurface(260, 180, ui.NewTheme(false))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		if err := s.Mount(ui.Column("root",
			ui.Button("add", label, func() { *count++ }),
			ui.Button("locked", label, func() { t.Fatal("disabled pressed") }).Disabled(true),
			ui.Input("readonly", label, ui.NewTextBuffer(label)).ReadOnly(true),
			ui.Input("edit", label, ui.NewTextBuffer("")),
		)); err != nil {
			t.Fatal(err)
		}
		for _, item := range s.Accessibility() {
			one, ok := s.AccessibilityByID(item.ID)
			if !ok || one != item {
				t.Fatalf("lookup mismatch for %s", item.ID)
			}
		}
		return s
	}
	var a, b, rebuilt int
	first := makeWindow("first", &a)
	second := makeWindow("second", &b)
	if _, err := i.Attach("", first, nil); err == nil {
		t.Fatal("empty name")
	}
	detach, err := i.Attach("z", first, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := i.Attach("z", second, nil); err == nil {
		t.Fatal("duplicate name")
	}
	remove, err := i.Attach("a", second, func() error { rebuilt++; return nil })
	if err != nil {
		t.Fatal(err)
	}
	list, err := i.Handle(Request{Method: "windows"})
	if err != nil || !reflect.DeepEqual(list, []string{"a", "z"}) {
		t.Fatal(list, err)
	}
	if _, err := i.Handle(Request{Method: "snapshot"}); err == nil {
		t.Fatal("ambiguous window")
	}
	call := func(params string, wantError bool) any {
		t.Helper()
		result, err := i.Handle(Request{Method: "window", Params: json.RawMessage(params)})
		if (err != nil) != wantError {
			t.Fatalf("%s: got %v", params, err)
		}
		return result
	}
	call(`{"window":"a","method":"action","params":{"action":"press","id":"add"}}`, false)
	call(`{"window":"a","method":"action","params":{"action":"press","id":"locked"}}`, true)
	call(`{"window":"a","method":"action","params":{"action":"value","id":"readonly","value":"oops"}}`, true)
	call(`{"window":"a","method":"action","params":{"action":"value","id":"edit","value":"世界"}}`, false)
	item := call(`{"window":"a","method":"inspect","params":"edit"}`, false).(ui.Accessibility)
	if a != 0 || b != 1 || rebuilt != 2 || item.Value != "世界" {
		t.Fatal(a, b, rebuilt, item)
	}
	call(`{"window":"a","method":"inspect","params":"missing"}`, true)
	remove()
	call(`{"window":"a","method":"snapshot"}`, true)
	if _, err := i.Handle(Request{Method: "snapshot"}); err != nil {
		t.Fatal(err)
	}
	last, err := i.Attach("a", second, nil)
	if err != nil {
		t.Fatal(err)
	}
	remove()
	call(`{"window":"a","method":"snapshot"}`, false)
	last()
	detach()
	if _, err := i.Handle(Request{Method: "snapshot"}); err == nil {
		t.Fatal("no windows")
	}
}

func TestCallCanceledAndOversize(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Call(ctx, "missing", "", "snapshot", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := Call(t.Context(), "missing", "", "text", make([]byte, 1<<20)); err == nil || err.Error() != "automation: request exceeds 1 MiB" {
		t.Fatal(err)
	}
}
