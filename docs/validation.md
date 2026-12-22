# 初始验证记录

> 本文保留按日期的历史过程与证据；旧条目中的“当前/尚未”仅指当批次。最新能力以 [当前状态](status.md) 为准，历史缺口的关闭需要后续证据。


日期：2026-11-11。环境：Apple M5，darwin/arm64，Go 1.26.2。

本次使用 `GOCACHE=/tmp/omnigo-go-cache`，避免受限环境下默认缓存目录的写入限制。

| 检查 | 结果 |
| --- | --- |
| `go test ./...` | 通过 |
| `go vet ./...` | 通过 |
| `go test -race ./...` | 通过 |
| `CGO_ENABLED=0 go build ./...` 跨平台 | darwin、linux、windows 的 amd64/arm64 六个目标通过 |
| `go run ./examples/lifecycle` | 启动/调用/差分/虚拟范围/清理完整执行 |
| `FuzzDiff`，5 秒预算 | 655,708 次执行，通过 |
| `FuzzRequest`，5 秒预算 | 1,104,223 次执行，通过；包含收尾实际约 6 秒 |
| 参考清单工具 | 确定性输出、排除实现体与依赖目录的测试通过 |

原始微基准见 [核心基准](benchmarks/core-darwin-arm64.txt)。该记录是在上述验证结束后单独执行三轮产生的初始数据，没有参考框架对照，不包含 UI 渲染或桌面应用耗时。

没有执行真实窗口、GPU、IME、无障碍、WebView、安装包或升级验证，因为这些能力尚未实现。Linux/Windows 结果仅为交叉编译，不能解释为实机兼容性验收。

## OmniWeb 增量验证

同日新增 OmniWeb v1、TypeScript SDK、静态资源宿主和默认模板后，重新执行完整检查脚本：Go 单元测试、vet、race、六目标交叉编译与 4 项 Node SDK 测试全部通过。

- HTTP 测试验证 Host/Origin 拒绝、媒体类型、请求大小、版本、未知字段、重复批量 ID、执行前校验、取消、错误信息脱敏与 SPA 回退边界。
- `FuzzEnvelope` 运行 5 秒预算，实际含收尾约 6 秒，完成 233,118 次执行并通过。
- CLI 在两个新目录生成默认项目；初次安装和携带锁文件后的全新 `npm ci` 均成功。锁文件加入可移植路径测试，不含本地临时目录或 file 依赖。
- 两个生成项目均完成 `vite build && tsc --noEmit`，生成 `dist/client/index.html`；验证版本包括 Node 24.15.0、TypeScript 7.0.2、Vite 8.3.8、TanStack Start 1.168.59 和 Router 1.170.40。
- 生成的 Go 宿主编译成功。在真实浏览器访问 loopback 宿主并点击“发送问候”，显示“你好，OmniWeb。来自 Go 的问候。”，验证客户端 → OmniWeb → Go 服务 → 页面结果的完整链路。
- npm 下载与 Start 预渲染的临时监听在受限环境外执行；预渲染所需 loopback 监听在受限环境内会被拒绝，属于执行环境限制。

此验证未覆盖系统 WebView、浏览器事件流、自动类型生成和桌面打包，也没有与参考框架进行等价性能对比。

## Go baseui 增量验证

控件实现统一到 `omniui/baseui`，本轮新增的 React 控件草稿已移除，已有 OmniWeb 模板保留。Go 控件目录不含 JS/TS/TSX 实现。

