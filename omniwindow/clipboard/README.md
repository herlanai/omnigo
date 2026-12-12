# 系统剪贴板与数据所有权

`New(Item{Source{Format: Text, Bytes: ...}, ...})` 创建快照；Bytes 在构造时复制，`Read` 返回新副本。`Provide` 延迟数据每个快照至多求值一次，缓存错误并捕获 panic。`Snapshot` 为一次新的系统写入建立独立缓存。多项/多格式、总数据/原生输入预算与取消均有测试。

`Open(Options{})` 打开系统剪贴板。Clipboard 属于 UI goroutine；Windows 绑定真实 owner HWND（Options.Owner），未提供则创建内部 message-only owner window。macOS 使用 NSPasteboard，Options.Name 可访问命名粘贴板。Linux amd64 和 arm64 使用 X11 的 CLIPBOARD selection，需要 DISPLAY 和有效的 X11 授权。Linux 的 Options.Name 和 Options.Owner 暂不支持。

```go
board, err := clipboard.Open(clipboard.Options{}) // UI thread
// Handle err; defer board.Close().
err = board.WriteText(ctx, "Hello")
text, err := board.ReadText(ctx)
```

- macOS：多项数据、UTF-8 文本、HTML、PNG、Markdown 与私有 MIME 表示。
- Windows：单个 item 的多格式表示，CF_UNICODETEXT、CF_HTML 字节偏移、PNG、自有命名的 MIME 表示。自有格式包含长度封装，避免读取 GlobalAlloc padding；不向其他应用的 MIME 格式伪装该封装。多项数据明确报错。
- Linux 使用单项多格式快照，支持 UTF-8 文本、HTML、PNG、Markdown 和 URIList。可无损编码时额外提供 Latin-1 STRING。支持 TARGETS 查询、INCR 分块收发，以及所有权切换。多个 item 与未支持的 MIME 会在申请所有权前返回 ErrUnsupported。
- 先执行全部 provider，成功写入后立即调用一次 `released`。失败不调用。Flush 只表示物化已完成。
- Linux 用独立的纯 Go XGB 连接在后台响应其他进程。应用退出或关闭 Clipboard 时释放 X11 所有权。没有剪贴板管理器接管时，内容会随之消失。读取为同步调用，等待对端 selection 回复最多两秒，也支持更短的 context 截止时间。总数据上限为 64 MiB。
- Close 后拒绝读写并释放 adapter/owner。Windows 原生写入中途失败可能留下部分新格式，接口会报错，不声称事务回滚。
- URIList 目前只是数据表示，不等于 Finder/Explorer 原生文件列表。原生文件、DIB/TIFF 转换、原生 Wayland selection、所有权变化回调及完整拖放仍需接入。

Studio macOS 的复制/剪切/粘贴与控件复制按钮已使用这个公共模块，不再各自直接操作 NSPasteboard。

验证：数据所有权/race/错误/取消/预算/CF_HTML/PNG 测试；macOS ARM64 私有命名粘贴板的 Unicode/HTML 多项往返与释放已实机通过。测试不访问用户 general pasteboard。Windows 仅有编译/vet 证据。

```sh
OMNIGO_NATIVE_TEST=1 CGO_ENABLED=0 go test ./omniwindow/clipboard -run TestPrivatePasteboardRoundTrip -v
```

Linux 端按 [ICCCM selection 协议](https://www.x.org/releases/current/doc/xorg-docs/icccm/icccm.html)完成常用目标转换。未提供 MULTIPLE、TIMESTAMP、PRIMARY 或退出后持久化。应用运行无需 xclip，互操作测试需要安装 xvfb、xauth、xclip 与 libX11。以下命令在一次性显示环境内依次运行，避免两个进程争用系统剪贴板。

```sh
CGO_ENABLED=0 OMNIGO_NATIVE_TEST=1 OMNIGO_ISOLATED_X11=1 xvfb-run -a go test -p 1 -count=1 -v ./omniwindow/clipboard ./omniwindow/host -run '^Test(NativeX11Selection|XClipInterop|NativeX11Editor)$'
```
