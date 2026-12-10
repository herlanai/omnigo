package baseui

import (
	"strings"
	"testing"
)

func TestEditorToggleLineComments(t *testing.T) {
	source := "\t中文()\n  next()\n\nend()"
	for _, tc := range []struct{ lang, prefix string }{{"go", "//"}, {"py", "#"}, {"SQL", "--"}} {
		s, st, mount := editorHarness(t, source, CodeEditorOptions{Language: tc.lang})
		end := len([]rune(source)) - len("end()")
		st.Text.Select(end, 0)
		key := KeyEvent{Key: "/", Command: true}
		if err := s.Key(key); err != nil {
			t.Fatal(err)
		}
		want := "\t" + tc.prefix + " 中文()\n  " + tc.prefix + " next()\n\nend()"
		if got := st.Text.String(); got != want {
			t.Fatalf("%s: %q", tc.lang, got)
		}
		mount()
		s.Key(key)
		if st.Text.String() != source {
			t.Fatal("toggle did not restore text")
		}
		if !st.Text.Undo() || st.Text.String() != want || !st.Text.Undo() || st.Text.String() != source {
			t.Fatal("each command must undo in one step")
		}
		if a, c := st.Text.Selection(); a != end || c != 0 {
			t.Fatal("lost reversed selection", a, c)
		}
	}
	for _, o := range []CodeEditorOptions{{Language: "go", ReadOnly: true}, {Language: "json"}} {
		s, st, _ := editorHarness(t, source, o)
		s.Key(KeyEvent{Key: "/", Ctrl: true})
		if st.Text.String() != source {
			t.Fatal("unexpected change", o.Language)
		}
	}
}

func TestFencedCodeUsesLanguageAndPreservesText(t *testing.T) {
	for label, source := range map[string]string{"py": "# 注释\nreturn 42", "ts": "/* one\ntwo */ const one = 1", "shell": "# 安装", "sql": "-- hello"} {
		rows := codeLines(source, label)
		if len(rows[0]) == 0 || rows[0][0].style != 3 {
			t.Fatal(label, rows)
		}
		if label == "ts" && rows[1][0].style != 3 {
			t.Fatal("lost multiline comment")
		}
		var lines []string
		for _, row := range rows {
			var line strings.Builder
			for _, r := range row {
				line.WriteString(r.text)
			}
			lines = append(lines, line.String())
		}
		if strings.Join(lines, "\n") != source {
			t.Fatal("changed text", label)
		}
	}
	if runs := codeLines("return 42", "unknown"); len(runs[0]) != 1 || runs[0][0].style != 0 {
		t.Fatal(runs)
	}
}