- 整体 tests、vet、race、SDK 测试与六目标交叉编译通过。
- 新测试覆盖原子 Mount、构造树快照所有权、禁用继承、指针取消、Space 单次激活、对话框焦点隔离与返回、可见文字/无障碍名称分离、文本撤销/重做、组合输入、IME Enter 不提交表单、只读导航、滑块边界、日历跨月焦点、表格可见行访问、绘制剪裁和图片所有权。
- `FuzzTextEdits` 以 5 秒预算完成 376,512 次执行并通过；文本偏移使用 rune，尚未实现完整字素簇导航。
- 基础主题测试检查正文、辅助文字、主按钮和危险文字对比度；loading 指标使用虚拟时钟测试动画/暂停。
- `examples/baseui-gallery` 成功生成并完成 light/dark PNG 的视觉检查。发现的日历可见文字使用了无障碍名称的问题已修复，并加入像素一致性回归测试。图像由 Go CPU 控件绘制，不是 Web 页面或设计稿。
- 覆盖门禁验证全部 86 个目录项都有状态，部分实现都指向 `omniui/baseui` 下真实的 Go 函数；当前 34 项 partial、52 项 pending，没有完整对齐声明。

仍未验证原生窗口、系统 IME/无障碍、GPU、DPI 缩放、复杂文本整形、完整高级控件与全部插件。当前默认字体不覆盖全部 CJK，需显式提供字体。尚无相对参考框架的性能提升证明。

## Studio 内嵌 Mac 客户端增量验证

2026-11-11，在 macOS arm64 验证：

- `pnpm build`、`pnpm package`、`pnpm check:studio` 成功；`pnpm dev` 实际完成构建并直接打开 AppKit + WKWebView 客户端，没有启动独立 Vite 服务或外部浏览器。TanStack 构建时短暂使用本机预渲染服务，生产运行不依赖它。
- 目录页资源经 `go:embed` 编译进 Go 二进制。最终应用包约 10 MiB 可执行文件、约 5.9 MiB zip，包含第三方许可证；未签名、公证或验证分发安装。
- 真实客户端主窗口显示 110 项目录能力、35 个可打开的局部 Go 演示。原生 UI 自动化观察到 WKWebView 加载、Go 服务连接、实现路径和迁移状态。点击“打开 Go 原生演示”进入独立 Accordion 窗口，再点击折叠项，实际展开 Go 绘制内容。
- 自动化期间部分 AX 点击和键盘调用超时；改用可见窗口截图定位的鼠标点击完成原生指针交互验证。未将这些超时操作计入通过项，未完成所有控件的系统键盘/IME 验收。
- 所有演示在 Go 测试中均通过明暗 Surface Mount 与 Render；另测按钮回调/禁用、对话框打开、新实例状态重置。目录门禁检查全部 86 个参考控件项、16 个插件和当前状态没有遗漏，34 个 partial 控件均有可执行演示。
- 新增宿主关闭与后台提交竞争测试。最终完整 `scripts/check.sh` 的 Go tests、vet、race、SDK 测试和六目标 CGO=0 交叉编译通过。进程 SIGINT 退出成功；没有把交叉编译当作其他平台客户端实机验证。

当前宿主为 Studio 内部实验实现，仅 macOS Apple Silicon 支持；固定尺寸 CPU 控件窗口、PNG 上传、无 Retina 绘制/系统 IME/原生无障碍/GPU。框架功能区仍是说明，待重写控件与插件仍不可演示。无性能领先或完整覆盖结论。

## Windows/Linux 原生 CI 配置（2026-11-14）

新增 `.github/workflows/native-desktop.yml`，在 Windows runner 与 Linux Xvfb 执行现有原生软件窗口和父子窗口测试。结果以 JSON artifact 保留，`tools/cmd/nativeprobe` 拒绝缺失/跳过/失败的必需测试。检查器的两个单元测试本地通过。

工作流尚未在远程运行，不能计作 Windows/Linux 原生验收，更不代表 WebView2/WebKitGTK 已实现。完整升级边界见 `docs/compatibility/wails-v3-upgrade.md`。

## 更新器显式恢复验证（2026-11-14）

新增持久事务日志、保存的发布签名、OS 进程锁及 RecoverInstallation。
真实子进程安装后未确认即退出，父进程重新接管并分别确认/回滚通过；
活跃所有者拒绝、签名损坏拒绝、备份篡改拒绝及 Close 后交接均通过。
独立外部模块的签名安装 → Close → RecoverInstallation → Rollback 验证通过。
最终 scripts/check.sh 通过，日志 /tmp/omnigo-recovery-final-check.log。

