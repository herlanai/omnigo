# OmniUI / baseui

**基础控件只用 Go 实现，统一放在 `omniui/baseui`。** 本包不包含 TSX、React 控件、HTML/CSS 解释器或 WebView 运行时。已有 OmniWeb 默认 Web 项目继续独立工作，但不计入 Go 控件覆盖率。

这里开始重写本地参考的 `ui`、`ui/forma` 和控件插件能力，接口、布局与绘制代码为新实现，不是对旧库的导入包装。已逐项阅读基础输入、Forma 主题/导航/日历/弹层/数据组件，以及 loading、borderbeam、glass 的接口与实现边界。

## 已实现的运行链路

Go 构造 Element → Mount 校验并快照 → Row/Column 布局 → 指针/键盘命中与焦点 → 控件状态/回调 → 桌面窗口默认 [GPU 绘制](gpu/README.md)，独立 Surface 默认 CPU。`Surface.Accessibility()` 输出角色、名称、值、几何与状态，供平台无障碍适配器使用；macOS 宿主已接入 NSAccessibility 对象、操作和通知，VoiceOver 人工验收与其他平台适配仍待完成。

```go
import "github.com/herlanai/omnigo/omniui/baseui"

name := baseui.NewTextBuffer("OmniGo")
enabled := true
build := func() *baseui.Element {
    return baseui.Card("settings",
        baseui.Field("name-field", "Name",
            baseui.Input("name", "Name", name), "", ""),
        baseui.Switch("enabled", "Enabled", enabled,
            func(value bool) { enabled = value }),
        baseui.Button("save", "Save", func() { save(name.String()) }),
    )
}
surface, err := baseui.NewSurface(640, 480, baseui.NewTheme(false))
// Handle err; defer surface.Close().
err = surface.Mount(build())
// The platform driver forwards input, then remounts build() when state changes.
// surface.Pointer(...), surface.Key(...), surface.TextInput(...)
image, err := surface.Render()
```

此示例中的 `save` 为应用函数。Surface、TextBuffer 和控件状态由同一 UI goroutine 使用。后台任务通过 `env.RunTask` 返回 UI 回调。应用必须处理返回错误。默认在状态改变后重建并 Mount，固定结构可使用 [文字、数值、禁用状态与尺寸绑定](../../docs/window-state.md) 合并更新。

## 控件和行为

- 基础：Text、Row、Column、Card、Button、Badge、Separator、Canvas。
- 输入：Input、InputOTP、Textarea、Checkbox/混合态、Switch、RadioGroup、ToggleGroup、Slider、Stepper、Field、Form、InputGroup。
- 导航与组合：Tabs、Accordion、Collapsible、Pagination、锚定弹层 Select、Combobox、Command、DropdownMenu 多级菜单、ContextMenu、Popover、Tooltip、HoverCard、Sheet、Carousel。
- 布局：ScrollArea（滚轮/键盘/滚动条/焦点滚入）、Resizable（水平/垂直与取消恢复）、AspectRatio、Direction（行顺序与键盘方向）。Skeleton 使用显式时钟和减少动态效果策略。
- 数据与反馈：FileTree、Calendar 单选/多选/范围、固定窗口 Table、Progress、Meter、Alert、Empty、CodeBlock、Kbd、Dialog、AlertDialog。
- 可选 Go 插件：`omniui/baseui/loading` 的 Ring、Dots、Bars、Clock、Ripple、Orbit、Pulse。使用相同 Painter、主题、虚拟时钟和减少动态效果策略。

这些入口是**局部重写成果，不是完整对齐声明**。Select 已使用可滚动的锚定弹层并支持键盘与 typeahead，Table 只有显式可见行窗口与排序回调，CodeBlock 支持 Go 词法高亮，尚不含文字选择，Carousel 不含手势；日历不含本地化文本与 RTL；Tabs/RadioGroup 已使用单个 Tab 停靠点并支持方向键切换；其他组合的 roving-tabindex 语义仍待逐项验收。菜单栏、图表、AI 组合的剩余能力，以及尚未实现的编辑器、富文本与其他插件见 [覆盖清单](../../docs/compatibility/controls/README.md)。

## 统一样式

默认绘制为不透明卡片、主次按钮、选中标签页、滑块和开关滑钮添加柔和投影。弹层使用近、远两层阴影。投影不改变布局、焦点范围或点击区域。开关、单选框和复选框在从右到左的布局中将标记放在右侧。

同一 ID 的 Switch、Radio、Checkbox 在重新挂载时用 160 毫秒过渡显示选中与未选中之间的变化。业务值和无障碍状态立即更新。反向切换从当前画面继续，首次挂载、减少动态效果和停用窗口直接显示目标值。宿主应在输入前调用 `Advance`，然后按 `NextWakeup` 安排下一帧。`NextWakeup` 默认按 60 Hz 请求，宿主可用 `NextWakeupForFrame` 指定帧间隔。macOS 的持续动画优先跟随窗口所在屏幕的显示时钟。

### 复用已挂载的控件

默认情况下每次绘制都会调用 `View`。若持续动画只更新少数内容，可以设置 `ContentWindowOptions.AnimationFrame`。连续动画帧会在 UI 线程依次调用 `BeforeRender` 和 `AnimationFrame`，跳过 `View` 和 `AfterMount`。该回调本身不启动动画。输入、显式刷新和尺寸变化仍可触发完整挂载，因此业务状态应保存在应用里，让 `View` 也能还原当前画面。

- `Surface.UpdateText(id, value)` 修改已挂载的 `Text`，保留显式指定的无障碍标签。宽高都已固定时只标记重绘，否则重新布局。下次挂载以新树为准。
- `VirtualTextList` 使用 `VirtualListOptions.Label` 作为单行内容，支持选择、禁用和键盘导航。数据和选项稳定时，`Surface.ScrollVirtualTextList(id, y)` 按逻辑像素滚动，复用仍在视口和预加载范围内的行。数据更新后重新挂载。带子控件的行继续用 `VirtualList`。
- 宿主可使用 `AppendAccessibility` 复用快照存储。只有同一 Surface 的 `AccessibilityRevision()` 非零且保持不变时才能复用上次快照。存在可独立修改的文本缓冲时返回零。

[LiquidClass 轻磨砂](../plugins/liquidclass/README.md) 为输入、导航、弹层、图表等提供 Frosted 风格。可直接使用插件构造函数，或用 `liquidclass.Frost(element)` 为已有组合设置绘制器。运行 `go run ./examples/liquidclass-gallery` 可切换明暗主题并逐项试用。

