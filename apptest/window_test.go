//go:build !ios && !android

package apptest_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/herlanai/omnigo"
	"github.com/herlanai/omnigo/apptest"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/state"
)

func TestWindow(t *testing.T) {
	for _, dark := range []bool{false, true} {
		count, closed := 0, 0
		w, err := apptest.Open(t.Context(), dark, func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
			if env.Dark != dark {
				t.Fatal("theme")
			}
			n := state.New(&state.Scope{Invalidate: env.Invalidate}, 0)
			label := state.Memo(func() string { return fmt.Sprint(n.Get()) }, n)
			return omnigo.ContentWindowOptions{Title: "Test", Width: 300, Height: 200, Close: func() {
				closed++
				if env.Context.Err() == nil {
					t.Fatal("live context during close")
				}
			}, View: func() *ui.Element {
				return ui.Column("root", ui.Button("add", label.Get(), func() {
					env.RunTask(func() func() { count++; return func() { n.Set(count); env.SetTitle(label.Get()) } })
				}), ui.Button("disabled", "Disabled", func() { t.Fatal("disabled") }).Disabled(true))
			}}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { w.Close() })
		for _, id := range []string{"disabled", "add", "add"} {
			if err := w.Click(id); err != nil {
				t.Fatal(err)
			}
		}
		if count != 0 {
			t.Fatal("early task")
		}
		if ran, err := w.Step(); err != nil || !ran || w.Title != "1" {
			t.Fatal(ran, err, w.Title)
		}
		w.Close()
		w.Close()
		if ran, err := w.Step(); ran || !errors.Is(err, context.Canceled) || closed != 1 || count != 1 {
			t.Fatal("late task", err)
		}
	}
}
func TestFailedOpen(t *testing.T) {
	var life context.Context
	_, err := apptest.Open(t.Context(), false, func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
		life = env.Context
		return omnigo.ContentWindowOptions{}, nil
	})
	if err == nil || life.Err() == nil {
		t.Fatal("invalid window accepted or leaked")
	}
}

func TestTypedTask(t *testing.T) {
	failure := errors.New("offline")
	var env omnigo.WindowEnvironment
	var got error
	w, err := apptest.Open(t.Context(), false, func(e omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
		env = e
		return omnigo.ContentWindowOptions{View: func() *ui.Element { return ui.Text("test", "Test") }}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	work := func(ctx context.Context) (int, error) {
		if ctx != env.Context {
			t.Fatal("unexpected context")
		}
		return 42, failure
	}
	apply := func(n int, err error) {
		if n != 42 {
			t.Fatal(n)
		}
		got = err
	}
	if err := omnigo.Task(env, work, apply); err != nil || got != nil {
		t.Fatal(err)
	}
	if ran, err := w.Step(); !ran || err != nil || got != failure {
		t.Fatal(err, got)
	}
	w.Close()
	if err := omnigo.Task(env, work, apply); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