仅为单文件可执行程序更新事务的显式恢复。Windows 锁实现有交叉构建证据，
未执行 Windows 原生进程测试；目录 app 安装、进程退出等待、自动重启健康确认
和断电持久性不在本轮验收范围内。日志不完整时保留文件并返回错误。


## .app 安装与原生 Transport 验证（2026-11-14，本批）

- 独立外部模块 `/tmp/omnigo-bundle-acceptance`：ad-hoc 签名 bundle，发布签名 ZIP
  安装，真实原生窗口启动，自动健康握手和备份清理通过。不是公证分发验收。
- `examples/native-rpc-smoke`：WKWebView 原生 message/reply 的 Unicode RPC 和退出通过。
- Bundle 单元/进程测试覆盖归档越界拒绝、确认/回滚、恢复时拒绝活跃所有者、
  丢失可执行文件、真实子进程确认与确认前退出。SDK 测试覆盖 WebView2 回包关联和取消清理。
- Windows WebView2 是可选实验后端；用户没有 Windows 环境。Windows/Linux workflow
  尚未执行，不能宣称原生通过。完整状态以 docs/compatibility/wails-v3-upgrade.md 为准。

最终 `sh scripts/check.sh` 通过：Go tests、vet、race、40 个 SDK 测试、六个默认
桌面目标，以及 Windows WebView2/Linux WebKitGTK 各两种架构的可选后端构建。
日志：`/tmp/omnigo-final-upgrade-check.log`。最后的更新子进程清理调整另行通过
updater race/子进程测试；没有新增 Windows/Linux 原生运行证据。

## Golet 后续对齐验证（2026-11-14）

- `sh scripts/check.sh` 通过，日志 `/tmp/omnigo-golet-alignment-check.log`：Go tests、vet、race、SDK 和默认/可选桌面后端跨编译。
- 最后补充的 doctor 库名检查另行通过 `go test -race ./cmd/omni` 与 vet；库存在不代表原生运行成功。
- 外部模块 `/tmp/omnigo-golet-alignment-external` 实际消费 keygen 公钥、解析 Base64 签名并验签，使用公开 CodeEditor API 重建和绘制通过。
- `/tmp/omnigo-golet-alignment-gallery` 生成编辑器、树、树表六张 2× 明暗截图；抽查编辑器亮色及树表暗色未见明显裁切，不代表参考像素一致或系统输入法验收。
- 缓存失效、旧快照不可变、屏幕外文本不测量、标签按视口构建、组合文本失焦/卸载清理均有专项测试。热构建基准范围见 performance.md。
- 本批没有新增 Windows/Linux 实机、macOS NSTextInputClient 或系统读屏证据。


## 四项原生/增量实现验证（2026-11-14）

- `sh scripts/check.sh` 最终通过，日志 `/tmp/omnigo-native-context-final-check.log`。
  后续高亮字符串所有权调整另行通过 baseui/host race 测试；没有将构建当成原生验收。
- `CGO_ENABLED=0 go run ./examples/studio/cmd/inputcheck` 在当前 macOS arm64
  真实 AppKit 窗口通过：marked text、代理对范围、候选框坐标、提交/撤销、原生
  NSEvent 输入、AX 角色/操作/选择、AppKit 无障碍子对象遍历及关闭后回调失效。
  探针曾发现默认 NSImageView 的 inputContext 为空；已改为显式拥有并释放
  NSTextInputContext，真实键盘路径复测通过。
- 单元测试覆盖随机编辑时增量/全量词法结果对照、与整文档 Go scanner 的有效
  示例对照、单行编辑仅重扫一行、树展开与完整索引一致、局部增删重排不读取
  无关分支、只读/禁用操作拒绝、UTF-16 选择和组合文本一次撤销。