[Glass](glass/README.md) 是可独立导入的 Go 控件包。圆角边缘会折射已绘制的背景，滑块和开关的玻璃滑钮会放大轨道。可与默认控件共用同一布局。

[Cera UI 素瓷](../ceraui/README.md) 是独立选用的 Go 组件库。它以 baseui 元素组合 82 个组件，支持五种釉色、三种表面效果和明暗主题。运行 `go run ./examples/ceraui-gallery` 可逐项试用。

自定义 `WithSurfacePainter` 可配合 `AnimateSurface(true)` 读取按压弹簧的 `Pressure`、指针的横坐标 `PointerX` 和横排当前选项的移动矩形 `Indicator`。开关和复选标记的 `Selection` 与内置绘制共用过渡进度。所有几何值使用 DIP。通过 `SurfaceTransition(key)` 可在状态键变化时重新启动 `Arrival`。复合控件可使用 `HoverWithin` 和 `PressWithin` 统一绘制。自定义动画使用 `ObserveFrame` 接收窗口时钟和暂停标记，并以无副作用的 `AnimateWhile` 决定是否继续请求动画帧。滚轮回调 `OnWheel` 返回 false 后，事件可继续交给外层滚动区。若控件将完全覆盖自身内部，可在绘制表面前调用 `Painter.RaisedShadow`，投影会受祖先视口剪裁。

在模态窗口的 `BackdropFilter` 回调中可用 `Painter.FilterBackdrop(r, filter)`。它对裁剪后的区域采样，给 `filter` 传入独立的 `*image.NRGBA` 和每个样本的逻辑像素跨度（1、2 或 4）。回调可以原地处理并返回同尺寸图片，返回 `nil` 跳过绘制。任一边超过 4096 或超过 4,194,304 个样本时使用降采样，回绘时进行双线性插值。低分辨率结果适用于背景模糊，细线和文字会损失细节。直接调用 `Painter.Snapshot` 仍保留原有尺寸和面积限制。

InputGroup 共用外框及 focus-within，内部输入不重复绘制边框，并保留错误和文本域高度。`Separator(id, true)` 提供竖向分隔线；`Button(...).Variant(Link)` 提供透明链接样式和悬停下划线，保留按钮交互与禁用语义。此次全目录复查记录见 [审计](../../docs/compatibility/controls/README.md)。

`theme/tokens.json` 仅保存设计数据，由 Go 读取：14 DIP 正文、36 DIP 基础控件高度、16 DIP 基础圆角（按钮/单行输入为胶囊，文本域为 12 DIP）、4 DIP 间距单位，以及参照 golet Forma 的中性明暗语义颜色。错误文字使用更深的浅色主题红色以维持对比度。控件共用边框、焦点、禁用、选中、危险和表单错误表现。没有逐组件独立 CSS。

默认文本对比度测试检查正文、辅助文字、主按钮文字与错误文字。自定义主题不自动保证对比度；颜色可通过返回的 Theme 值覆盖。字体绘制使用 `golang.org/x/image` 的纯 Go 字体栈，所有平台默认嵌入 Inter 4.1，使用真实 400/500/600/700 静态字重；富文本使用同族斜体，代码使用 Go Mono。Inter 的 OFL 许可证随资源与 Studio 分发。Inter 字形覆盖 Latin/Greek/Cyrillic，缺字时延迟使用已安装的系统字体（见下文“系统字体回退”）。没有候选字体时可通过 `NewSurfaceWithFont` 提供字体。键盘编辑、指针命中和文本折行按字素簇处理。编辑器按视觉方向移动光标、绘制选区并计算原生输入位置。可选的 [typeset](../plugins/typeset) 为段落和编辑器提供 OpenType 整形。复杂嵌套方向与各平台真实 IME 仍需进一步验收。

## 验证与展示

```sh
go test ./omniui/baseui/...
go test -race ./omniui/baseui/...
go run ./examples/baseui-gallery
```

画廊生成 `build/baseui-gallery/light.png` 和 `dark.png`。它们由上述 Go 控件实际绘制，不是网页截图或效果设计图。当前示例为离屏展示，没有打开原生窗口。

固定时钟、无 sleep 测试覆盖点击取消、禁用继承、Space 单次触发、焦点隔离/返回、Unicode 编辑和撤销、IME 组合/提交、只读、滑块边界、日历键盘跨月、可见行窗口、剪裁、绘制结果所有权和动画暂停。默认没有周期轮询；驱动可在 `NeedsAnimation()` 为 true 时请求下一帧。

## 仍然缺失

通用跨平台窗口、系统无障碍与 IME、GPU、完整排版、虚拟滚动/惯性/完整布局算法、全部控件和插件尚未完成。Studio 已提供 macOS arm64 实验宿主，可实际打开并交互现有 Go 控件；见 [Studio](../../examples/studio/README.md)。CPU 绘制只支持当前基础形状和文字。没有证据证明性能优于参考框架，也没有把接口数量当作功能完成数量。

## 高 DPI 绘制与当前视觉边界

`RenderScaled(scale, face)` 按物理像素重新光栅化形状和文字；布局、命中测试与无障碍坐标始终为 DIP。支持非整数缩放，限制单帧像素预算。默认字体自动缩放；自定义字体在非 1 倍时必须显式传入对应像素字号的 face，调用方保留其所有权。绘制返回独立图像，不能保留 Painter。

Painter 的 Fill、Stroke 和 Line 使用覆盖率抗锯齿和正确的预乘 alpha 合成。`Stroke` 不涂覆内部。`Painter.ShadeStroke(r, radius, width, shade)` 在相同的内描边上按输出分辨率着色，回调接收相对矩形的归一化坐标 `u, v`，适合渐变描边和玻璃高光。按钮、输入、复选、单选、开关、滑块和焦点轮廓已调整；输入支持 Placeholder，Field 区分辅助文字与错误文字。

这不是完整 Forma 视觉对齐：字体字重/字号分级、完整尺寸变体、阴影、外扩 focus-visible、RTL、高对比及所有高级组件仍需实现和逐项验证。离屏截图与像素测试不能替代真实屏幕验收。

## 滚动、弹层和新增交互

