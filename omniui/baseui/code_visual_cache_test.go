package baseui

import (
	"golang.org/x/image/font"
	"maps"
	"reflect"
	"testing"
)

func TestEditorVisualCacheInvalidatesEveryLayoutInput(t *testing.T) {
	st := &CodeEditorState{Text: NewTextBuffer("func f() {\n\twide中文textlongline\n}\nlast")}
	o := CodeEditorOptions{FontSize: 13, Language: "go", SoftWrap: true}
	st.prepare(o.Language)
	st.structure()
	verify := func(source string, width float64) {
		t.Helper()
		face := codeEditorFace(o, o.FontSize)
		defer face.Close()
		actual := st.visualRows(source, width, o, face)
		fresh := &CodeEditorState{Text: NewTextBuffer(st.Text.String()), Folded: maps.Clone(st.Folded)}
		fresh.prepare(o.Language)
		fresh.structure()
		expected := filterCodeFolds(codeVisualLines(source, width, face), fresh)
		if !reflect.DeepEqual(actual, expected) {
			t.Fatalf("stale visual rows width=%g font=%s/%g folds=%v", width, o.FontFamily, o.FontSize, st.Folded)
		}
	}
	source := st.Text.String()
	verify(source, 160)
	verify(source, 160)
	verify(source, 80)
	o.FontSize = 20
	verify(source, 80)
	o.FontFamily = "system-monospace"
	verify(source, 80)
	st.ToggleFold(0)
	verify(source, 80)
	delete(st.Folded, 0)
	verify(source, 80)
	st.Text.Select(14, 14)
	st.Text.SetComposition("输入法换行\n候选")
	virtual, _ := codeVirtualDocument(st.Text)
	verify(virtual, 80)
	st.Text.SetComposition("")
	verify(source, 80)
	st.Text.Replace("edited\ntext")
	st.prepare(o.Language)
	st.structure()
	verify(st.Text.String(), 80)
}

func TestEditorCachedMetricsPreserveFontMeasurement(t *testing.T) {
	for _, family := range []string{"", "system-monospace"} {
		face := codeEditorFace(CodeEditorOptions{FontFamily: family}, 13)
		cached := &codeMeasureFace{Face: face}
		for _, text := range []string{"AV To 0123456789", "中文 😀 editor", "line 000001 — editor benchmark", "repeat repeat repeat", "", "\x00\x7f\xff", "éö"} {
			want := font.MeasureString(face, text)
			for i := 0; i < 2; i++ {
				if got := cached.measureString(text); got != want {
					t.Fatalf("%s %q width %d want %d", family, text, got, want)
				}
			}
		}
		face.Close()
	}
}
