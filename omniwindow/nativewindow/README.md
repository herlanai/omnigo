# 可选原生软件窗口

`omniwindow/nativewindow` 是 Go 实现的实验性 Win32 / Xlib 适配器，可传给 `lifecycle.Manager.Run`。不导入此包的应用不会加载 X11；Windows 使用系统 DLL，Linux 运行时动态加载 `libX11.so.6`，均支持 `CGO_ENABLED=0`。没有复制 golet 实现，没有引入 SDL、GTK、React 或 WebView。

```sh
# 在 Windows / Linux 本机运行；Linux 需 DISPLAY 和 libX11.so.6。
CGO_ENABLED=0 go run ./examples/native-window
# 本机原生生命周期探针（创建、提交一帧、取消、销毁）
OMNIGO_NATIVE_TEST=1 CGO_ENABLED=0 go test ./omniwindow/nativewindow -run TestNativeWindowLifecycle -v
```

PowerShell 请用 `$env:CGO_ENABLED="0"` / `$env:OMNIGO_NATIVE_TEST="1"` 设置变量。交叉构建用 `GOOS=windows|linux GOARCH=amd64|arm64`；不能在 macOS 执行这些二进制。macOS 继续使用 Studio 的 Cocoa 宿主，这个包不会替换它。

## 当前实现

- Win32：窗口注册/创建/关闭、主线程消息循环、鼠标捕获与取消、滚轮、键盘、UTF-16 代理对、IMM32 预编辑/结果/取消、GDI 软件帧提交、客户区缩放与最小尺寸。
- Linux：X11 窗口、WM_DELETE_WINDOW、poll 事件等待、管道唤醒、XImage 帧提交、鼠标/滚轮/键盘/焦点、XIM UTF-8 提交、窗口缩放与最小尺寸。UTF-8 环境下优先协商内联预编辑，输入法不提供回调时使用输入法管理的样式。XIM 不可用时基础按键输入仍可用，不能据此声称中文输入法可用。
- `Window.Post` 通过 `internal/runtime/dispatch` 回到 UI goroutine；context 取消唤醒原生等待；关闭后拒绝排队任务，原生资源在 UI 线程释放。回调中不能同步等待 Post 的结果。
- 静止窗口阻塞等待；调用方通过 `NextFrame` 请求动画/悬停定时，显式 `Tick` 推进控件时钟。绘制和输入不会由后台 goroutine 执行。
- `Surface.Resize` 保留文本、焦点和组合状态并重新布局；示例展示输入框和有状态按钮。

## 边界与验收

Linux arm64 已在 Xvfb 验证主窗口、子窗口和根包 GoWindow 生命周期，在 JWM 验证窗口聚焦与尺寸调整，在 Fcitx 5 验证拼音取消和提交。Windows 11 ARM64（Parallels）上的 ARM64 程序和 x64 兼容程序均通过相同测试。原生 Windows x64 及 Linux amd64 待验收。详见[验证记录](../../docs/validation.md)。

这不是完整桌面框架或 Studio 跨平台宿主。原生 Wayland、系统菜单、托盘、对话框、拖放、无障碍、触摸、Linux 每屏 DPI 和窗口状态持久化仍需开发。Web 主窗口和[剪贴板](../clipboard)由各自的模块提供。没有 GPU 或性能倍数声明。Linux 使用像素坐标。Windows 的缩放规则见下文。

Linux 在 Wayland 会话中需要 XWayland；无 DISPLAY 时明确报错。软件输出暂限 24/32 深度、32bpp little-endian RGB visual。XIM 初始化遵循进程环境并设置 LC_CTYPE；应在应用启动阶段创建窗口，避免其他 goroutine 同时更改 locale。输入框默认 Inter 字体不覆盖 CJK，需要调用方提供合适字体。

自定义标题栏（包括 HiddenInset）、TrafficLightPosition、URL 会明确返回不支持，避免静默忽略参数。macOS HiddenInset 仍由现有 Cocoa 宿主实现。主窗口及其所有子窗口共用事件循环。

## API 依据