```go
scroll := &baseui.ScrollState{}
menu := &baseui.MenuState{}
search := &baseui.ComboboxState{}
split := &baseui.SplitState{Fraction: .5, MinFirst: 100, MinSecond: 100}
```

这些状态由调用方持有并在 UI goroutine 上跨构建复用。ScrollArea 在自身视口内剪裁，支持双轴滚轮、可选水平滚动、滚动条拖动、Home/End/PageUp/PageDown；焦点可导航到屏外子项并自动滚入，内容缩小时会钳制偏移。`Surface.Wheel` 接受 DIP 增量；Studio 已转发 AppKit 的滚轮/触控板事件。普通 ScrollArea **不虚拟化**，不会声称大量子节点只物化可见项。

Popover 在常规内容布局之后统一定位/绘制，超出窗口时翻转并钳制；点击外部关闭会消费该次点击，Escape 关闭最上层并恢复此前焦点。Popup 不受普通父容器剪裁；模态 Dialog/AlertDialog 仍独立保留行为。AlertDialog 的背景点击不会关闭。IME 组合期间的 Escape 先取消组合，再次 Escape 才关闭弹层。

DropdownMenu 支持禁用、分隔符、复选项、子菜单、方向键、Home/End、显式时钟 typeahead；快捷键字符串仅作提示，不自动注册全局快捷键。Select 在打开时聚焦并滚入选中项。Combobox 保持搜索输入焦点，提交 IME 后过滤，仅选择结果时提交 Value；Command 支持标签/分组/关键字搜索与动作回调。

当前限制仍包括：菜单悬停意图/延迟、触摸与手势、菜单栏的完整 pointer 行为、完整弹层碰撞策略和阴影、系统无障碍适配器；Direction 不等于 Unicode 双向文字整形；Resizable 尚无吸附/折叠/持久化；Sheet 无拖动关闭动画。它们均为部分实现。

新增交互截图可复现：

```sh
go run ./examples/studio/cmd/gallery -scale 2
```

输出 `build/baseui-interactions/` 中的明暗图片，来自实际 Go 控件和事件，而非静态设计图。

## 悬停、右键、验证码与文件树

- `Tooltip(id, anchorID, text)` 默认指针延迟 500ms，键盘焦点立即显示；`HoverCard` 默认显示延迟 250ms、关闭延迟 200ms，指针或焦点进入面板后保持打开。`HoverDelay` 可覆盖延迟。两者不抢占焦点、不锁住 Tab，Escape 关闭后须离开触发区域才重新显示；卸载或禁用锚点会清理定时状态。
- 宿主通过 `Surface.NextWakeup()` 获取一次性唤醒延迟，再调用 `Advance` 和 Render。静止提示不轮询；ReduceMotion 不禁用行为延迟。输入事件应先把 Surface 时钟推进到事件时间，避免空闲后的提示立即过期。Studio 已接入此调度和鼠标离开事件。
- `ContextMenu(id, anchor, state, items)` 复用菜单的行为与样式，支持次键点击、Shift+F10、指针位置/键盘锚定以及焦点恢复；不会覆盖 anchor 的原有点击行为。
- `InputOTP` 使用一个 TextBuffer 绘制 1–32 个数字格。输入/粘贴/IME 提交过滤为 ASCII 数字，支持选择替换、撤销重做、格子命中、只读与禁用；初始内容和历史必须满足数字与长度限制。不会触发网络验证或读取短信。
- `CopySelection` / `CutSelection` / `Paste` 是平台适配器使用的 Go 编辑接口；Studio macOS 已连接系统文本剪贴板。复制不导出 IME 预编辑文本，剪切和粘贴遵守只读/禁用约束。原生 IME 协议仍未连接。
- `FileTree` 接收唯一 ID 的文件元数据，只显示展开分支。支持父子导航、Home/End、跳过禁用项、typeahead、单个 Tab 停靠点与焦点滚入。文件打开完全由回调决定，不自行读磁盘。层级深度限制 64，节点数限制 100,000；它还不是虚拟树，也不包含拖放、重命名或多选。

文件树箭头、子菜单箭头和菜单勾选使用 Go 几何绘制，不依赖默认字体是否包含这些符号。新控件仍未完成系统辅助技术、触摸/长按、完整排版和真实窗口全状态验收。

## 消息、工作流、导航、图表和通知

新增的 37 个目录项都有 Go 实现及 Studio 示例；审计状态为 **86 partial / 0 pending**，完整参考对齐仍为 **0**。每项缺口见 `docs/compatibility/controls/status.json` 的 `remaining`。

- `MessageScroller`/`Chat` 使用调用方保存的 `ScrollState`。追加内容仅在原来处于底部时自动跟随；用户上滚后保留位置。`Text.Wrap(true)` 按字素折行。双向段落和 Markdown 分别由可选插件提供。
- `AIMessage` 明确区分用户/助手动作，streaming 时禁用；所有复制、编辑、重试回调由应用处理。`PromptInputState.Text` 使用 `TextBuffer`，提交为文本、模型、effort、附件元数据的独立快照。控件不自动清空输入，不启动上传/网络；应用回调后更新状态并 Mount。IME preedit 不提交，Shift+Enter 换行。
- `ModelSelectorState` 同时保存模型、effort 和弹层状态；切换模型时保留被支持的 effort，否则回退首个可用值。`Confirmation` 直到调用方重置前只接收一次决定；问卷校验必填/禁用选项并防重复提交。
- `Plan`、`Task`、`Queue`、`ChainOfThought`、`Reasoning`、`Tool`、`Terminal`、`Subagent`、`StackTrace`、`TestResults` 和 `Trace` 显示应用提供的数据。终端是只读日志；推理摘要是应用给出的公开文本；均不获取模型内部内容或执行任务。DisclosureState/QueueState/TestResultsState 保持独立展开状态。
- `Sources` 去重 URL，仅 http/https、非空主机且不含用户凭据的链接可调用 Open；`InlineCitation` 复用 HoverCard。`Context` 遇到未知 limit 显示未知，不编造百分比。`Avatar` 复制图片并圆形剪裁，默认 initials；无图片 IO。
- `NavigationMenu`/`Sidebar` 使用 roving focus，方向键只移动焦点；`Breadcrumb` 最后一项是当前页；`Menubar` 支持键盘切换打开的顶级菜单、子菜单与 Escape。鼠标跨菜单切换/hover intent 等仍未完成。
- `Chart` 支持柱、直线、面积，非有限/缺失值断开，域包含零；`ChartState.Selected=-1` 表示未选，方向/Home/End/Escape 与指针选择共用状态。输入数据被快照；坐标范围采用归一化避免有限极值相减溢出。主题提供五个图表语义色。高级曲线/轴/提示/虚拟化仍待实现。
- `Drawer` 仅在手柄上拖动，达到窗口高度四分之一关闭；取消/卸载/只读清理拖动；支持 Escape/外部关闭与焦点作用域。触摸惯性/过渡未完成。
- `ToastManager.Add` 支持按 ID 更新，Duration=0 常驻；`Sonner` 连接 `Surface.NextWakeup`，没有后台 goroutine。hover/focus 暂停倒计时，`Surface.SetActive(false)` 暂停后台窗口；应先 Advance 到事件时刻再改变激活状态。卸载/关闭不再调度。通知动作只调用一次；应用自行处理动作副作用。完整 placement/堆叠/动画/系统 live-region 未完成。

