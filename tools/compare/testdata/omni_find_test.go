package compare_test

import ui "github.com/herlanai/omnigo/omniui/baseui"

func prepareFind(source string, fold, word, pattern bool) func(string) (int, string) {
	st := &ui.CodeEditorState{Text: ui.NewTextBuffer(source), FindOptions: ui.CodeFindOptions{IgnoreCase: fold, WholeWord: word, Regexp: pattern}}
	return func(query string) (int, string) {
		if !st.FindNext(query, false) {
			return 0, ""
		}
		count, err := st.FindMatchCount(query)
		if err != nil {
			panic(err)
		}
		return count, st.Text.Selected()
	}
}
