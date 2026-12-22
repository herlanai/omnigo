# 编辑器与语言服务

本文记录本轮可直接接入的行为和验证边界。控件与编辑状态由 UI goroutine 持有。工作线程只接收不可变的 `TextSnapshot`、协议响应或其他独立数据。下文中的 `ui` 是 `github.com/herlanai/omnigo/omniui/baseui`。

## 跨行编辑

```go
state := &ui.CodeEditorState{Text: ui.NewTextBuffer("first\nsecond")}
state.SetSelections(
    ui.CodeSelection{Anchor: 0, Caret: 5},
    ui.CodeSelection{Anchor: 6, Caret: 12},
)
if err := state.ReplaceSelections("甲", "乙"); err != nil {
    return err
}
// Text.String() now contains "甲\n乙".
state.Text.Undo()
```

- `SetSelections` 用第一个范围作为主选区，其他选区按文档顺序存放。重叠范围会合并。重复光标会去重。越界或切开字素簇的选区会让整组操作失败。
- `ReplaceSelections` 接受一个公共字符串或按文档顺序排列的多段文本。粘贴行数与选区数相同时按行分配。复制、剪切也采用文档顺序。
- Alt 点击或拖动添加选择。Command+Alt+上下键添加相邻行光标，Command+D 逐个选择下一处匹配。Escape 退出多光标。支持平行输入、删除、缩进、行注释、换行和方向键。快捷键还取决于宿主实际传入的修饰键。
- IME 在主选区显示预编辑文本。提交时一次应用到所有光标。外部原生替换明确指定其他范围时，恢复单选区。一次撤销可以还原整个事务及原来的多选区。
- `ApplyEdits(snapshot, edits)` 使用原快照中的半开 rune 范围。旧快照、重叠修改、超出长度上限、非法 UTF-8 或进行中的 IME 会阻止整批修改。宿主需要在直接调用这些状态方法之前检查只读策略。`CodeEditorOptions.Selections` 仅用于叠加显示外部选区。

## 双向文字和复杂字形

输入框、多行文本、代码和富文本编辑器共享视觉行模型。左右方向键沿屏幕位置移动，上下键保留目标横坐标。混排边界记录光标靠哪一侧。逻辑选区可以显示为多个分离区间，复制仍按原始顺序。指针、原生 `NativeTextRect`、`NativeTextIndex` 和 IME 下划线使用同一组字素边界。公开编辑 API 使用 rune，原生输入服务和 LSP 位置使用 UTF-16。

