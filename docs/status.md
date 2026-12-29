# OmniGo 当前能力与支持状态

更新于 2026-12-29（UTC）。本文是当前能力状态的唯一汇总入口。docs/compatibility 和 validation
中的带日期记录是历史证据，不覆盖本页。实现变化时同时更新本页与对应验收记录。
CLI `doctor` 输出的是当前构建启用的后端和本机工具检查，不等同于以下实机验收。

OmniGo 为 developer preview，API 尚未冻结。主验收平台为 macOS arm64。
“已实现”“构建通过”“原生探针通过”“人工验收”是不同层级，不能互相替代。

## 平台与界面

| 能力 | macOS arm64 | macOS amd64 | Windows amd64/arm64 | Linux amd64/arm64 |
| --- | --- | --- | --- | --- |
| CGO_ENABLED=0 默认目标 | 已构建 | 已构建 | 已构建 | 已构建 |
| 根包 Go 内容窗口 | AppKit，原生运行证据 | 已实现，未实机验证 | 默认 Win32，主子窗口探针通过 | 默认 X11，arm64 容器 Xvfb 生命周期通过，amd64 待运行 |
| 底层软件窗口 | AppKit | AppKit，未实机验证 | Win32，焦点与调整大小通过 | X11，arm64 Xvfb 主窗及子窗通过 |
| Web 主窗口 | WKWebView，原生探针通过 | WKWebView，未实机验证 | 可选 WebView2，页面交互通过 | 可选 GTK4/WebKitGTK6，arm64 Xvfb 沙箱内 JavaScript 和 Unicode HTTP 回显通过 |
| Go 布局内 WebView | WKWebView 多实例、导航、脚本取消、矩形弹层遮挡、表单和滚动保活探针通过 | 已实现，未实机验证 | 可选 WebView2，arm64 双子窗口、脚本结果与销毁取消通过 | 可选 WebKitGTK6，arm64 X11 双子窗口、脚本结果与销毁取消通过 |
| 原生 unary/batch RPC | WK message/reply，探针通过 | 已实现，未实机验证 | WebView2 message/reply，探针通过 | 未实现，使用 HTTP |
| Go 控件原生 IME | NSTextInputClient，真实事件探针通过 | 未实机验证 | IMM 插入点和候选区域读回通过，中文输入法待人工验收 | arm64 X11 + Fcitx 5 拼音内联预编辑、取消与提交探针通过 |
| 高 DPI 和尺寸 | AppKit 原生缩放 | 未实机验证 | GoWindow 支持每屏 DPI，240 DPI 窗口与输入探针通过 | X11 使用像素坐标，arm64 JWM 焦点及调整大小通过 |
| Go 窗口图标 | AppKit | 未实机验证 | Win32 大小图标句柄读回通过 | X11 多尺寸属性，arm64 Xvfb 通过 |
| 系统剪贴板 | NSPasteboard，命名板通过 | 未实机验证 | Win32，待实机 | X11 CLIPBOARD，arm64 跨进程与大文本分块通过 |
| Go 控件系统读屏 | NSAccessibility，协议探针通过；人工 VoiceOver 待验收 | 未实机验证 | UIA 服务端，arm64 系统客户端探针通过 | AT-SPI，arm64 独立 D-Bus 客户端通过注册表发现与操作探针 |

Windows 验证均在 Parallels 的 Windows 11 ARM64 上进行，含 ARM64 原生程序与 x64 兼容模式程序。实际显示器报告 240 DPI。其余缩放切换使用模拟消息，原生 x64 硬件和物理跨屏待验收。详见[验证记录](validation.md)。

Windows 和 Linux 的 Go 主窗口不需要 Web 构建标签。Linux 需要 libX11.so.6 和 DISPLAY，Wayland 会话需要 XWayland。
Windows Web 后端需 `omnigo_webview2` 构建标签、匹配架构的 WebView2Loader.dll 和
Evergreen Runtime。Linux Web 后端需 `omnigo_webkitgtk` 标签、GTK4/WebKitGTK6 库及显示环境。
Windows 和 Linux 的 Go 内容窗口可用相同标签嵌入独立页面，Linux 嵌入依赖 X11、Xext 和可用的 WebKit 沙箱环境。
嵌入页面没有 Web 主窗口的原生 RPC 通道。详情见[桌面嵌入与辅助功能探针](../omniwindow/host/desktop-integration.md)。
UIA 和 AT-SPI 已验证控件发现、几何、焦点、禁用状态、按钮操作与中英文文本读写。
Windows x64 兼容模式下复测了双页面、UIA 和 D3D11 WARP。Linux amd64 仅交叉构建，Narrator、NVDA 和 Orca 人工导航待验收。
静态资源、事件订阅和流式请求仍通过 HTTP 提供。