- 独立外部模块 `/tmp/omnigo-four-capabilities-external` 使用公开原生文本 API、
  增量树选项和局部 Invalidate 完成构建与绘制。
- 原始增量基准：`docs/benchmarks/incremental-2026-11-14.txt`。编辑时索引复制、
  展开映射比较及最坏词法状态传播成本仍存在，未声明全流程常数时间或 Golet 倍率。
- 新增 macOS 原生协议 CI job，尚无远程执行结果。本地没有开启 VoiceOver、
  请求系统辅助功能授权或遍历所有输入源；人工朗读/导航、Intel 实机和 Windows
  UIA/Linux AT-SPI 仍未验收。

## P0 收敛验证（2026-11-14）

- 当前状态汇总迁至 `docs/status.md`；首页、架构、CLI 和历史记录均指向该入口。
- `sh scripts/check.sh` 通过，日志 `/tmp/omnigo-p0-check.log`：Go tests、vet、race、
  40 个 SDK 测试、六个默认目标和四个可选 Web 后端构建。新增 scaffold 测试在
  独立模块中 tidy 并以只读模块模式依据生成配置构建 Go/WebView 桌面项目。
- 独立 Go/WebView 项目真实生成 ad-hoc 签名 .app 和含 Applications 快捷方式的 DMG，
  codesign、Mach-O arm64 架构及 hdiutil 校验通过。复制至独立安装目录后从 `/`
  启动，CoreGraphics 窗口列表确认两个可见窗口；WebView 嵌入页面请求通过。
  同样的探针已保存为 `tools/cmd/nativeprobe` 与 `visible_window.swift`。
- 浏览器项目使用锁文件执行 npm ci，统一 CLI 完成 Vite、TypeScript 与 Go 构建；
  `scripts/ci/browser_project.mjs` 验证真实 HTML、编译资源及标准 SDK 的 Unicode RPC。
  Node 测试客户端显式设置浏览器同源 Origin；未设置时服务器正确返回 403。
- 本地交付样本：`/tmp/omnigo-p0-go/releases/0.1.0`、
  `/tmp/omnigo-p0-webview/releases/0.1.0`。源码保存在对应项目目录。
- 新 CI 配置完成 YAML 解析；仓库尚未提交/推送执行，远程 CI 和分支保护未验收。
  窗口探针不覆盖完整鼠标/键盘交互、人工读屏或公证发布；本次无 Windows/Linux
  实机证据。项目自身许可证仍需所有者决定，没有代为选用开源授权条款。

## iOS / Android Go 界面构建（2026-11-14）

- 用户明确允许仅移动原生宿主 ABI/链接启用 cgo；桌面六目标仍 CGO_ENABLED=0。
  `go list -deps ./examples/desktop-counter` 不含 x/mobile native driver，架构回归已加入。
- 完整 `scripts/check.sh` 通过，日志 `/tmp/omnigo-mobile-tools/full-check.log`：
  Go tests、vet、race、40 SDK tests、六个默认桌面目标与四个可选 Web 后端构建。
  新增移动 canvas 单测覆盖缩放坐标、主指/次指、前后台取消、尺寸变化、关闭与非法输入；
  独立生成模块消费根包 RunMobile 并构建通过。
- 独立项目 `/tmp/omnigo-mobile-project`：iOS simulator arm64、iOS device arm64、
  Android arm64 与 amd64 四种产物均完成真实构建。移动源码复用 baseui，不导入外部原生 view 框架。
- iOS 26.5 / iPhone 17 Pro 模拟器：安装、原生首帧标记与截图通过。截图曾发现
  x/mobile 物理点直接作为 UI 坐标导致控件过大，已改为 UIKit scale/safe-area；
  带空格 bundle URL 的 runtime chdir 警告已通过 ID 命名 bundle 消除。
  原 Python iOS 探针本地实跑通过；现已迁移至 `tools/cmd/nativeprobe`。没有进行真实设备签名/安装、人工读屏或全输入源验收。