这些实现复用同一 Go 布局、主题、焦点和事件系统；不引入额外依赖。新增截图示例：

```sh
go run ./examples/studio/cmd/gallery -controls ai-message,prompt-input,plan,chart,drawer,sonner,message-scroller -scale 2
```

### 图表与模型选择的参考行为增量

Chart 新增 `Label`、`Height`、`Curve`、`HideLegend`、`HideGrid`、`ShowYAxis`；默认启用图例/网格，与参考一致。旧 `Grid`/`Legend` 字段保留以兼容源码，关闭时请使用新的 Hide 字段。插值支持 `CurveLinear`、`CurveMonotone`、`CurveStepAfter`、`CurveStepBefore`、`CurveStep`；面积使用主题色透明渐变，数据绘制受 plot 剪裁。数值域排除无分类标签的多余值，支持整洁刻度、极值和缺失点分段。

指针悬停选择最近分类、离开清除；静止指针不会抢回键盘选择。未选中时 Left 选择最后一项；Home/End/Escape、禁用/只读和取消/卸载均有测试。选中提示显示分类和各有限数据值，使用 FormatValue；底部文本和可访问描述同步提供结果。其余底层 chart 能力及真实窗口辅助技术仍待实现。

ModelSelector 按 provider 首次出现顺序分组，显示描述并对缺失名称回退到 ID。新增可选 `ModelSelectorOptions{Placeholder, Disabled}`；动态禁用模型的 effort 不可编辑，空列表不打开弹层。重复选择相同值不触发回调、不重写 effort；切换模型才执行 effort 的保留/回退。

```sh
go run ./examples/studio/cmd/gallery -controls chart,model-selector -chart-kind 2 -chart-curve 1 -out build/baseui-parity -scale 2
```

`ChartContainer(id, label, axes, paint)` 提供四轴与 16:9 布局，回调收到已剪裁的逻辑 plot 矩形；不能保留 Painter。`ChartLegend` 快照标签/颜色并使用主题回退；`ChartTooltip` 接受任意 Go 子控件，复用弹层焦点/关闭行为。

### Terminal 命令输出与 CodeBlock

`Terminal(..., TerminalOptions{Open: &disclosure, OnCopy: copyText, MaxHeight: 320})` 支持应用持有的折叠状态和复制回调。运行中状态优先；未报告退出值时为 pending，非零退出为 error。输出使用 Go Mono 等宽字体、4 列 Tab 停靠和双向滚动，复制不改动原始文本。追加输出只在原来接近末尾时跟随。CodeBlock 默认也使用等宽滚动区；设置 `CodeBlockState.Wrap` 可换行，设置 `Language: "go"` 可复用编辑器词法高亮。复制保留原文。文字选择仍缺失；这两个控件都不是 PTY/VT 插件。

可选插件的规范位置已按用户要求迁为 `omniui/plugins`；其中 Loading 按最新要求合并，唯一实现与测试位于 `omniui/baseui/loading`，旧导入路径已移除。基础控件不会导入插件集合。`Element.PaintSurface` 为 Go 插件提供当前元素表面绘制回调（先于子节点）；`Painter.Snapshot` 返回受限、自有背景快照，`Painter.Image` 提供剪裁和圆角位图合成。回调仍只能在 UI goroutine 内使用，不能保留 Painter。

### Markdown 阅读控件

`omniui/plugins/markdown` 通过可选 Goldmark 解析器生成 Go 原生控件，支持标题、行内样式、列表、引用、代码块、GFM 表格和链接回调。详见该包 README。独立于原有 86 项目录，在 `docs/compatibility/controls/advanced.json` 保留未完成能力；不等同于富文本编辑器。

## `ui` 基础控件缺项补充

新增 NumberInput、DateInput、TimeInput、SearchField、Rating、RangeSlider、TokenField、Toolbar、ColorPicker、ColorWell、Image、Grid、CheckboxGroup、EditableText 和 FindBar，全部在本包实现，已有控件保持复用。Studio 各有独立示例。所有状态及回调仅在 UI goroutine 使用；处理事件后重新 Mount。

- 数值输入保留未完成的草稿，仅有效范围内的数字更新值，Enter/Escape 归一化。失焦恢复有效值草稿且不重复通知；地区数字格式尚未实现。
- 日期选择保留时间、时区；时间的小时/分钟方向键循环而不改变日期，支持可选 AM/PM。地区格式、自动跳段仍缺失。
- 范围滑块提供共同轨道、两个焦点手柄、最近手柄命中、步进和取消恢复。刻度与完整 RTL 尚未完成。
- 颜色选择提供 HSV 方块、彩色色相轨道、透明度轨道、RGB/RGBA 十六进制和预设色。没有系统颜色面板或广色域管理。
- Image 接收调用方解码的位图并复制像素，支持 contain/cover/stretch，无隐式读取。Grid 提供有限的等宽列布局。详见 [TrackGrid、SplitButton 与 ShortcutRecorder](../../docs/grid-and-input.md)。
- EditableText 通过 Enter/F2 或按钮进入编辑，选中文件扩展名前的部分；Enter/Save 提交，Escape/Cancel 恢复。没有延迟重命名、双击或失焦提交。
- TokenField 支持标签添加/删除和最多 20 个过滤建议；Toolbar 支持单 Tab 停靠点的方向键导航。标签换行、弹层建议、工具栏溢出等仍缺失。

