package baseui

import (
	"bytes"
	"math"
	"testing"

	"github.com/herlanai/omnigo/omniui/state"
)

func TestBindingFlushMatchesRebuild(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, _ := NewSurface(320, 200, NewTheme(dark))
		defer s.Close()
		plain, _ := NewSurface(320, 200, NewTheme(dark))
		defer plain.Close()
		text := state.New(nil, "first")
		progress := state.New(nil, 0.0)
		calls := 0
		unrelated := state.New(nil, "untouched")
		title := state.Memo(func() string { calls++; return unrelated.Get() }, unrelated)
		build := func(bound bool) *Element {
			label := Text("name", text.Get()).Grow(1)
			status := Badge("status", title.Get()).Width(120).Label("Status")
			gauge := Progress("p", "Progress", progress.Get())
			if bound {
				label.BindText(text)
				status.BindText(title)
				gauge.BindValue(progress)
			}
			return Column("root", Row("row", label, Button("button", "Action", nil)), status, gauge)
		}
		wakes := 0
		s.SetBindingInvalidator(func() { wakes++ })
		if err := s.Mount(build(true)); err != nil {
			t.Fatal(err)
		}
		for i, v := range []string{"long text 12345", "line one\nnext", "中文", ""} {
			text.Set("transient")
			text.Set(v)
			progress.Set(float64(i) / 3)
			if wakes != i+1 || !s.BindingsPending() {
				t.Fatal("not coalesced", wakes)
			}
			s.TakeDirty()
			if err := s.FlushBindings(); err != nil || s.BindingsPending() || !s.TakeDirty() {
				t.Fatal(err)
			}
			if err := plain.Mount(build(false)); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"root", "row", "name", "button", "status", "p"} {
				a, _ := s.Bounds(id)
				b, _ := plain.Bounds(id)
				if a != b {
					t.Fatal(id, a, b)
				}
			}
			a, err := s.Render()
			if err != nil {
				t.Fatal(err)
			}
			b, err := plain.Render()
			if err != nil || !bytes.Equal(a.Pix, b.Pix) {
				t.Fatal("frame differs", v, err)
			}
			if calls != 1 {
				t.Fatal("unrelated memo executed", calls)
			}
		}
		unrelated.Set("new")
		if err := s.FlushBindings(); err != nil || s.entries[s.index["status"]].element.label != "Status" {
			t.Fatal("label lost", err)
		}
	}
}

func TestBindingLifecycleAndAtomicity(t *testing.T) {
	s, _ := NewSurface(300, 210, NewTheme(false))
	defer s.Close()
	a, b := state.New(nil, "A"), state.New(nil, "B")
	progress := state.New(nil, 0.0)
	buf := NewTextBuffer("")
	disabled := state.New(nil, false)
	builder := Text("t", "").BindText(a).Width(120)
	root := Column("root", builder, Progress("p", "Progress", 0).BindValue(progress), Input("i", "Edit", buf)).BindDisabled(disabled)
	if err := s.Mount(root); err != nil {
		t.Fatal(err)
	}
	builder.BindText(b)
	if err := s.Mount(Column("bad", builder, Text("t", "duplicate"))); err == nil {
		t.Fatal("duplicate accepted")
	}
	b.Set("new B")
	if s.BindingsPending() {
		t.Fatal("rejected or caller-owned tree attached")
	}
	if !s.Focus("i") {
		t.Fatal("focus")
	}
	s.SetComposition("拼")
	a.Set("next")
	progress.Set(math.NaN())
	if err := s.FlushBindings(); err == nil || s.entries[s.index["t"]].element.text != "A" {
		t.Fatal("partial commit")
	}
	progress.Set(.75)
	if err := s.FlushBindings(); err != nil || s.entries[s.index["t"]].element.text != "next" || s.Focused() != "i" || buf.Composition() != "拼" {
		t.Fatal("binding retry or IME", err)
	}
	disabled.Set(true)
	if err := s.FlushBindings(); err != nil || s.Focus("i") || buf.Composition() != "" {
		t.Fatal("disabled ancestor or IME", err)
	}
	if err := s.Mount(builder); err != nil {
		t.Fatal(err)
	}
	a.Set("removed")
	if s.BindingsPending() {
		t.Fatal("old source attached")
	}
	wakes := 0
	s.SetBindingInvalidator(func() { wakes++ })
	b.Set("before close")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	b.Set("after close")
	if wakes != 1 || s.BindingsPending() || s.FlushBindings() == nil {
		t.Fatal("closed surface attached")
	}
}

func TestBindingRetryAndTypeValidation(t *testing.T) {
	s, _ := NewSurface(300, 210, NewTheme(false))
	defer s.Close()
	n := state.New(nil, 0)
	memo := state.Memo(func() string {
		if n.Get() == 1 {
			panic("invalid")
		}
		return "ok"
	}, n)
	if err := s.Mount(Column("root").BindText(memo)); err == nil {
		t.Fatal("incompatible BindText")
	}
	if err := s.Mount(Text("t", "").BindValue(state.New(nil, 0.0))); err == nil {
		t.Fatal("incompatible BindValue")
	}
	if err := s.Mount(Text("t", "").BindText(memo)); err != nil {
		t.Fatal(err)
	}
	s.TakeDirty()
	n.Set(1)
	if err := s.FlushBindings(); err == nil || !s.BindingsPending() {
		t.Fatal("memo panic ignored")
	}
	n.Set(2)
	if err := s.FlushBindings(); err != nil || s.TakeDirty() {
		t.Fatal("unchanged value invalidated frame", err)
	}
}