- Android SDK 工具重新生成清单/资源后，aapt2 dump 确认 minSdk 23 / targetSdk 35、
  应用 ID/version/icon 正确；两个 ABI 均存在对应 ELF 原生库，apksigner v1/v2/v3
  验证及 zipalign -P 16 检查通过。未在本机运行 Android 模拟器/设备；不能据此
  宣称手机生命周期、16 KiB 页运行与交互已验收。
- 构建产物：`/tmp/omnigo-mobile-project/build/mobile-verified/`。
  iOS screenshot：`/tmp/omnigo-mobile-project/ios-native.png`。
  日志保存在 `/tmp/omnigo-mobile-tools/project-*.log`。模拟器包 ad-hoc，真机包未签名，
  APK 是开发签名；不包含商店发布结论。
- 新增 `.github/workflows/mobile.yml` 的 simulator/emulator 首帧探针与 artifact，
  YAML/脚本语法检查通过；尚未远程执行。移动 WebView、软件键盘/IME、系统读屏、
  手势滚动和平台完整取消事件仍保留缺口，见 docs/mobile.md。

## 仓库工具迁移至 Go（2026-11-14）

- 移除 5 个 Python 工具及其 Python 单元测试；原生验收统一为
  `go run ./tools/cmd/nativeprobe` 的 `ios`、`android`、`desktop`、`require` 子命令。
  CPU/RSS 采样改为 `go run ./tools/cmd/idle PID [seconds]`。
- CI 不再安装或调用 Python；iOS 模拟器选择与 JSON 解析也由 Go 完成。
  Swift 可见窗口探针和平台 SDK 工具继续承担平台专属检查。
- Go 检查器测试、race、vet 通过，Windows/Linux amd64 交叉构建通过；
  三份更新的 workflow YAML 解析通过。缺失、跳过、失败、包级失败和畸形日志均被拒绝。
- Go 版 iOS 探针本地完成安装、首帧、截图和应用终止；Go/WebView 桌面探针
  在临时安装目录启动既有应用并确认可见窗口，WebView 内嵌资源校验通过。
  Android 探针仅完成构建检查，尚无本地模拟器/设备运行证据，远程 CI 未执行。

## 仓库结构整理（2026-11-16）

- 根包 Go 文件从 29 个归并为 12 个（7 个实现、5 个测试）；通过 Go AST
  对比确认全部 100 个声明与整理前一致，公开 API、类型身份与测试场景保留。
- Go 维护命令统一到 `tools/cmd`；兼容性资料迁到 `docs/compatibility`，
  参考快照保持原内容，CI、生成器和审计证据路径同步更新。
- `sh scripts/check.sh` 完整通过：Go 测试、vet、race、40 个 SDK 测试、
  六个桌面目标的 CGO-disabled 构建、生命周期示例，以及 Windows WebView2 / Linux
  WebKitGTK 两种架构的可选后端构建。日志：`/tmp/omnigo-structure-check.log`。
- 独立临时 Go module 验证 New、窗口选项、后台服务、Query、DesktopBridge、
  TypeScript 生成和宿主就绪前的错误约定；迁移后的目录生成器运行成功，输出不变。
- 本轮没有变更原生窗口行为，未新增原生交互或跨平台实机验收证据。

## Windows、Linux GoWindow 与 GPU 图层（2026-12-12）

