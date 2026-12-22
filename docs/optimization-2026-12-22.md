# OmniGo 性能优化与验收

2026-12-22 · OmniGo 基线 `b00c5bd` · Apple M2 Max · macOS arm64

后续进展见 [2026-12-23 原生验收与性能记录](native-acceptance-2026-12-23.md)。下文保留本轮基线和当时尚未解决的问题。

本轮优先解决编辑和滚动时能复现的问题，再把桌面工具、媒体和移动能力接入公开 API。方法参考 [Poteto Mode 性能手册](https://github.com/cursor/plugins/blob/main/pstack/skills/poteto-mode/playbooks/perf-issue.md)。先记录相同负载的 CPU 与分配热点，再减少重复计算和分配，最后复查行为和原生路径。下表比较 OmniGo 优化前后的表现，结果仅适用于所列场景。

## 可重复的结果

Go 1.26.6，`CGO_ENABLED=0`。每轮 500 ms，报告五轮中位数。B/op 是每次操作累计分配的字节数，含基准循环内的临时对象，不等于进程常驻内存。绑定行的左右列使用同一工作树提供的两种模式。其余行比较优化前后版本。

| 操作 | 原路径 | 新路径 | 分配量变化 |
| --- | ---: | ---: | ---: |
| 3,000 行中更新可见标签，含 800×600 CPU 整帧重绘 | 14.318 ms | 1.419 ms | 25,647,626 → 3,604 B |
| 仅执行同一标签的状态修改和刷新 | 12.994 ms | 86.49 ns | 约 25.64 MB → 0 B |
| 10 万行 Go 代码等长替换，构造并测量编辑器 | 18.379 ms | 15.883 µs | 24,215,474 → 45,340 B |
| 10 万行缓冲末端左右移动一次，反复命中缓存 | 4.215 ms | 20.73 ns | 0 → 0 B |
| 混合文字和 emoji 以 260 DIP 折行 | 4.214 ms | 0.137 ms | 334,641 → 80,511 B |
| 250 段 Markdown，连续 8 次构建 | 2.778 ms | 1.481 ms | 5,129,388 → 2,137,136 B |
| 100 组已闭合代码块后流式追加，连续 8 次构建 | 5.665 ms | 1.591 ms | 11,811,831 → 2,549,280 B |
| 390×844 移动画布，2 倍像素密度 | 0.900 ms | 0.793 ms | 5,276,037 → 15,512 B |

- [标签刷新和整帧原始结果](benchmarks/label-frame-2026-12-22.txt)中，原路径每次重建 3,000 行，绑定路径重建 0 行。标签在滚动区内可见。整帧测量包含复用目标缓冲的 CPU 绘制，未包含系统合成、原生事件派发和显示器呈现。纳秒级结果仅适用于布局不变的属性更新。
- [编辑器基准和采样](benchmarks/editor-2026-12-22.txt)使用重复 Go 源码，关闭自动换行，在第 10 个偏移处交替替换。省去未变化的折叠、括号和视觉行处理，按需生成完整字符串。另测了 1 万、10 万和 100 万行的插入加退格。传出全文、编辑长单行、跨行词法变化、折叠和换行可能显著增加成本。未包含绘制、系统输入法及用户回调。
- [交替运行记录](benchmarks/input-stream-mobile-2026-12-22.txt)和[采样摘要](benchmarks/profiles-2026-12-22.txt)覆盖长文本、代码围栏和移动缓冲。移动端数据来自 Mac 上的离屏模型，不含手机 GL 上传和设备能耗。主要改善在于同尺寸帧不再重复申请整张位图。
- [网格对照](benchmarks/track-grid-2026-12-22.txt)记录相同标签与边界下两种布局的构建和挂载成本。此结果不覆盖所有跨列、换行和自适应组合。

## P0 交互与大文档

1. 使用 [窗口信号绑定](window-state.md) 中的 `RetainOnBindingChange`，并在叶节点声明 `BindText`、`BindValue` 或 `BindDisabled`。框架在挂载时订阅，卸载时退订。布局依赖变化时可重新布局。结构或非绑定属性同时改变时调用 `Invalidate`。默认窗口仍兼容原有构建方式。
2. [TextBuffer](../omniui/baseui/text.go) 以扩展字素簇处理光标、退格和删除。用组合重音、肤色、旗帜、家庭 emoji、CRLF、韩文和中文覆盖编辑、撤销、只读、组合及命中。对外保留 rune、UTF-8 字节和原生 UTF-16 各自的偏移约定。[typeset](../omniui/plugins/typeset) 对独立段落执行 OpenType 整形、双向布局和命中。辅助技术与双向文字编辑的所有场景尚未统一。
3. [VariableList](../omniui/baseui/variable_list.go) 按估值和稀疏高度差定位可见行。为前插历史提供稳定 `Key` 与反查 `IndexOf`，并递增 `Revision`。宽度或离屏图片高度变化也要递增版本。追加默认保留已测高度。`FollowTail` 只在原来位于末尾时跟随。百万行测试检查测量数、锚点、尾部及超高行键盘跳转。
4. [Markdown](../omniui/plugins/markdown) 保留能确认边界的段落、标题和已闭合代码围栏。歧义语法退回重新解析，不能保证每次只处理新增字节。含自定义行为时关闭控件缓存，避免旧回调继续生效。跨块选择及未完成语法的修复仍有限。

## P1 桌面工作区与交付

- [TrackGrid、SplitButton 与 ShortcutRecorder](grid-and-input.md) 提供跨行列布局和按键录制。macOS 原生探针验证了应用收到的组合键、下拉菜单和焦点返回。系统截留的按键无法据此确认。
- [嵌入网页](../omniwindow/host/README.md)可用 `ContentWindowOptions.WebViews` 或在窗口就绪后的 UI 回调中调用 `env.NewWebView`。保留同一个 `page.State()` 以切换显示，最终移除时调用 `page.Destroy()`。macOS 实测双页、遮挡掩码、表单值、滚动位置、关闭取消和重复释放。矩形遮挡不处理半透明混合和任意变换。Windows/Linux 仍缺 Go 布局内嵌入。
- [OmniWeb](omniweb.md) 支持生成类型化流契约，macOS 主 WKWebView 新增标题栏 CSS 变量和显式拖动区。原生测试覆盖边距变化、重载、事件来源和排除区。实际鼠标拖动与全屏切换还需人工验收。
- [文稿](../omniui/plugins/document)提供修改状态、保存、另存、外部冲突检测、恢复副本和关闭策略。应用负责轮询、自动保存调度与提示。[检查器](../omniui/plugins/automation) 可通过私有 Unix socket 定位多个窗口、执行控件动作、采集截图。尚未覆盖系统菜单、DOM 和动画稳定判断。
- [打包](distribution.md)支持固定框架版本、Windows 进程管理、NSIS、Debian 和可选发行签名、公证。[更新器](../omniui/plugins/updater)加入签名差量包、重建校验与恢复。独立项目已产出 ad-hoc .app、DMG、NSIS 和 deb。没有使用发行凭据，未向 Apple 提交公证。一次程序修改实测全包 14,868,354 B，差量 11,924,484 B，重建逐字节一致。应逐个发行版比较体积。
- Windows 11 ARM 虚拟机通过了开发重启时替换程序、对话框结构及取消测试。通过 [ConPTY 实测](benchmarks/conpty-2026-12-22.txt)发现并修复了两个问题，分别是父进程重定向导致的无效输入句柄和取消时的关闭阻塞。ARM64 和经兼容层执行的 x64 程序各完成三轮输入、调整尺寸、退出与取消。Windows 和 Linux 对话框仍需交互验收。Windows UIA、Linux AT-SPI、各平台完整菜单托盘与系统读屏验收仍有缺口。

## P2 创作、媒体与设备

- 富文本支持链接和格式撤销，可接入 [HTML 片段剪贴板](../omniui/plugins/richclipboard)。当前仍是编辑和预览分离。完整所见即所得、复杂表格和内嵌对象仍待补齐。
- [Motion](../omniui/plugins/motion) 的 macOS AVFoundation 路径连续十轮验证中途取消保留旧文件、导出 30 帧静音 H.264 MP4、在 0.5 秒处解码并检查颜色和尺寸。音视频混流和连续播放不在该测试内。
- [Go/WASM](../examples/wasm-counter) 在 Chrome 验证点击、输入、中文字体回退和缩放。Go 控件由 CPU 栅格化，WebGL 2 上传纹理并支持片元后处理，无 WebGL 时可用 Canvas 2D。桌面各 GPU 后端尚未统一用户着色器，玻璃折射仍由 CPU 采样。
- [移动端](mobile.md) 在 iPhone 15 Pro 模拟器中运行独立生成应用，验证 Go 首帧及 [WKWebView 与 Go 控件混排](../omniui/plugins/mobilekit)。设备触觉、系统剪贴板、Android 新路径、移动系统输入法、读屏和真机功耗仍待验证。

## 复测

```sh
sh scripts/check.sh
CGO_ENABLED=0 go test ./apptest -run '^$' -bench '^BenchmarkLabel(Frame|Refresh)3000$' -benchtime=500ms -benchmem -count=5
CGO_ENABLED=0 go test -p 1 ./omniui/baseui ./omniui/plugins/markdown ./omniwindow/mobile -run '^$' -bench '^(BenchmarkLongCursor|BenchmarkWrapMixed|BenchmarkStreamingCode|BenchmarkMobileCanvas|BenchmarkMarkdownStreamingView|BenchmarkEditor100KEdit)$' -benchmem -benchtime=500ms -count=5
CGO_ENABLED=0 go run ./examples/studio/cmd/webviewcheck
CGO_ENABLED=0 go run ./examples/webview-smoke -titlebar
OMNIGO_NATIVE_VIDEO_TEST=1 CGO_ENABLED=0 go test ./omniui/plugins/motion/export -run '^TestNativeVideo$' -count=10
```

后面三条为 macOS 原生探针。脚本覆盖 Go 测试、vet、竞态检测、SDK、WASM 示例、六个桌面目标、四个可选 Web 后端目标及生命周期示例。交叉构建通过不能替代原生安装和输入。使用独立模块对公开 API 另做了消费验证，包括拉丁字母、阿拉伯语和希伯来语混排、列表、Markdown、文稿和宿主能力。
