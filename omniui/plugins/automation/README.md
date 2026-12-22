# Go 窗口检查与自动化

仅在本地开发或测试中显式启用。服务使用应用自己创建的私有目录（0700）和 Unix socket（0600），拥有该 socket 访问权的进程能够读取界面内容、生成截图和触发操作。导入插件不会启动服务。避免将路径暴露给不受信任的进程，也不要在日志中记录敏感输入。

## 连接桌面窗口

在应用级创建一个 `automation.Inspector`，每个窗口工厂持有独立的 `detach`。下例沿用应用自己的 `view` 函数。所有注册、解绑、输入、读取和刷新均由 UI 线程处理。

```go
var inspector automation.Inspector

// 在 GoWindow 工厂内
var detach func()
return omnigo.ContentWindowOptions{
    Title: "Editor", Width: 800, Height: 600,
    View: view,
    AfterMount: func(s *ui.Surface) {
        if detach != nil {
            return
        }
        var err error
        detach, err = inspector.Attach("editor", s, func() error {
            env.Invalidate()
            return nil
        })
        if err != nil {
            log.Print(err)
        }
    },
    Close: func() {
        if detach != nil {
            detach()
        }
    },
}, nil
```

启动代码可放在使用 `omnigo.New` 创建应用之后。以下函数在主线程执行。目录由 `os.MkdirTemp` 独立创建，服务关闭后仅清理空目录。

```go
func run(app *omnigo.Application, inspector *automation.Inspector) error {
    dir, err := os.MkdirTemp("", "omni-ui-")
    if err != nil {
        return err
    }
    defer os.Remove(dir)
    path := filepath.Join(dir, "ui.sock")
    server, err := automation.ListenWithDispatch(
        context.Background(), path, app.Dispatch, inspector.Handle,
    )
    if err != nil {
        return err
    }
    defer func() {
        server.Close()
        server.Wait()
    }()
    log.Printf("inspection socket %s", path)
    return app.RunMain()
}
```

在 `Options.OnReady` 后再发起请求。程序内的测试 worker 可先调用 `app.WhenReady(ctx)`，然后调用 `automation.Call(ctx, path, "editor", "inspect", "name")`。UI 回调中不能等待 socket 回复或 `server.Wait()`。保留原有 `Listen` 和 `SurfaceHandler` 接口，自建调度队列的应用仍需自行消费 `Wake` 并在 UI 线程调用 `Drain`。

## 命令行

```sh
CGO_ENABLED=0 go build -o build/omni-inspect ./cmd/omni-inspect
# socket 为上面进程实际输出的路径
build/omni-inspect -socket "$socket" windows
build/omni-inspect -socket "$socket" -window editor snapshot
build/omni-inspect -socket "$socket" -window editor inspect name
build/omni-inspect -socket "$socket" -window editor value name "Ada"
build/omni-inspect -socket "$socket" -window editor focus name
build/omni-inspect -socket "$socket" -window editor text " Lovelace"
build/omni-inspect -socket "$socket" -window editor key '{"Key":"Tab"}'
build/omni-inspect -socket "$socket" -window editor press save
build/omni-inspect -socket "$socket" -window editor -out editor.png capture
```

选项放在命令前。只有一个窗口时可省略 `-window`。另支持 `increment ID`、`decrement ID`、`pointer JSON` 和 `wheel JSON`。事件 JSON 采用 `ui.KeyEvent`、`ui.PointerEvent` 和 `ui.WheelEvent` 的数据字段。操作受控件的禁用、只读和焦点规则约束。截图写入新建的 0600 文件，已有文件会被拒绝。默认 `-timeout 5s` 约束客户端等待时间，已分发的操作无法撤销。请求限制 1 MiB，Go 客户端回复限制 64 MiB。

协议为逐行 JSON。示例请求读取一个控件，使用 `Surface.AccessibilityByID` 避免收集整棵树。

```json
{"id":1,"method":"window","params":{"window":"editor","method":"inspect","params":"name"}}
```

`snapshot` 仅含 Go 可访问性树，`capture` 仅渲染 Go Surface。平台菜单、原生窗口边框、WebView 页面、系统输入法以及跨帧动画稳定判定均不在本接口覆盖范围。输入成功代表回调与刷新请求成功，异步工作仍由应用管理。大尺寸 PNG 编码会占用 UI 时间，避免高频截图。