- [Win32 IMM32 组合输入](https://learn.microsoft.com/en-us/windows/win32/api/imm/nf-imm-immgetcompositionstringw)
- [Xlib 标准](https://www.x.org/releases/X11R7.6/doc/libX11/specs/libX11/libX11.pdf)

系统 API 签名和 ABI 按官方契约重写；purego/x/sys 是项目已有依赖，遵循其原有许可证。

## 窗口管理对齐

现在提供 `SetTitle`、`SetContentBounds`、`Show`、`ShowInactive`、`Hide`、`Focus`、`Minimize`、`Maximize`、`Restore`、`SetAlwaysOnTop`、`SetFullScreen`、`SetOpacity` 和 `Close`。这些方法通过 UI 队列执行，返回 `(完成通道, 入队错误)`；完成通道给出原生调用错误，不可在 UI 回调中等待。context 在执行前取消时不会调用原生 API。

`Options.ShouldClose` 只拦截系统标题栏的关闭请求；显式 `Close` 绕过拦截，拒绝后续任务并正常退出事件循环。context 取消同样用于强制结束生命周期。关闭不会留下可调用的原生句柄。

示例新增标题修改、最小化/最大化/恢复、全屏、置顶、透明度与关闭保护按钮。Windows 全屏保存 WINDOWPLACEMENT 和样式，退出时恢复；Linux 通过 EWMH 请求窗口管理器处理。Linux 全屏/置顶/几何改变需要窗口管理器支持，透明度需要合成器；成功返回表示已发送请求，并非已查询确认最终状态。Windows 的前台激活也可能被系统焦点策略拒绝。

`Bounds` 当前是客户区像素坐标，未冒充 DIP。未实现的状态查询、最小/最大尺寸动态修改、可缩放/可移动属性、菜单/托盘/拖放/进度栏等继续保留在审计中。标题栏 HiddenInset 仍只在现有 Cocoa 宿主可用。

参考：[EWMH 状态与窗口消息](https://specifications.freedesktop.org/wm/latest-single/)、[Windows WINDOWPLACEMENT](https://learn.microsoft.com/en-us/windows/win32/api/winuser/ns-winuser-windowplacement)。

## Owned child windows

`parent.NewChild(options)` 从父窗口的 Ready/Event/Post UI 回调创建子窗口。子窗口共享根事件循环，不调用自己的 Run。Windows 使用 owner HWND，X11 使用同一 Display 的 transient-for 关系，并将事件按窗口分发。父窗口关闭时按叶子到根销毁子树，创建失败会清理已创建的后代；显式 Close 只关闭该子树。示例增加 Open owned child window。

父窗隐藏/最小化会隐藏可见子窗；父窗恢复后只恢复由父窗隐藏的子窗，保留用户主动隐藏的状态。单树最多 128 个子窗口，子窗有独立派发、控件状态、绘制与定时截止时间。此前“X11 仅一个窗口”的限制现改为“一个共享事件循环/连接下的一棵窗口树”。

确定事件测试覆盖销毁顺序、失败清理、关闭后派发拒绝与显式时钟；新增 opt-in `TestNativeOwnedChildLifecycle` 可在 Windows/Linux 本机验证创建/帧提交/关闭，Linux arm64 Xvfb 及 Windows 11 ARM64 虚拟机已通过。Cocoa 公共驱动、完整模态关系、跨屏/全屏/置顶组合及多父窗多窗口树策略仍未完成，不能据此宣称 golet childwindow 全覆盖。

## Go 窗口图标与输入位置

根包的 `Options.Icon` 支持最大 4096 × 4096 的 PNG，用于 Go 主窗口与子窗口。直接使用本包时可传入 `nativewindow.Options.Icon`，类型为 `image.Image`。创建时等比缩放并居中，Windows 按系统大小创建两种 HICON 并在销毁后释放。X11 使用 16、32、64、128 四个尺寸写入 `_NET_WM_ICON`。安装包、系统任务栏分组与应用启动器仍需各自配置。

Windows 可通过 `Options.TextInputRect` 提供客户区插入点。GoWindow 自动使用控件的 UTF-16 选区和布局信息。驱动在重绘时更新插入点，在恢复焦点和组合开始时重新请求 IMM 显示位置。候选列表使用 [CFS_EXCLUDE](https://learn.microsoft.com/en-us/windows/win32/api/imm/ns-imm-candidateform)，组合文本使用 [CFS_POINT](https://learn.microsoft.com/en-us/windows/win32/api/imm/ns-imm-compositionform)。输入法可自行调整位置，仍需验证实际中文输入源及跨屏缩放。

## Windows 每屏 DPI

根包 GoWindow 默认启用。直接使用本包时，在根窗口设置 `nativewindow.Options{PerMonitorDPI: true}`，子窗口继承设置。初始尺寸和最小尺寸按 96 DPI 逻辑单位给出，`SetContentBounds`、指针、绘制和输入法插入点仍使用客户区像素。此选项只影响本次事件循环所在的 OS 线程，退出时恢复。旧系统缺少对应 API 时保留原行为。

启用后在 Ready 之后、首帧之前收到 resize。读取 `Event.DPI`，例如 144 表示 1.5 倍。零值表示该事件没有缩放信息。默认的底层窗口继续沿用原有坐标语义。直接构造 Options 或 Event 的应用应使用命名字段。系统消息处理依据见 [WM_DPICHANGED](https://learn.microsoft.com/en-us/windows/win32/hidpi/wm-dpichanged) 和 [线程 DPI 上下文](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setthreaddpiawarenesscontext)。

## Linux XIM

X11 驱动查询输入法支持的样式，处理预编辑开始、替换、删除和结束，并把结果送入 composition 事件。文本提交仍走 text 事件。Fcitx 5 的 XIM 前端启用 On The Spot 后可以使用内联模式。框架不会修改用户的输入法配置。当前只显示末尾的预编辑光标，未实现逐段反馈样式或候选框定位。回调结构和字符偏移见 [Xlib 输入法文档](https://www.x.org/releases/current/doc/libX11/libX11/libX11.html)。
