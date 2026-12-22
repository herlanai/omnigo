# 富文本剪贴板片段

`github.com/herlanai/omnigo/omniui/plugins/richclipboard` 在应用取得或发布剪贴板内容时转换 HTML。应用负责系统剪贴板、快捷键和只读状态。在 UI goroutine 使用编辑器状态。

- 复制时用 `richclipboard.SelectionHTML(editor)` 获取选区 HTML，同时用 `editor.Text.Selected()` 发布纯文本。
- 粘贴时将系统提供的 HTML 片段交给 `richclipboard.PasteHTML(editor, fragment)`。整次插入可以一步撤销。应用也可以用 `editor.SelectionSpans()` 和 `editor.ReplaceSelection(spans)` 直接交换样式。
- 支持粗体、斜体、删除线、代码、等宽、HTTP/HTTPS/mailto 链接、换行与基本段落边界。忽略脚本、外部资源和 CSS。链接由应用提供的 `editor.OnLink` 处理。没有自动打开链接的行为。
- 导入上限为 1 MiB、16,384 个标记起始符、64 层和 4,096 个文本片段。非法链接、输入法组合中或超出编辑器字数限制都会保留原选区。
- 只支持 HTML 片段，尚未接入原生富文本剪贴板协议、RTF、复杂表格或所见即所得排版。编辑区与样式预览分开显示。