完整构造入口盘点为 `docs/compatibility/controls/ui.json`，逐项能力见 `advanced.json`；名称映射仅说明已有代码位置，不是完整对齐。`ui_controls_test.go` 覆盖取消、IME、只读/禁用、范围、像素所有权、编辑历史及状态回调等边界。

### 矢量图标

`Icon`、`IconButton` 和 `Painter.Icon` 接收 `IconSource`，支持文字主题色、描边宽度、DPI 和按钮交互状态。纯 Go SVG 解析器位于 `omniui/icon`，固定版本 Lucide 资源位于 `omniui/icon/lucide`。基础包通过接口使用图标，不依赖解析器或完整图标库；见 [图标用法](../icon/README.md)。

### 共用视觉层级与控件尺寸

新增 `Heading`、`Label`、`FontSize`、`FontWeight`、`Muted`、`CornerRadius` 和 `Size`。标题/正文/说明使用不同字号与字重，文字测量、换行、输入点击命中和 DPI 绘制使用一致的字体指标。字体对象由 Surface 缓存并在 Close 释放；字号按半 DIP 量化。Inter 的 400/500/600/700 分别使用 Regular/Medium/SemiBold/Bold，不合成字重；调用方提供的自定义 face 保持原有字号和所有权，不会被默认字体替换。

按钮尺寸为 24/32/36/40 DIP；Badge 为 20 DIP、12 DIP 文字和内容宽度，不再在 Column 中拉伸。菜单项圆角统一，Tabs 使用低对比轨道与选中表面，表格增加左对齐标题、稳定行高和轻量交替行背景。Field、Dialog、Alert、Empty、Item、计划/问卷和代码标题已接入文字层级。

键盘导航显示外扩焦点环，普通鼠标点击不再套重焦点框；输入框保留当前编辑边框。外环允许进入布局容器的内边距，但受卡片/弹层/滚动视口边界约束。弹层通过纯 Go 的有界柔和阴影与背景区分；不保留 Painter。相关测试见 `visual_style_test.go`，完整离屏预览由 Studio gallery 生成。

这是共用视觉层的改进，不是全部控件与 golet 的逐像素对齐声明。自定义绘制控件、完整系统字体发现、全部状态/动画、原生窗口与系统无障碍仍需后续验收。


## Maia 演示视觉基线

按只读参考 `ui/forma/theme.go`、`inputs.go`、`layout.go`、`navigation.go` 的尺寸与状态规则调整：Card 外边距 24、区段间距 24，CardHeader 间距 8、标题 16/500、说明 14，CardContent 间距 16；Field 间距 8、Form 间距 24；Tabs 内容 30 + 上下各 3、条目圆角 12。新增 CardHeader/CardTitle/CardDescription/CardContent/CardFooter 组合入口。

Maia 输入和 Outline 使用半透明 input 底色；按钮各变体有独立悬停色，禁用按钮使用半透明绘制，保留底层背景。默认与高 DPI 字体、文字测量和富文本使用同一 Inter 解析字体集合，500 使用真正的 Medium；这不是完整 CoreText 文字整形；系统字体字形回退见下文。

Studio 采用参考的 1040×840 逻辑画布、32 外边距、24 主间距，统一卡片章节及可滚动演示区，输入/按钮/Badge 同屏展示更多状态。`gallery -controls all` 现在包含所有可运行 Go 控件与绘制插件；CEF 浏览器是独立宿主，不作为 CPU gallery 绘制。

## 精确小数与通用树形数据

`DecimalInput` 使用 `math/big.Int` 精确步进，`Step` 的小数位数确定精度。支持上下限、千位分组、输入校验和方向键。按 Enter、Escape 或可编辑状态下失焦时，草稿恢复为最近有效值并补齐小数位。输入法组合期间不步进。外部 Value 更新会替换草稿。小数分隔符仍固定为英文句点。

`NumberInputParts` 与 `DecimalInputParts` 返回 `Root`、`Input`、`Decrease` 和 `Increase`。
`TimeInputParts` 返回 `Root`、`Hours`、`Minutes`、`Separator` 与 12 小时制下的 `Period`。
在 Mount 前分别设置样式，只挂载一次 Root。`Surface.FocusWithin(id)` 查询当前控件或其子项是否拥有活动焦点。
`Input` 和 `Textarea` 可调用 `InputMethodEnabled(false)` 关闭原生组合输入，保留键盘直接输入与粘贴。
需要软键盘的移动端请保留默认设置。代码编辑器使用 `CodeEditorOptions.NoInputMethod`。

`TreeOutline[K]`（避开既有 `Outline` 按钮样式常量）和 `OutlineTable[K]` 通过 ID、Label、Children 回调接受业务数据，按键保持展开和选择状态。支持父子与同级键盘导航、typeahead、禁用继承、独立展开按钮和激活回调；表格支持固定表头、固定/弹性列宽与自定义 Go 单元格。设置 OutlineOptions.RowHeight（至少 32 DIP）可启用固定行高虚拟化，Height 默认 280；自定义单元格必须适配该高度。仍需遍历展开层级以维护键盘导航；多选、拖拽和列排序/调整宽度仍未实现。

## 可复用的 RGBA 帧缓冲

持续绘制的原生宿主可用 `Surface.RenderScaledInto(dst, scale, face)` 复用调用方拥有的 RGBA 图像。目标必须从 (0,0) 开始、紧密排列，尺寸为 Surface 逻辑尺寸乘 scale 向上取整；每帧会完整重绘背景。须在上一个消费者读取完毕后、在 UI goroutine 调用，Surface 不保留目标；绘制回调报错时目标可能只完成部分绘制。需要持久快照时继续使用 Render/RenderScaled，二者仍返回独立图像。实测边界见 [性能记录](../../docs/performance.md)。

## 剩余高级控件的初步重写