- `sh scripts/check.sh` 通过。覆盖 Go 测试、vet、race、40 个 TypeScript SDK 测试、六个默认桌面目标和四个带 Web 后端标签的目标。桌面构建使用 `CGO_ENABLED=0`。
- Linux arm64 在 Docker 的 Ubuntu 24.04.4 用户空间内运行 Xvfb。真实 X11 窗口及子窗口生命周期、根包 `TestNativeGoWindow`、明暗主题输入及重排测试通过。根包探针检查 UI 线程、原生句柄、后台返回、同名子窗复用、关闭顺序及上下文取消。控件事件使用确定性输入，未验证实体键鼠、混合 DPI、XIM 服务器、原生 Wayland 或真实桌面合成器。
- Apple Silicon 上的 Metal 和 OpenCL 硬件像素测试通过。Linux arm64 的 PoCL CPU 设备执行同一 OpenCL 内核通过。覆盖裁剪、渐变、抗锯齿圆角、透明混合、空批次、尺寸变化及读回帧独立性。生产 OpenCL 路径只选择 GPU。Windows 与 Linux 物理显卡未运行。
- 独立 Go 模块引用公开 API，构建 GPU 示例与窗口 API 的 darwin、windows、linux × amd64、arm64 六个目标。普通计数器在 Windows 和 Linux 的依赖树均不包含 GPU 包。
- CLI 生成独立 Go 和 WebView 项目，校验 MIT 文件与根目录一致，分别构建 Linux arm64 ELF 和 Windows amd64 PE。没有在 Windows 上运行，也未验证生成的 Web 主窗口。远程 CI 尚未执行。

在目标桌面中验证公开 Go 窗口可运行以下命令。Windows 可在 Git Bash 中执行，Linux 无图形桌面时可使用 `xvfb-run -a`。

```sh
CGO_ENABLED=0 OMNIGO_NATIVE_TEST=1 go test -count=1 -timeout=90s -v . ./omniwindow/nativewindow -run '^TestNative(WindowLifecycle|OwnedChildLifecycle|GoWindow)$'
```

## 桌面输入、剪贴板与图标第二批验证（2026-12-12）

Linux arm64 使用独立虚拟机中的 Ubuntu 24.04.4 用户空间、Xvfb 和 xclip。虚拟机不联网，不共享桌面剪贴板。完整测试通过后，又在三次独立冷启动中分别执行 11 项测试，全部通过。可按[剪贴板验证命令](../omniwindow/clipboard/README.md)在隔离的 X11 会话复测。

| 测试 | 通过范围 |
| --- | --- |
| TestNativeX11Selection | 独立连接与同一连接读取文本、HTML、空值、中文、表情及大文本，处理所有权切换、清除、超时与再次读取 |
| TestXClipInterop | xclip 双向复制、TARGETS 查询和 INCR 分块，包含 935000 字节的 UTF-8 样本 |
| TestNativeX11Editor | 独立 X11 客户端读取窗口图标属性并发送 Ctrl+X、Ctrl+V、Ctrl+Z、Ctrl+Z。输入框按顺序清空、粘贴和两次撤销 |
| TestSoftwareInputRectangle | 补充平面字符、组合输入、取消和只读焦点下的插入点坐标 |
| TestNativeGoWindow 等 | 窗口与子窗口生命周期、后台派发、重复打开、取消及资源回收 |

Windows 与 Linux 的 amd64 和 arm64 均通过窗口、剪贴板和宿主包的平台 vet、宿主测试程序构建与独立 Go 模块构建。独立项目使用 `nativewindow.Options.Icon`、`TextInputRect` 与 `clipboard.Open`。仓库 `sh scripts/check.sh` 全量通过。工作流已加入 X11 互操作测试与 Windows 的 WM_GETICON、WM_CHAR 和关闭否决探针，未取得远程 CI 结果。

以上测试未在 Windows 运行。Windows 的候选框、跨屏 DPI 及任务栏展示仍需真实环境确认。Xvfb 不覆盖真实 Linux 窗口管理器、桌面图标展示、XIM、原生 Wayland 或读屏器。剪贴板由 X11 应用持有，关闭应用后是否保留内容取决于剪贴板管理器。

## Windows 11 ARM64 虚拟机回归（2026-12-12）

在 Parallels Desktop 的 Windows 11 ARM64（10.0.22621）交互式会话中，分别运行 CGO_ENABLED=0 的 ARM64 和 amd64 程序。后者使用系统 x64 兼容模式。两组程序均完成以下验证。