## 移动端（新增实验路径）

| 目标 | 构建产物 | 本地运行证据 |
| --- | --- | --- |
| iOS arm64 模拟器 | ad-hoc .app | iOS 模拟器首帧、UIKit 组合输入、中文渲染及 WKWebView 可见性通过 |
| iOS arm64 真机 | 未签名 .app | 未做设备签名/安装验收 |
| Android arm64 | SDK 35 清单、开发签名 APK | API 35 ARM64 模拟器首帧、输入、系统 WebView、前后台和电量读取通过 |
| Android amd64 | 开发签名模拟器 APK，已构建/校验 | 原生模拟器 CI 已配置，尚未运行 |

使用 `omni init --template mobile`、`omnigo.RunMobile` 和 `omni mobile build`。
仅移动原生宿主启用 cgo，桌面依然 CGO_ENABLED=0。iOS 模拟器验证了可选
[mobilekit](../omniui/plugins/mobilekit) 的 WKWebView 与 Go 控件混排。
Android 已接入系统 WebView 和 EditText。两个移动平台的 GL 验收均为软件驱动，系统读屏及真机交互仍待验证。详见 [原生验收](native-acceptance-2026-12-23.md)。
另有 [Go/WASM 示例](../examples/wasm-counter)，Chrome 实测 WebGL 2 纹理显示与 Canvas 2D 回退。

## 控件与性能

- 桌面 Go 主窗口和子窗口默认启用[GPU 控件后端](../omniui/baseui/gpu)，覆盖控件形状、线条与图表、阴影、图片及文字遮罩合成。macOS arm64 的 Metal 与 OpenCL 通过控件像素对照，AppKit 窗口使用 Metal 验证。字形和 Go 着色函数仍在 CPU 采样，macOS 自动选择的 Metal 设备将普通窗口帧提交给 CAMetalLayer，保留上一帧合成结果并重算变化分块的包围矩形。使用三组输入缓冲和异步提交，回收使用中的槽、读回和关闭时才等待。截图屏障、离屏和无法获取 drawable 的帧保留 RGBA 路径。自动管理的设备支持提交失败后 CPU 回退、后续绘制重试和 30 秒空闲缓冲回收。设备丢失通过注入错误验证，未模拟物理拔卡。Windows 11 ARM64 虚拟机上验证了 D3D11 + DXGI 双缓冲直呈、清理后重建和硬件设备/WARP 的控件像素。Linux ARM64 临时虚拟机在 Alpine 3.22、Xvfb、Mesa 25.1.9 软件渲染下通过 EGL + OpenGL 4.3 直呈、控件像素和清理后重建测试。Windows 和 Linux 均保留位图回退，物理 GPU 仍待验证。见[GPU 后端说明](../omniui/baseui/gpu/README.md)。
- [统一着色器](../omniui/baseui/shader) 和受限的玻璃材质路径已在 Metal、OpenCL、D3D11 和 Linux Mesa 上进行像素对照，详见[材质基准](../omniui/baseui/gpu/benchmarks/materials.md)。
- 86 个参考目录项仍为 partial。历史审计与本次 [MyGo 同机对比](compatibility/mygo.md)分别记录，基准领先不会自动提高控件完成度。
- 长选项列表按可见范围创建选项。自定义虚拟列表可用 `ScrollVirtualList` 保留仍然可见的行。固定结构支持[绑定文本、尺寸、禁用状态和数值](window-state.md)。
- 编辑器支持查找、替换、行标记和滚动条标记。Diff 支持按组恢复和双侧标记，超出精确计算预算时会标出粗粒度结果。快照可用 `WriteTo` 流式写出。LSP 补全可为每个候选项指定替换范围。
- 终端增加隐藏文本过滤和显式链接激活。Markdown 支持从脚注返回多处引用。数字、小数和时间输入可单独配置组成控件。
- 文本已有持久化 rope、按需物化、字素移动与删除、组合输入和增量词法高亮。
  普通无折行编辑可复用视觉行与语法索引，全文回调、复杂折叠等仍有额外开销。
  编辑器支持混排视觉光标、跨软折行的段落重排、多选区、行内富文本、可选联写整形和 LSP 跨文档重命名。见[编辑器测试](editor-workspace.md)。