- `VirtualList` / `GridView`：固定行高、仅构建可见窗口与 overscan、稳定业务键、键盘 Home/End/Page 与二维导航。滚动事件后需要重新构建并 Mount；GridView 的 Width 由宿主提供，变化时重建。变高内容与前插锚定请使用 `VariableList`。多选及拖拽仍由应用管理。
- `CodeEditor`：Go 语法着色、等宽字体、行号、Tab 缩进、换行继承缩进、上下行导航、查找、文本历史与 IME 组合隔离。Ctrl/Cmd+Tab 离开编辑区。无折行编辑可按需读取可见区并复用语法及括号索引。`SetSelections` 支持跨行多光标编辑，`ApplyEdits` 按快照原子应用修改。可选 [LSP 客户端](../plugins/lsp) 支持增量同步、补全、诊断、跳转、悬停、引用、格式化和显式指定的已打开文档之间的重命名。
- `RichTextEditor`：独立可编辑样式文档模型，选区粗体/斜体/代码/删除线，文字与格式共同撤销/重做，直接在带样式的正文中排版、选择和输入。样式链接与 HTML 片段可通过 [richclipboard](../plugins/richclipboard) 接入。详见[编辑器接入与验证](../../docs/editor-workspace.md)。
- `Timeline` / `AnimationTimeline`：显式单调时钟、暂停、seek、延迟、重复、交替、反向和共享播放头补间。`Surface.Advance` 驱动；不可见、停用或卸载后不计入暂停时间，不创建后台 goroutine。标签定位、完整 easing/spring 和 arrival 回调尚未实现。
- `Video`：独立帧像素所有权、时长播放、暂停/seek/循环、GIF 帧合成以及可取消的 VideoDecoder 加载接口。总解码像素限制 64 MiB。加载应在后台完成，再经 dispatch 交给 UI；当前预解码整个片段，没有音频、流式 decode-ahead 或通用编解码器。
- `WebView`：只承载明确创建的原生网页视图，其他控件仍由 Go 绘制。宿主实现 NativeWebView，调用 Surface.SyncNativeViews 应用布局和裁切，创建者负责最终释放，Surface 卸载/关闭负责隐藏。macOS 支持多实例 WKWebView 与矩形弹层遮挡。iOS 可选 mobilekit。桌面其他平台、透明混合、圆角和变换裁切仍待补齐。

新增行为测试见 `rewrite_controls_test.go`。真实 WebKit 加载、JS 读取与卸载验证：`CGO_ENABLED=0 go run ./examples/studio/cmd/webviewcheck`（macOS arm64，会打开一个窗口并自动关闭）。CPU gallery 不冒充原生 WebView 的渲染验证。

编辑器辅助控件另有 `DiffView`（逐行比较、切换视图、还原/撤销）、`GoToLine`（行号定位校验）和 `CompletionMenu`（候选过滤及快照校验插入）。状态由 UI goroutine 持有。语言服务通过可选插件接入。snippet、差异批注和补丁导入尚未实现。

## 表面层次与栅格加速（2026-11-12）

圆角填充批量写入完全覆盖像素，边框跳过空心内部；高 DPI 字体按当前比例复用并在切换或关闭时释放。原有独立图像所有权和 UI goroutine 约束不变。视觉基线已进一步采用下述 shadcn 预设：CardTitle 为 16 DIP/500，卡片保留轻边框。

可运行 `go run ./examples/control-showcase` 查看真实 Go 控件组合的明暗与键盘状态截图。[视觉与性能记录](../../docs/compatibility/controls/visual-performance.md) 说明基准、像素一致性测试和剩余限制；不宣称相对 golet 的 100 倍提升。

## shadcn 样式与组合控件

默认样式对应用户指定预设 `bbVJxYW` 的 Maia / Inter / Neutral。`ThemePreset(dark, StyleMaia, AccentNeutral, false)` 可选择 Maia/Nova/Lyra、Neutral/Blue/Violet 以及菜单的强调选中背景。`surface.SetTheme(theme)` 必须在 UI goroutine 调用，保留输入缓冲、选择和焦点，取消按压并释放旧字体缓存；自定义 face 的生命周期仍由调用方管理。Studio 演示顶部提供三项实时切换。

`DatePicker` 将 Calendar 与 Popover 组合，支持单日/范围选择、禁用日期、键盘打开、取消和焦点恢复。初始显示月份由调用方提供，不读取系统时钟。`DataTable` 支持文本筛选、稳定文本排序、分页、列显隐及跨页选择；每页最多 100 行、数据源最多 10,000 行，不隐式推断数字排序，也不是服务端表格。

完整的 66 项 shadcn 目录盘点及未实现行为见 [shadcn 审计](../../docs/compatibility/controls/shadcn.md)。这次覆盖共享绘制层并补充上述组合控件，不表示所有变体和平台行为已逐项对齐。

## 系统字体回退

默认 Inter 普通文本、各字重和富文本在缺字时延迟使用已安装的系统字体。macOS 查找 Arial Unicode / Hiragino Sans GB，Windows 查找微软雅黑 / 明体，Linux 查找常见路径的 Noto Sans CJK。测量与绘制共用字形选择，跨字体不应用 kerning；高 DPI 创建对应字号的字形。Latin 文本不会触发系统字体文件读取，字体解析在进程内共享，每个 face 的光栅资源随 Surface 关闭释放。系统字体不会复制或打包进应用。

此前“默认只支持 Latin、必须提供自定义 face 才能显示中文”的说明由此更新。缺少候选字体的机器仍需安装字体或提供自定义 face；这不是完整的系统字体发现、字重匹配、Unicode bidi 或复杂文字整形。macOS 已测试简繁中文、日文字形及 1×/2× 字号；Windows/Linux 候选路径尚待原生机器验证。

Markdown 共享的 `RichTextOptions` 新增 `LineHeight`（字号倍率）、`Align`（逐行左/中/右对齐）、`NoWrap`（为横向滚动测量完整行宽）及 `PreserveWhitespace`（保留代码缩进）。布局、绘制及链接指针命中使用相同的对齐后坐标，默认行为保持不变。


## 原生文本与增量状态（2026-11-14）

macOS Go 内容窗口通过 `NSTextInputClient` 处理 marked text、UTF-16 范围、提交、
取消和候选框坐标。`Surface.NativeText`、`EditNativeText`、`NativeTextRect` 与
`NativeTextIndex` 供 UI 线程上的原生宿主使用；普通应用仍使用 Input/Textarea。
输入法草稿是虚拟文档的一部分，提交前不进入文本缓冲和撤销历史。

`Surface.Accessibility` 的父节点与能力信息映射到 macOS 原生对象；按钮操作、
滑块调整、文本赋值/选择遵循现有控件校验。对象 ID 在挂载之间稳定，卸载后操作
失效。原生协议探针见 `examples/studio/cmd/inputcheck`。这不代表所有控件已通过
人工 VoiceOver 导航、朗读和通知验收。Windows UIA 与 Linux AT-SPI 的使用条件和验证结果见[桌面宿主说明](../../omniwindow/host/desktop-integration.md)。