- Win32 主窗口、子窗口、重复打开、UI 回调、关闭否决、退出清理与图标句柄读回通过。向测试窗口投递 WM_CHAR，输入框接收到中文与代理对表情。没有更改系统剪贴板。
- 在窗口报告的 96 DPI 下，将客户区调整为 423 × 217，确认绘制尺寸与 GetClientRect 一致。窗口失焦时移动插入点，恢复焦点后，ImmGetCompositionWindow 与 ImmGetCandidateWindow 的读回值匹配新坐标和避让区域。
- desktop-smoke 首次出现主动取消后返回 context canceled。修复宿主退出处理及示例的就绪顺序后，重新验证激活请求和正常退出通过。仍保留超时、回调错误和底层窗口取消语义。
- 使用带有效 Microsoft 签名的 WebView2Loader.dll（SDK 1.0.2903.40）和已安装的运行库。webview-smoke 通过页面 JavaScript、Unicode HTTP 往返及关闭测试，native-rpc-smoke 通过原生消息往返及关闭测试。
- 显卡为 Parallels Display Adapter（WDDM）。显式 OpenCL 探针失败，两种架构均返回平台枚举错误 -1001。默认 gpu.Open 选中 Direct3D 11 的硬件驱动路径，测试另行指定 WARP 软件设备。两者均通过裁剪、透明混合、圆角、渐变、抗锯齿、空批次、独立帧、大小变化和相同容量下改变行宽的像素测试。独立 Go 模块运行 GPU 图层示例，完成画布绘制与设备关闭。
- 两种 Windows 架构的 GPU、窗口和宿主包 vet 通过。仓库 sh scripts/check.sh 通过，含 Go 测试、vet、竞态检查、40 项 SDK 测试、六个桌面构建及可选 Web 后端构建。工作流增加 WARP 和桌面示例回归，远程执行结果待确认。Linux 的退出改动已交叉构建，本批未在 X11 重跑。

在带 IMM 的交互式 Windows 环境中，可用 Git Bash 复测。Web 探针需要在两个程序旁部署同架构的加载器。GPU 运行命令见[后端说明](../omniui/baseui/gpu/README.md)。

```sh
export CGO_ENABLED=0 OMNIGO_NATIVE_TEST=1
go test -p 1 -v -count=1 -timeout=90s . ./omniwindow/nativewindow ./omniwindow/host -run '^TestNative(GoWindow|WindowLifecycle|OwnedChildLifecycle|Win32Editor|Win32CaretAndResize)$'
go run ./examples/desktop-smoke
```

以上结果不涵盖原生 x64 机器、物理显卡、中文输入法实际选词、跨屏 DPI、任务栏外观、用户剪贴板交互或 UIA 读屏。尚无整窗 GPU 直呈或性能倍数结论。

## Windows 每屏 DPI 和 Linux XIM（2026-12-12）

- Windows 11 ARM64，Parallels Desktop。在 ARM64 与 x64 兼容程序中，GoWindow 获取到 240 DPI。向测试窗口发送鼠标按下、释放和 UTF-16 消息，验证按钮只触发一次，输入框收到中文和表情。361 × 219 逻辑单位的客户区读到 903 × 548 像素。主子窗口、最小尺寸、大小图标和线程 DPI 上下文恢复测试通过。
- 另向同一测试窗口投递 WM_DPICHANGED。120、144、192、96 DPI 依次得到 452 × 274、542 × 329、722 × 438、361 × 219 像素。未修改系统显示设置。明暗主题的确定性回归覆盖焦点、预编辑、插入点、指针命中和非整数缩放的客户区边缘。未验收物理跨屏、Windows 中文输入法实际选词、WebView2 的缩放或原生 x64 硬件。
- 在 Apple 虚拟化框架内启动隔离的 Linux arm64，采用 Debian 12 用户空间、Xvfb 和 JWM。焦点事件后请求 413 × 227 客户区，收到对应 ConfigureNotify 和绘制尺寸。Go 主子窗口、编辑器剪切粘贴撤销、xclip、主动取消退出和桌面示例均通过。
- Fcitx 5.0.21 拼音使用两套隔离的配置和 X 服务器。分别由输入法管理预编辑和启用内联回调。发送 Ctrl+Space、ni、Escape、nihao 和空格，两种模式均只提交一次“你好”。内联模式还核对了取消和选词各一次清空。通过回调测试覆盖宽字符、UTF-8、局部替换、删除、非法范围和窗口释放后的旧回调。未覆盖人工候选框操作、IBus、原生 Wayland、XWayland 或 Linux amd64 运行。
- 独立 Go 模块使用 PerMonitorDPI 和 Event.DPI，六个桌面目标均构建成功。320 × 200 窗口在 Windows 两种程序上均得到 800 × 500，Linux arm64 得到 320 × 200。仓库全量检查通过。工作流已增加缩放和拼音回归，尚未收到远程执行结果。

