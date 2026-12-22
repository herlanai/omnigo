# OmniGo 原生验收与性能记录

2026-12-23，基于 [12 月 22 日的性能基线](optimization-2026-12-22.md)复测。耗时来自同一台设备上 OmniGo 优化前后的对照，结果仅适用于下文列出的工作负载和测量范围。

## 桌面宿主

| 平台 | 本轮实际运行 | 验收边界 |
| --- | --- | --- |
| macOS arm64，M2 Max | 独立 Go 模块、编辑器、clangd、Metal、OpenCL、本地签名的应用和 DMG | 未使用正式发行凭据 |
| Windows 11 ARM64，Parallels | WebView2 双页面、独立 Web 主窗口、页面销毁取消、UI Automation、D3D11 窗口直呈及离屏像素、WARP | 另在 x64 兼容模式测过双页面、UIA 和 WARP。尚未覆盖原生 x64 机器与物理显卡 |
| Debian 13 arm64，Linux 虚拟机 | X11、Xvfb、JWM、D-Bus、启用沙箱的 WebKitGTK 6、AT-SPI、Fcitx 5 拼音、xclip、EGL 与 llvmpipe | Linux 用户态和内核内真实运行。未验证原生 Wayland、Linux amd64 运行与物理显卡 |

两种嵌入后端都验证了两个页面各自返回不同的脚本结果，以及销毁期间取消任务。独立 Web 主窗口另测了 JavaScript、Unicode HTTP 往返和退出。Windows 需要 `omnigo_webview2` 与匹配架构的加载器，Linux 需要 `omnigo_webkitgtk` 和 X11。嵌入页没有主窗口的原生 RPC。见[运行条件、示例及测试命令](../omniwindow/host/desktop-integration.md)。

Windows 系统 UIA 客户端与 Linux 独立 AT-SPI 客户端均验证了控件发现、位置、焦点、禁用按钮和中英文文本读写。Linux 另测了中文选区读回、内联和服务端预编辑模式、拼音取消和提交，以及剪贴板互操作。仍需 Narrator、NVDA、Orca 人工导航、跨屏 DPI 和网页与 GPU 窗口组合验证。

## 编辑器

- 代码和行内富文本共享字素边界、命中、绘制和 IME 几何。软折行保留段落层级，方向覆盖、数字混排、行末空白及视觉移动有定向测试。Unicode 17 标量测试通过 91,707 条字符用例与 770,241 组方向组合。固定依赖版本及复现方式见[编辑器记录](editor-workspace.md)。
- 代码编辑器支持多光标、按选区粘贴、跨行编辑和成组撤销。富文本直接在正文内编辑字重、斜体、链接等行内样式。表格和嵌入对象仍缺失。阿拉伯语联写依赖应用提供字体和可选整形器。
- [LSP](../omniui/plugins/lsp) 通过真实 clangd 测试。跨文件重命名在独立模块中对 C++ 头文件和源文件连续运行三次，校验了更名、各自撤销和磁盘原文。仅接受显式提供的已打开文档。未支持任意文件操作、代码操作、语义令牌或 snippet。

## 绘制与性能

