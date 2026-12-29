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

func TestSizeBindingsMatchLayoutAndRollback(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, _ := NewSurface(320, 220, NewTheme(dark))
		defer s.Close()
		plain, _ := NewSurface(320, 220, NewTheme(dark))
		defer plain.Close()
		w, h := state.New(nil, 200.0), state.New(nil, 44.0)
		title := state.New(nil, "A block of text that should wrap on a narrower line.")
		view := func(bound bool) *Element {
			p := Text("p", title.Get()).Wrap(true)
			if bound {
				p.BindWidth(w).BindHeight(h).BindText(title)
			} else {
				p.Width(w.Get()).Height(h.Get())
			}
			return Column("root", p, Button("b", "Next", nil)).Gap(4)
		}
		mount(t, s, view(true))
		if !s.Focus("b") {
			t.Fatal("focus")
		}
		for i, wh := range [][2]float64{{0, 0}, {123.5, 0}, {160, 52.75}, {70, 20}, {230, 44}} {
			w.Set(wh[0])
			h.Set(wh[1])
			if i == 3 {
				title.Set("新标题")
			}
			if err := s.FlushBindings(); err != nil || s.Focused() != "b" {
				t.Fatal(err, s.Focused())
			}
			mount(t, plain, view(false))
			plain.Focus("b")
			for _, id := range []string{"root", "p", "b"} {
				got, ok := s.Bounds(id)
				want, found := plain.Bounds(id)
				if !ok || !found || got != want {
					t.Fatal(id, got, want)
				}
			}
			a, err := s.Render()
			if err != nil {
				t.Fatal(err)
			}
			b, err := plain.Render()
			if err != nil || !bytes.Equal(a.Pix, b.Pix) {
				t.Fatalf("layout mismatch at %v: %v", wh, err)
			}
		}
		last, _ := s.Bounds("p")
		title.Set("pending")
		for _, wh := range [][2]float64{{-1, 10}, {15, math.NaN()}, {math.Inf(1), 0}, {12, -1}} {
			w.Set(wh[0])
			h.Set(wh[1])
			if s.FlushBindings() == nil || s.Mount(view(true)) == nil {
				t.Fatalf("accepted invalid size %v", wh)
			}
			if got, _ := s.Bounds("p"); got != last || s.entries[s.index["p"]].element.text != "新标题" {
				t.Fatal("partial update", wh, got)
			}
		}
		w.Set(150)
		h.Set(30)
		if err := s.FlushBindings(); err != nil || s.entries[s.index["p"]].element.text != "pending" {
			t.Fatal("retry", err)
		}
		mount(t, s, Text("clean", "Reset").Width(120).Height(24).BindWidth(w).BindHeight(h).BindWidth(nil).BindHeight(nil))
		w.Set(50)
		h.Set(60)
		if b, ok := s.Bounds("clean"); !ok || b.W != 120 || b.H != 24 || s.BindingsPending() {
			t.Fatal("detaching the bindings", b)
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