Windows 下可在 Git Bash 中执行下列探针。

```sh
OMNIGO_NATIVE_TEST=1 CGO_ENABLED=0 go test -count=1 -v -p 1 ./omniwindow/nativewindow ./omniwindow/host -run '^Test(NativeWin32(DPI|Editor|CaretAndResize)|SoftwareFractionalDPI)$'
```

Linux 测试需 Xvfb、xauth、xprop、JWM、Fcitx 5 和拼音词库。脚本为每个会话创建临时配置，仅在隔离显示器执行。

```sh
out=$(mktemp -d)
CGO_ENABLED=0 go test -c -o "$out/native.test" ./omniwindow/nativewindow
for mode in server inline; do
  OMNIGO_ISOLATED_X11=1 xvfb-run -a timeout 60 sh scripts/check-x11-input.sh "$out/native.test" "$mode"
done
```

## 2026-12-12 控件 GPU 绘制

Apple M2 Max，macOS arm64，Go 1.26.6。此次验证覆盖由窗口或离屏 Surface 选择的
GPU 控件绘制。原有 Device.Render、RenderLayers 独立图层测试也通过。

- Metal 与 OpenCL 都在本机 GPU 上运行，逐像素对照 CPU 的裁剪、透明度、圆角、
  阴影、线条、文字、输入、开关、进度、图片、头像、星形、五种图表曲线和
  Snapshot 前后顺序。基础组合覆盖 1、1.25、1.5、2 倍及明暗主题。
  1.5 倍头像最近邻采样的边界误差已通过按轴计算采样索引修复。
- Metal 与 CPU 对照 Studio 157 个示例的 720×680 首帧，明暗共 314 帧，重复
  3 轮，最大通道差值 2/255。使用同一次 Mount 保持随机内容一致，在每次绘制前重置
  游戏示例的轨迹。仅验证当前可见像素，不改变控件能力审计，也不包含嵌入网页的原生合成。
- 2× 仪表盘对照和计时见[性能记录](performance.md)。
- 在临时独立模块内使用本地 replace、GOWORK=off 和 CGO_ENABLED=0，调用公开
  GoWindow 工厂并设置 Renderer，打开 520×260 AppKit 窗口，检查原生句柄和控件
  边界，异步更新开关状态并调用 Invalidate，完成 3 次 Mount 和关闭回调。
- 其余平台仍需执行原生控件测试。Windows 上运行时编译的 HLSL、Linux 的实际
  OpenCL 驱动不在上述本机验证范围内。

```sh
OMNIGO_NATIVE_TEST=1 OMNIGO_TEST_OPENCL=gpu CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu
OMNIGO_TEST_CONTROL_GPU=1 CGO_ENABLED=0 go test -count=3 ./examples/studio/internal/demos -run TestControlGalleryGPU
```

## 2026-12-22 框架对照验收

[本轮结果、复测命令与未验收项](optimization-2026-12-22.md)覆盖保留式绑定、
编辑器与字素、虚拟列表、Markdown、macOS 原生网页和视频、独立模块、分发、
Chrome WASM 及 iOS 模拟器。原生平台与交叉构建按不同层级记录。