采用[性能手册](https://github.com/cursor/plugins/blob/main/pstack/skills/poteto-mode/playbooks/perf-issue.md)中的复现、采样、单项改动和复测流程。以下为中位数。编辑器每轮含两次替换、两次挂载与两次 CPU 绘制，富文本由独立预览改为行内编辑，画面存在变化。Metal 测试含同步读回，未计入显示器呈现。

| 场景 | 基线 | 复测 | 轮数 |
| --- | ---: | ---: | ---: |
| 300 行混排，代码 | 376.847 µs | 310.482 µs | 3 |
| 300 行混排，行内富文本 | 5.305 ms | 0.497 ms | 3 |
| 300 行混排，多行输入 | 4.607 ms | 0.511 ms | 3 |
| 10 万行无折行，单次替换与测量 | 15.042 µs | 12.692 µs | 3 |
| Metal 800×600，玻璃 | 9.987 ms | 1.178 ms | 5 |
| Metal 800×600，波纹回调迁移至表达式 | 12.679 ms | 0.789 ms | 5 |

[着色器表达式](../omniui/baseui/shader)在 Metal、D3D11、EGL/OpenGL 4.3 和 OpenCL 共用同一组指令。玻璃可在设备端读取背景。CPU 回退可用，但波纹表达式在 CPU 上比手写回调慢，实测为 27.102 ms 和 14.355 ms。详见[材质测试和像素差异](../omniui/baseui/gpu/benchmarks/materials.md)与[编辑器基准原始记录](benchmarks/editor-workspace-2026-12-23.txt)。

## 移动端

[独立示例](../examples/mobile-integration)通过系统页面完成标记和屏幕颜色检查，避免将页面已加载误判为页面可见。构建与运行步骤见[移动文档](mobile.md)和[移动 CI](../.github/workflows/mobile.yml)。

- Android 35 arm64 模拟器通过系统 WebView、EditText、前后台恢复和电量读取。GLES 的实际驱动是 SwiftShader。arm64 与 amd64 开发 APK 均通过签名和 16 KiB 对齐检查，amd64 未在本机运行。Android WebView 面向应用自有 HTML，禁用脚本、网络和文件访问。
- iPhone 15 Pro 模拟器通过 WKWebView、中文和混合字符显示，另用 UIKit 预编辑与提交序列验证收到「你」及「你好😀」。使用 Apple Software Renderer。模拟器报告未知电量。已构建未签名的 iOS arm64 设备包。
- 宿主复用 Go RGBA 画布并直接上传实际尺寸纹理。以 1079×1919 为例，每次全帧上传由补齐到 2048×2048 的 16,777,216 字节降至 8,282,404 字节。该计算只说明提交数据量。macOS 上 390×844、2× 的画布基准中位数为 0.744 ms，不能换算为手机帧率。
- 控件仍以 CPU 栅格化、GLES 呈现。没有连接可用的 Android 或 iOS 真机。物理 GPU、热降频、功耗、触觉反馈、分享面板、系统读屏和多语言软键盘还需设备验收。[设备服务](../omniui/plugins/mobilekit)将异步请求和实际执行结果分开说明。

## 回归与发行

`sh scripts/check.sh` 包含 Go 测试、Unicode 语料、vet、竞态检测、40 项 SDK 测试、WASM、六个桌面目标和四个可选 Web 构建。原生运行结果另见[日志摘录](benchmarks/native-acceptance-2026-12-23.txt)。使用以下命令可复测本机的字体、语言服务和移动画布。

```sh
export OMNIGO_TEST_EDITOR_FONT=/System/Library/Fonts/Supplemental/Arial.ttf
export OMNIGO_TEST_CLANGD="$(xcrun --find clangd)"
go test -race -count=2 ./omniui/baseui ./omniui/plugins/typeset ./omniui/plugins/lsp
CGO_ENABLED=0 go test ./omniwindow/mobile -run '^$' -bench 'Benchmark(InputChange|MobileCanvas)$' -benchmem -count=3
```

独立验证应用 OmniGo Validation 0.1.4 在本机执行 ad-hoc 签名。检查了 arm64 架构、签名完整性、DMG 校验和、图标和 Applications 链接。从只读挂载点复制到临时安装目录后，移除开发工具搜索路径，确认窗口启动、编辑器聚焦并正常退出。

[正式发行流程](distribution.md)已加入签名身份唯一性和公证工具预检。本机有效的 Developer ID Application 身份数量为零。没有指定产品发行版本和 notarytool 钥匙串配置，没有向 Apple 上传应用或 DMG。正式发行仍需对目标应用完成签名、提交、装订票据和独立安装验收。