方向分析使用 [go-text/typesetting 的 bidi 库](https://github.com/go-text/typesetting/blob/8e486eb17925/bidi/bidi.go)，字符分类和括号镜像使用 `x/text/unicode/bidi`。当前固定了未发版的提交 `8e486eb17925`，以保留相邻同向文本的不同嵌套层级。升级时应重新跑 Unicode 语料。默认按隔离区之外的首个强方向字符确定段落方向。可以用 `state.Text.SetParagraphDirection(ui.RightToLeft)` 或 `ui.LeftToRight` 指定方向，传 `ui.InheritDirection` 恢复自动判断。逻辑文本和选区不变。

阿拉伯语上下文联写、连字和字体定位请安装可选的 [typeset](../omniui/plugins/typeset) 整形器。应用负责提供有相应字形的可信字体。按样式配置字重和斜体后，将整形器安装到文本缓冲区。

```go
shaper, err := typeset.New(regularTTF, fallbackTTF)
if err != nil {
    return err
}
state.Text.SetEditorShaper(shaper)
```

每个缓冲区缓存近期的行字形、颜色掩模和逻辑位置。预算按估算字节数和最多 256 个条目限制。密码框不把原文传给整形器。代码和富文本在折行前解析嵌套层级，折行后按段落方向处理行尾空白，再按字素簇重排。同行文字在不同方向上下文中分别缓存。连字内部按字符分配宽度，最终光标只停在字素边界。超大单行、软折行、复杂格式和全量文本回调的开销会随内容增长。

`scripts/check.sh` 使用模块内的 Unicode 17 测试数据。字符用例 91,707 条、方向类别和段落方向组合 770,241 组全部通过。语料验证标量层级和顺序。另有控件测试验证跨行方向覆盖、尾部空白、选区、键盘和原生指针命中，尚未穷尽所有字体、输入法和折行组合。

## 行内富文本

```go
rich := ui.NewRichEditor("编辑正文")
rich.Text.Select(0, 2)
rich.ToggleFormat("bold")
view := ui.RichTextEditor("document", rich, onChange)
```

`document/input` 是可编辑正文，`document/scroll` 是其滚动容器。旧版单独的预览节点已移除。正文中的字体、代码底色、删除线、链接、选区和输入法组合文字共享折行与命中位置。工具栏与 Command+B、Command+I 可设置当前选区或后续输入样式。直接调用 `ToggleFormat` 仍要求非空选区。空选区用 `SetTypingFormat`，查询样式用 `SelectionFormat`。优先通过 `RichEditorState.Undo` 和 `Redo` 还原文本与样式。

`SetLink` 接受受支持的 HTTP、HTTPS 和 mailto 地址。Ctrl 或 Command 点击通过 `OnLink` 回调交给应用处理。可通过 [richclipboard](../omniui/plugins/richclipboard) 接入 HTML 片段。当前范围是行内样式，表格、嵌入对象和任意 HTML 页面布局不在其中。

## 语言服务

[可选 LSP 插件](../omniui/plugins/lsp) 直接对接 stdio 或已有全双工连接。支持初始化、版本同步、取消、补全及附加导入、推送诊断、悬停、定义、引用、重命名和格式化。插件提供 `BindCompletions` 接入现有菜单和弹层。使用应用指定的可信语言服务器，按文档串行同步变更。

`Rename` 限于单文档。`RenameWorkspace` 可同时修改应用指定的多份已打开文档。`Changes()` 提供独立预览。UI 线程把获准写入的编辑器传给 `Apply`，底层通过 `ui.ApplyDocumentEdits` 先校验整批，再提交所有缓冲区，最后通知观察者。每个文档保留独立撤销记录。应用负责同步和保存，插件不会打开陌生 URI、执行服务端命令或落盘。独立模块已用 Apple clangd 连续三次验证 C++ 头文件与源文件跨文件重命名和撤销。代码片段、代码操作和语义令牌仍待实现。

## 验证结果

Apple M2 Max、macOS arm64、Go 1.26.6、CGO 关闭。每项为三轮中位数。界面基准使用重复的 300 行混合文字，单次操作含两次替换、两次挂载和两次 CPU 绘制。旧富文本是输入加独立预览，新控件直接编辑排版正文。工作负载相同，画面与功能已变化。测试不含可选整形器、原生窗口呈现或端到端输入延迟。

| 工作负载 | 修改前 | 修改后 | 修改后每次分配 |
| --- | ---: | ---: | ---: |
| 代码编辑和重绘 | 376.847 µs | 310.482 µs | 130,027 B |
| 富文本编辑和重绘 | 5.305 ms | 0.497 ms | 96,870 B |
| 多行输入和重绘 | 4.607 ms | 0.511 ms | 9,141 B |
| 10 万行单字符替换、构建和测量 | 15.042 µs | 12.692 µs | 31,201 B |
| 10 万行中 64 处替换并撤销 | 无基线 | 387.025 µs | 249,316 B |

[复现命令、原始数据和各阶段 pprof](benchmarks/editor-workspace-2026-12-23.txt) 包括一次中间变慢的结果及复测。10 万行场景使用重复内容、等长替换和无折行配置。结果只代表这些工作负载。

定向测试覆盖 RTL 与混合选区、双向光标、字素、软折行、只读、IME、撤销、深浅主题和剪贴板。300 组随机半透明填充与标量渲染逐像素一致。系统 Arial 实测阿拉伯语 `سلام` 联写宽度为 26.453 DIP，逐字测量合计 33.711 DIP。Apple clangd 21.0.0 实测初始化、补全应用、诊断、增量同步、定义、引用、重命名、悬停、格式化和关闭。另从独立 Go 模块验证了公共 API。原生系统 IME 人工交互和其他平台的字体表现仍待验证。

```sh
export OMNIGO_TEST_EDITOR_FONT=/System/Library/Fonts/Supplemental/Arial.ttf
export OMNIGO_TEST_CLANGD="$(xcrun --find clangd)"
export OMNIGO_BIDI_CORPUS="$(go list -m -f '{{.Dir}}' github.com/go-text/typesetting)/bidi/test"
CGO_ENABLED=0 go test -count=1 ./omniui/baseui ./omniui/plugins/typeset ./omniui/plugins/lsp
CGO_ENABLED=1 go test -race -count=2 ./omniui/baseui ./omniui/plugins/typeset ./omniui/plugins/lsp
```
