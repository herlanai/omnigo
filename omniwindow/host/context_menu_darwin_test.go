//go:build darwin && (arm64 || amd64)

package host

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
)

func TestNativeContextCheckboxRunsAfterTracking(t *testing.T) {
	checked, called := false, false
	var selected func()
	items := contextMenuItems([]ui.MenuItem{{ID: "check", Checked: &checked, Action: func() {
		called = true
		if !checked {
			t.Fatal("action ran before checkbox update")
		}
	}}}, &selected)
	items[0].Action()
	if checked || called || selected == nil {
		t.Fatal("action executed during native tracking")
	}
	selected()
	if !checked || !called {
		t.Fatal("checkbox action lost")
	}
	selected = nil
	items = contextMenuItems([]ui.MenuItem{{ID: "disabled", Disabled: true, Checked: &checked}}, &selected)
	items[0].Action()
	if selected != nil || !checked {
		t.Fatal("disabled checkbox changed")
	}
}
