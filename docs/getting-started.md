# 创建、运行和交付应用

Go 1.26+。从本地 OmniGo 仓库安装 CLI（确保 Go 的 bin 目录在 PATH 中）：

```sh
go install ./cmd/omni
```

选择一种模板；以下命令在框架仓库根目录执行，目标必须为空或不存在：

```sh
omni init --template go --framework "$PWD" --module example.com/notes \
  --name "Notes" --id com.example.notes /tmp/notes
# 或 --template webview：嵌入静态页面的桌面工作区
# 或 --template browser：TanStack + React + TypeScript 浏览器应用
```

默认模板是 go（旧默认浏览器模板现在需显式 --template browser）。
Go 与静态 WebView 模板不需要 Node；浏览器模板需要 Node 24+ 与 npm。
模板使用本地 go.mod replace，移动框架目录后需更新替换路径。
新建的纯 Go 桌面项目在 `omnigo.json` 启用 `goOnly`。直接执行 Go 命令时使用
`go test -tags omnigo_goonly ./...`。引入 Web 主窗口或根包 HTTP API 前先关闭此选项。
已有项目和 WebView 模板不受影响。发布时可单独设置 `"strip": true` 去掉调试符号。

## Go / WebView 桌面

```sh
cd /tmp/notes
go mod tidy
omni doctor
omni dev
# 退出开发进程后：
omni build
omni package
```

同一个 `omnigo.json` 配置工具链、构建、监视目录与 bundle。macOS 默认 darwin/arm64，Windows 和 Linux 的 amd64、arm64 主机生成本机目标。
Go 模板在 Linux 上需要 libX11.so.6 和 DISPLAY。Windows 运行 `build/app.exe`，Linux 运行 `build/app`。
WebView 模板设置 `"webview": true`，构建时自动选择 Windows 的 WebView2 或 Linux 的 WebKitGTK 标签。请另行部署与架构匹配的 WebView2Loader.dll 及 Runtime，或 GTK4/WebKitGTK 6。
以下打包流程适用于 macOS。Windows 当前使用 `omni build` 后运行可执行文件。

`dev` 要求宿主与目标相同，`package` 要求 macOS 宿主。
输出 `releases/0.1.0/Notes.app` 与 `Notes-darwin-arm64.dmg`。再次打包需更换
bundle.destination，旧发布不会被覆盖。图标为按应用名称生成的起步图案，正式
产品应替换 `app/assets/icon.png` 和 `AppIcon.icns`。

.app 嵌入全部运行资源，不依赖 Node、Go 或源码目录。复制到独立位置后验证启动、
图标、窗口、输入、关闭与清理。签名为 ad-hoc；没有 Developer ID 或公证。

WebView 模板直接编辑 `app/web/index.html`，示例为本地便笺交互。
若采用 React/TypeScript 构建，把输出放到该嵌入目录，在 `before` 中添加构建命令，
并将 `toolchain` 设为 `web`。RPC 必须使用框架的标准 SDK，参见 [OmniWeb](omniweb.md)。

### Go 布局中的内嵌网页（macOS）

在 `host.WebViewOptions.OnReady` 内通过 `controller, ok := page.(host.WebPageController)`
取得扩展控制器。检查 `ok` 后将控制器保存在窗口状态中，供 UI 回调使用。OnReady 表示
控制器可用，页面可能仍在加载。调用 `Navigation()` 获取 URL、标题、加载进度与前进后退状态。
`LoadURL` 接收绝对 HTTP(S) 地址，`Stop` 停止加载，`Reload` 重新加载。

页面加载后，可在按钮回调中读取文档标题：

```go
controller.Evaluate("document.title", func(value any, err error) {
    if err != nil {
        log.Print(err)
        return
    }
    log.Print(value)
})
```

只传入应用自身的脚本，避免拼接外部输入。回调在 UI 线程返回 JSON 兼容值或错误。
窗口关闭时，未完成的调用收到取消错误。关闭后请丢弃控制器。该能力限于内嵌 WKWebView，
不会向网页开放 Go 服务。

## 浏览器

```sh
cd /tmp/browser-app
go mod tidy
npm --prefix ui ci
omni doctor
omni dev
```

访问 http://127.0.0.1:7331。`omni dev` 会重新构建前端及 Go 并重启；需要 Vite HMR
时使用生成 README 中的双终端命令。`omni build` 输出可执行文件；部署时同时携带
`ui/dist/client`，或用 `-assets` 指向该静态目录。不需要 Node 生产服务器。
浏览器模板没有 bundle 配置，`omni package` 不将它冒充桌面应用。

## 工具检查

`toolchain` 支持 `go`、`web`、`studio`。未配置时按 `go` 检查；旧配置或自定义
构建步骤若使用 Node，应显式设为 `web`。`studio` 检查 Node 24+ 与 pnpm 10.33+。

```sh
omni doctor --config /path/to/omnigo.json
omni doctor --profile web --check --json
omni doctor --profile studio
omni doctor --all --json
```

最后一个命令仅列出当前 CLI 构建的后端，不执行工具检查。[当前能力矩阵](status.md)
区分构建、原生探针与人工验收；命令成功不自动提升平台支持等级。

## iOS / Android

使用 `--template mobile` 创建 Go 控件移动项目，再运行 `omni mobile doctor/build`。
它与三个桌面/浏览器模板分开；移动原生宿主允许 cgo。详见 [移动端指南](mobile.md)。
