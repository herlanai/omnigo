//go:build android && cgo

package mobile

import (
	bridge "github.com/herlanai/omnigo/internal/mobilebridge"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func nativeKeyboard(state ui.NativeTextState, multi, secure bool, emit func(ui.NativeTextState, error)) (func(), error) {
	id := bridge.Listen(func(e bridge.Event) {
		marked := ui.TextRange{Location: -1}
		if e.Mark >= 0 && e.Limit > e.Mark {
			marked = ui.TextRange{Location: e.Mark, Length: e.Limit - e.Mark}
		}
		emit(ui.NativeTextState{Text: e.Text, Selected: ui.TextRange{Location: e.Start, Length: e.End - e.Start}, Marked: marked, Editable: true}, e.Err)
	})
	flag := func(v bool) int32 {
		if v {
			return 1
		}
		return 0
	}
	r := state.Selected
	if err := bridge.Dispatch("input", id, state.Text, int32(r.Location), int32(r.Location+r.Length), flag(multi), flag(secure)); err != nil {
		bridge.Forget(id)
		return nil, err
	}
	return func() { bridge.Forget(id); _ = bridge.Dispatch("dismiss", id, "") }, nil
}