CodeEditor 对 Go 代码维护逐行词法状态，编辑只重新分析受影响区域，跨行注释与
原始字符串状态收敛后复用后缀。索引按页复用，最坏情况下仍需分析
整个后缀。独立的 [LSP 客户端](../plugins/lsp) 可连接由应用指定的语言服务器。

树形控件可显式启用缓存：

```go
options := ui.OutlineOptions[string]{
    Incremental: true, Revision: modelVersion,
    ID: id, Label: label, Children: children,
    RowHeight: 32, Height: 320,
}
// 修改某个节点的孩子顺序或内容后：
state.Invalidate(parentKey)
// 替换根集合后：提高 Revision，或调用 state.Invalidate()。
```

展开状态 `Open` 自动追踪。局部失效仅获取对应子树；普通重建复用现有索引。
结构变化时仍复制扁平索引并验证唯一性，以保护旧挂载树的回调快照。
不开启 Incremental 时保持原来的自动全量读取行为。

## 可选 macOS 系统字体

应用可以在创建任何 Surface 之前调用 `UseSystemUIFont()`，启用本机安装的
PingFang SC（常规/中等/半粗）。返回值表示系统字体是否可用；不可用时继续使用
Inter 和原有字符回退。字体按 PostScript 名称识别，支持 macOS MobileAsset
目录，不能把 Apple 字体资源重新分发到安装包。

该设置作用于进程内所有后续 UI 字体测量和绘制，不能在 Surface 创建后动态切换。
代码区域保持等宽字体；苹方没有斜体，启用后斜体 UI 文本保持直立字体。
这仍是 Go 栅格化，不代表 CoreText 完整文字整形。

`ActionRow(id, label, action, children...)` 将非交互子控件组合成可点击行，
支持整行点击、键盘和无障碍按钮操作；使用主题表面及悬停色。不能嵌套按钮或输入框。

### Leading-icon menu rows

`MenuButton(id, label, source, action)` renders a leading icon and left-aligned
visible label as one Ghost button. The icon is vertically centered; RTL mirrors
its placement. `Size` preserves the natural text width, and the entire row uses
existing pointer, keyboard, focus and disabled behavior. Use this for sidebar
agent/contact actions instead of a separate Icon plus centered Button.
`menu_button_test.go` covers light/dark rendering, sizing, full-row activation
and disabled interaction. This does not change the existing control audit status.

Go 窗口的系统红绿灯由宿主负责。应用通过根包的
`ContentWindowOptions{MinWidth: ..., MinHeight: ..., WindowButtons:
&WindowButtonLayout{Left: 16, Top: 17, Spacing: 22}}` 配合
`TitleBarHidden` 启用原生按钮，不需要导入 purego/objc。
WindowButtons 仅在 macOS 隐藏标题栏时重排，恢复标题栏后返回原生位置。
位置单位为内容区 DIP，Top 从内容区顶边计算；nil 保持原先隐藏按钮的行为。

## 保留应用既有外观

应用可通过公开样式参数保留原界面，不必采用控件的默认外观：

- `Theme.FontFamily = "system-ui"` 在 macOS 使用原生系统字体与实际字重；代码/终端的 `FontFamily: "system-monospace"` 使用系统等宽字体。CoreText 提供字形指标、遮罩与中文回退，最终仍由 Go 画布合成；这不是完整字符串整形或所有输入源的验收。其他平台保留可用字体回退。
- `CodeEditorOptions.Appearance` 指定文档背景、行号、选区、光标、缩进线及 gutter/padding，采用无表单边框的文档外观。`HideStatus` 允许应用自行提供状态栏。Tab 显示与光标/命中/IME 共用列宽计算，源文本中的 Tab 保留。
- `Painter.StrokeEdges` 提供逐边边框；滚动容器也执行应用的 surface painter。`OverlayScrollbars` 与 `AutoHideScrollbars` 为显式选项，不改变通用滚动区默认值。
- `Modal` 提供无内置标题的模态容器，`Backdrop` 可自定义遮罩；应用组合标题与关闭按钮。`InputTextInset` 同时影响文字、光标和 IME 几何，避免仅修改绘制导致裁切。
- `CodeBlockState.CopyIcon` 可选择带无障碍名称与提示的图标复制按钮；nil 保留默认文字按钮。

原生字体缓存限制单个 face 的字形数量和遮罩内存；关闭 face 时释放本机字体资源。系统字体保持在用户机器上，不随应用重新分发。

### 文档展示与迁移交互回归

`SelectableText(id, label, buffer)` 显示无输入框装饰的只读文档文字，按字体和换行自动测量高度；调用方保留 `TextBuffer`，使重建视图后选择与复制仍有效。它支持比例字体、中文、明暗主题和跨换行拖选，避免把展示文字当作固定高度的 `Textarea`。文字分行仍按字形宽度处理，不代表完整复杂文字整形。

自定义标题栏的拖拽命中必须排除交互子控件；完整窗口事件验证与 `Surface` 控件测试分别进行。可见性或状态布尔值的断言不能替代原生鼠标、右键、键盘修饰键和窗口缩放验证。

`Canvas(...).InputMethod(buffer, caret)` 为终端等外部文本模型接入原生输入法：`buffer` 跨帧保留预编辑，`caret` 是画布内的候选锚点，画布负责绘制预编辑；确认后通过 `OnTextInput` 交付一次并清空临时文本。取消不交付。`OnPaste` 可单独处理剪贴板协议，防止把中文确认文本误作括号粘贴；未设置时粘贴仍走普通文本编辑路径。

自定义控件可以通过 `OnPointer` 接收带捕获的主指针事件，并通过 `OnCopySelection` 向原生剪贴板提供已提交的选择文本；这两个接口用于终端选区，不将终端屏幕内容伪装成可编辑缓冲区。

### 选择菜单和组合控件

- `NativeSelect(id, label, state, options, onChange...)` 与 `Select` 共用 `SelectState`。macOS Go 窗口的触发器由 Go 绘制，激活后使用 AppKit 菜单。自定义宿主可在 UI 线程安装 `Surface.SetNativeSelectPresenter`。返回 true 表示已处理（包括取消），返回 false 或未安装时使用 Go 列表。`Open` 仅记录 Go 弹层状态。原生菜单关闭时重新校验挂载状态和选项权限。
- `AvatarGroup("team", 2, AvatarMember{Name: "A. Chen"}, AvatarMember{Name: "N. Lee"}, AvatarMember{Name: "S. Kim"})` 展示两个头像和剩余数量。限制为 0 时显示全部成员。头像图像来自调用方，仅为显示的成员创建快照。
- `KbdGroup("shortcut", "Ctrl", "Shift", "K")` 组合快捷键键帽。ButtonGroup 默认相邻按钮共用接缝，调用 `.Gap(4)` 可以恢复分离布局。ToggleGroup 中方向键只移动焦点，Enter 或空格切换选项。Accordion 的方向键、Home 和 End 在可用标题之间移动。

