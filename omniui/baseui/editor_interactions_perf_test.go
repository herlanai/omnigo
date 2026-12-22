package baseui

import (
	"image"
	"strings"
	"testing"
)

func BenchmarkEditorMixedViewport(b *testing.B) {
	for _, kind := range []string{"code", "rich", "input"} {
		b.Run(kind, func(b *testing.B) {
			s, err := NewSurface(700, 280, NewTheme(false))
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			dst := image.NewRGBA(image.Rect(0, 0, 700, 280))
			text := strings.Repeat("unicode(123) — العربية אבגד 42 hello 👩‍💻\n", 300)
			st := &CodeEditorState{Text: NewTextBuffer(text)}
			rich := NewRichEditor(text)
			if kind == "rich" {
				st.Text = rich.Text
				rich.Text.Select(3, 80)
				rich.ToggleFormat("bold")
			}
			st.Text.Select(19, 19)
			build := func() {
				var root *Element
				switch kind {
				case "code":
					root = CodeEditor("edit", st, CodeEditorOptions{Language: "go", Height: 240})
				case "rich":
					root = RichTextEditor("edit", rich, nil)
				case "input":
					root = Textarea("edit/input", "", st.Text).Height(240)
				}
				mount(b, s, root)
				if err := s.RenderScaledInto(dst, 1, nil); err != nil {
					b.Fatal(err)
				}
			}
			build()
			s.Focus("edit/input")
			b.ReportAllocs()
			for b.Loop() {
				st.Text.Select(19, 20)
				st.Text.Replace("A")
				build()
				st.Text.Select(19, 20)
				st.Text.Replace("ب")
				build()
			}
		})
	}
}
