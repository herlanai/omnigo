package demos

import (
	"net/url"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/markdown"
)

type markdownDemo struct {
	play         *markdownPlayback
	unit         string
	following    bool
	feedback     string
	state        markdown.State
	editorHeight float64
	anchor       string
	editor       ui.CodeEditorState
	split        ui.SplitState
	editing      bool
	wrap         bool
}

var markdownUnits = []ui.Option{
	{ID: "word", Label: "词"}, {ID: "character", Label: "字符"}, {ID: "sentence", Label: "句子"},
	{ID: "line", Label: "行"}, {ID: "paragraph", Label: "段落"}, {ID: "immediate", Label: "即时"},
}

const markdownSample = "# 山间观测日志\n\n" +
	"清晨六点，**第一束阳光**落在山脊上。我们记下了*风向*、温度和仪器编号 `R-04`。跳到[观测记录](#观测记录)。\n\n" +
	"> 山谷里的雾还没散开，山顶已经能看清远处的步道。\n\n" +
	"## 出发前\n\n- [x] 校准温度计\n- [ ] 回收山脚的记录仪\n\n" +
	"1. 沿东侧步道上山\n   - 在林线处记录气温\n   - 在山脊处测量风速\n2. 将记录录入日志\n\n" +
	"## 观测记录\n\n| 地点 | 风向 | 温度 |\n| :--- | :---: | ---: |\n| 林线 | 东北 | 8.4 °C |\n| 山脊 | 西北 | 5.1 °C |\n\n" +
	"### 导出数据\n\n```go\nfunc writeReading(w io.Writer, station string, temp float64) error {\n\t_, err := fmt.Fprintf(w, \"station=%s temperature=%.1f°C instrument=R-04 location=east-ridge\\n\", station, temp)\n\treturn err\n}\n```\n\n---\n\n气温来自同一台记录仪。[^1]\n\n[^1]: 每次读数均在背阴处静置两分钟后采集。\n"

func (d *Demo) markdownContent() *ui.Element {
	if d.markdown == nil {
		text := ui.NewTextBuffer(markdownSample)
		text.Select(0, 0)
		d.markdown = &markdownDemo{unit: "word", editorHeight: 590, editor: ui.CodeEditorState{Text: text}, split: ui.SplitState{Fraction: .5, MinFirst: 160, MinSecond: 160}}
	}
	m := d.markdown
	source := m.editor.Text
	copySource := func(value string) { d.copyText(value); m.feedback = d.Message }
	controls := ui.Row("md/controls",
		ui.Button("md/stream", "流式重播", func() {
			m.editing, m.following = false, true
			m.feedback = ""
			*d.Scroll = ui.ScrollState{}
			m.state.Reset()
			m.replay(d.RunTask)
		}).Disabled(d.RunTask == nil),
		ui.Tabs("md/unit", "显示单位", m.unit, markdownUnits, func(v string) { m.unit = v }),
		ui.Checkbox("md/wrap", "代码换行", m.wrap, func(v bool) { m.wrap = v }),
		ui.Toggle("md/edit", "编辑与预览", m.editing, func(v bool) {
			m.stopPlayback()
			m.editing, m.following = v, false
			m.feedback = ""
		}),
	).Gap(10).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	document := source.String()
	if m.play != nil {
		document = m.play.source[:m.play.visible]
	}
	anchor := m.anchor
	m.anchor = ""
	view, err := m.state.View("md/document", document, markdown.Options{WrapCode: m.wrap, RevealHeading: anchor, OnLink: func(v string) {
		if fragment, ok := strings.CutPrefix(v, "#"); ok {
			m.anchor, _ = url.PathUnescape(fragment)
			return
		}
		m.feedback = "链接：" + v
	}, OnCopyCode: copySource})
	if err != nil {
		view = ui.Text("md/error", err.Error()).Role("alert")
	}
	var body *ui.Element
	if m.editing {
		editor := ui.CodeEditor("md/source", &m.editor, ui.CodeEditorOptions{Language: "text", Label: "Markdown 源码", SoftWrap: true, HideStatus: true, Height: m.editorHeight})
		actions := ui.Row("md/actions",
			ui.Button("md/append", "追加段落", func() { source.Set(source.String() + "\n新的**观测记录**。\n") }).Variant(ui.Outline),
			ui.Button("md/copy", "复制 Markdown", func() { copySource(source.String()) }).Variant(ui.Outline),
			ui.Button("md/reset", "还原示例", func() {
				source.Set(markdownSample)
				source.Select(0, 0)
				m.state.Reset()
				*d.Scroll = ui.ScrollState{}
				m.editor.Scroll = ui.ScrollState{}
			}).Variant(ui.Outline)).Gap(8)
		left := ui.Column("md/left", actions, editor.Grow(1)).Gap(8)
		body = ui.Resizable("md/split", &m.split, false, left, ui.ScrollArea("md/scroll", d.Scroll, view)).Width(0)
	} else {
		page := ui.Column("md/page", view).Padding(20).BoxLayout(ui.BoxLayout{FillWidth: true, MaxWidth: 760})
		reading := ui.Column("md/reading", page).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
		body = ui.ScrollArea("md/scroll", d.Scroll, reading).FollowTail(m.following)
	}
	return ui.Column("root", controls, body.Grow(1), ui.Text("md/feedback", m.feedback).Role("status").Muted(true).Hidden(m.feedback == "")).Padding(16).Gap(12)
}