- 树支持可选增量索引与局部 Invalidate；结构修改仍复制扁平数组。
  可选 `VariableList` 支持变高测量和滚动锚定。绑定刷新、流式 Markdown、
  多实例 WebView 和原生媒体的边界见[本轮优化与验收](optimization-2026-12-22.md)。
- 系统输入/读屏探针不替代所有输入源、VoiceOver 人工导航及每个控件行为验收。

专项缺口保留在 [控件审计](compatibility/controls/README.md)；测量范围见
[性能记录](performance.md)，原生证据见 [验证记录](validation.md)。

## 应用开发与交付

| 流程 | 当前可用 | 边界 |
| --- | --- | --- |
| `omni init --template go`（默认） | Go 内容窗口、独立状态、图标、omnigo.json | 新项目默认启用 `goOnly`，保留调试符号。macOS 默认 arm64，Windows/Linux 使用本机架构，无需 Node |
| `omni init --template webview` | 嵌入静态 HTML 的桌面工作区、图标、omnigo.json | Windows/Linux 自动选择 Web 后端标签，另需运行库。示例本地交互，无 RPC，无需 Node |
| `omni init --template browser` | TanStack/React/TypeScript、标准 SDK、Go HTTP 服务 | 前端构建需要 Node 24+ 和 npm。运行 `omni generate -package ./app -out ui/src/lib/generated.ts` 只需 Go |
| `omni doctor` | 自动读取配置的 toolchain；也可显式选择 go/web/studio | 检查工具/库存在，不启动原生窗口；无配置默认 go |
| `omni dev` | 按文件元数据跳过未变内容，成功重建时同步更新启动参数和监视路径 | Windows 使用 Job Object。仍为轮询和进程重启，未集成前端 HMR |
| `omni build` | CGO_ENABLED=0、准备步骤、暂存后发布可执行文件 | 跨编译不代表目标平台可运行 |
| `omni package` | macOS .app 和 DMG、Windows NSIS、Linux Debian 包，支持[按平台筛选文件关联、URL 协议和额外资源](distribution.md#open-documents-url-schemes-and-resources) | macOS 通过 `OnOpenFiles`、`OnOpenFile` 和 `OnOpenURL` 接收事件，Windows 和 Linux 通过启动参数接收。签名和公证按需启用，CEF 另行打包 |
| 更新器 | 签名验证、增量补丁、单文件/.app 安装、恢复/回滚、重启确认 | 应用负责更新入口和业务健康检查，见[更新器](../omniui/plugins/updater) |

完整起步流程见 [应用开发](getting-started.md)。本地开发使用 `--framework`，
固定可访问的发行版使用 `--framework-version`。工作区新增 API 需要包含这些改动的版本。
Windows 11 ARM 虚拟机已验证 ConPTY 和开发重启的独立测试。Windows 和 Linux 安装与桌面体验仍待验收。

## 工程质量与发布边界

- `scripts/check.sh` 是完整本地检查入口：Go 测试、vet、race、SDK 测试、六个默认
  目标与四个可选 Web 后端目标构建。scaffold 测试包含独立模块消费/构建验证。
- `.github/workflows/check.yml` 自动执行完整检查、真实浏览器模板构建、两个桌面
  模板的 macOS .app/DMG 打包及复制后可见窗口/嵌入资源探针。`native-desktop.yml` 单独执行原生探针。
- 新增工作流尚未取得远程执行结果，不能记录为 CI 已通过或 Windows/Linux 已验收。
  仓库分支保护是否要求这些检查由托管平台配置决定，本地文件不建立分支保护。
- 框架采用 [MIT 许可](../LICENSE)。[桌面研发计划](desktop-roadmap.md)记录 API 兼容策略、平台缺口和发布条件。