[shadcn 对照记录及复测方式](../../docs/compatibility/controls/shadcn.md)

### 文档查找、补全与差异

`CodeEditorState` 的查找栏和程序调用共用 `FindOptions`。默认按字面量区分大小写。可组合
`IgnoreCase`、`WholeWord`、`Regexp` 和 `Within`。范围按从零开始的 rune 计数，采用左闭右开区间。
整词边界识别 Unicode 字母、数字、组合标记及下划线。匹配不会从字素簇或 CRLF 中间截断。
Go 正则中的锚点仍能看到整个文档，范围只过滤完整匹配。

```go
editor := &ui.CodeEditorState{
    Text: ui.NewTextBuffer("x-12 x-34"),
    FindOptions: ui.CodeFindOptions{Regexp: true},
}
count, err := editor.FindMatchCount("x-([0-9]+)")
if err == nil && count > 0 {
    _, err = editor.ReplaceAll("x-([0-9]+)", "item-$1")
}
```

主快捷键加 F 打开查找，加 Option/Alt 和 F 定位替换输入框，加 G 或 F3 跳到下一处，
配合 Shift 反向跳转。Esc 关闭。只读视图保留查找并隐藏替换控件。程序调用
`FindNext(query, backward)`、`ReplaceNext` 或 `ReplaceAll` 时，由调用方执行编辑权限检查。
正则替换支持 Go 捕获组展开。文档版本、范围或条件发生变化时会重建匹配索引。
替换在同一次撤销中提交，输入法尚未提交、无效表达式或超过 `TextBuffer.Limit` 时不做部分写入。
`Within` 在替换成功时更新为新范围。外部改动、撤销或切换文档后，应用应重新设置需要保留的范围。

`CompletionState.Begin` 捕获文档快照和默认替换区间。单个候选的
`CompletionItem.Range = &ui.CodeSelection{Anchor: start, Caret: end}` 可覆盖默认区间。
起止相同表示插入。通过 `BeginProvider` 接入语言服务时，服务负责整组编辑，包括
[额外导入和 UTF-16 转换](../plugins/lsp/README.md)。

`DiffState.RevertHunks(0, 3)` 可一次还原多个片段，索引须属于同一个当前差异，且不能重复。
`Undo` 和 `Redo` 以整次操作为单位。直接更换输入或调用 `SetText` 会清除旧历史。
`ToggleLayout` 切换并排与统一布局，并尽量保留滚动锚点。长行可横向滚动，行号保持固定。
大规模重复文本超出精确算法预算时，`Coarse()` 报告粗略区间。应用应在还原前提示用户。

### 大列表与绘制

- `Select` 和 `Combobox` 的 Go 弹层超过 32 项时仅构造可见行、少量预取行及需要保留焦点的行。
  支持方向键、Home、End、PageUp 和 PageDown。原地修改选项也会被识别，每次重建仍需比较输入。
  原生菜单的呈现由系统控制。未挂载行不会同时出现在辅助功能树中。
- 已挂载的固定高度 `VirtualList` 与 `VirtualTextList` 支持 `Surface.ScrollVirtualList(id, y)`。
  滚轮和 `ScrollTo` 也会更新范围。滚动过程中保留仍可用的行，数据或回调变化时重新构建并 Mount。
  自定义行应使用传入的 ID 前缀。变高列表和网格仍按原接口重建。
- `RichTextOptions.FocusLink` 可在一次 Mount 时聚焦指定的链接并显示所在片段。多次传入同一目标会重复定位。
  [Markdown 插件](../plugins/markdown/README.md) 使用它在脚注和引用之间往返。
- 文本缓冲区在输入有效且较大时可以共享初始字符串的底层存储。从较大字符串截取少量文本并希望立即释放
  大字符串时，调用方可在交给缓冲区前使用 `strings.Clone`。快照及撤销历史也会保留被引用的内容。
- `TextSnapshot.WriteTo(w)` 流式写出 UTF-8 内容并保留换行符。保存到文件时可配合
  `bufio.Writer` 并检查写入及 Flush 错误。`Slice` 返回的字符串可能引用原文。

### 源行标记与滚动概览

`CodeEditorOptions.Gutter`、`DiffState.OldGutter` 和 `DiffState.NewGutter` 接受
`*LineGutter`。按各自文档的零基源行号索引。折行只显示首行的标记，折叠行和组合输入期间的
编辑器标记不参与交互。每次构建会复制标记表，源文件变化后由应用更新行号。
只给可见行创建控件。带标签的标记提供提示和辅助功能名称。传入 `OnClick` 后，
空白行也支持点击，焦点所在的列用上下键移动到相邻的可见行，回车或空格触发操作。

```go
bookmarks := &ui.LineGutter{Marks: make(map[int]ui.GutterMark)}
bookmarks.OnClick = func(line int) {
    if _, ok := bookmarks.Marks[line]; ok {
        delete(bookmarks.Marks, line)
    } else {
        bookmarks.Marks[line] = ui.GutterMark{Label: "Bookmark"}
    }
}
// 在 View 中复用 bookmarks 和 editor，避免重建状态。
view := ui.CodeEditor("source", editor, ui.CodeEditorOptions{Gutter: bookmarks})
```

可指定 `GutterMark.Icon` 与 `Color`，默认绘制圆点。行标记使用 `<滚动区 ID>/gutter/`
前缀。独立的 `ScrollArea.ScrollMarks`、`CodeEditorOptions.ScrollMarks` 与
`DiffState.ScrollMarks` 接受 `[]ScrollMark`，按完整内容高度的 0 到 1 比例标记位置或跨度。
`DiffView` 与 `DiffReview` 默认把新增、删除和修改标在同一条竖向滚动条，切换布局重新对齐。
设置 `HideOverview` 可隐藏自动标记。应用标记显示在其上层，滚动条仍可点击、拖拽。
