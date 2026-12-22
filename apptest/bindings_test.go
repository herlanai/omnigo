//go:build !ios && !android

package apptest_test

import (
	"testing"

	"github.com/herlanai/omnigo"
	"github.com/herlanai/omnigo/apptest"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/state"
)

func TestRetainOnlyOnBindingChange(t *testing.T) {
	for _, optIn := range []bool{true, false} {
		views, mounts := 0, 0
		var invalidate func()
		text := state.New(nil, "first")
		disabled := state.New(nil, false)
		w, err := apptest.Open(t.Context(), false, func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
			invalidate = env.Invalidate
			return omnigo.ContentWindowOptions{Title: "Updates", Width: 220, Height: 160, RetainOnBindingChange: optIn, View: func() *ui.Element {
				views++
				return ui.Column("root", ui.Button("button", "", func() { t.Fatal("disabled button ran") }).BindText(text).BindDisabled(disabled))
			}, AfterMount: func(*ui.Surface) { mounts++ }}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		text.Set("second")
		if err = w.Render(); err != nil {
			t.Fatal(err)
		}
		want := 2
		if optIn {
			want = 1
		}
		if views != want || mounts != want {
			t.Fatal("unexpected full rebuild", views, mounts)
		}
		text.Set("third")
		invalidate()
		if err = w.Render(); err != nil || views != want+1 {
			t.Fatal("explicit Invalidate ignored", err)
		}
		if err = w.Render(); err != nil || views != want+2 {
			t.Fatal("ordinary frame skipped", err)
		}
		disabled.Set(true)
		if !optIn {
			invalidate()
		}
		if err = w.Click("button"); err != nil {
			t.Fatal(err)
		}
	}
}
