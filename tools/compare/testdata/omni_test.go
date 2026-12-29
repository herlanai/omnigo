package compare_test

import (
	"io/fs"

	"github.com/herlanai/omnigo/i18n"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/state"
)

type document = ui.TextSnapshot
type edit = ui.CodeEdit

func newBuffer(s string) *ui.TextBuffer { return ui.NewTextBuffer(s) }
func prepareEdit(buf *ui.TextBuffer, batch []edit) func() {
	st := &ui.CodeEditorState{Text: buf}
	return func() {
		if err := st.ApplyEdits(buf.Snapshot(), batch); err != nil {
			panic(err)
		}
	}
}
func differences(a, b string) []ui.DiffHunk { return (&ui.DiffState{Old: a, New: b}).Hunks() }
func counter() (func(int), func() int) {
	s := state.New(nil, 0)
	m := state.Memo(func() int { return s.Get() * 2 }, s)
	return func(i int) { s.Set(i) }, m.Get
}
func catalog(fsys fs.FS) func(string, string, map[string]any) string {
	c, err := i18n.Load(fsys, ".", "en")
	if err != nil {
		panic(err)
	}
	return func(locale, key string, args map[string]any) string {
		v, err := c.Format(locale, key, args)
		if err != nil {
			panic(err)
		}
		return v
	}
}
