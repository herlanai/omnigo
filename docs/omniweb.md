# OmniWeb v1

OmniWeb 是 OmniGo 的 Web UI 协议。OmniUI 保持统一的控件、主题与扩展体系；Web 界面通过 OmniWeb 访问 Go 服务，通过公开的 `omniweb.NewRouter`、`omniweb.Bind` 和 `omniweb.NewHTTP` 组合宿主，内部复用原生界面的 RPC 实现。外部应用不需要也不能导入 `internal/runtime`。

当前实现覆盖 HTTP 请求/响应与批处理、事件订阅、流式传输、TypeScript 契约生成和 SPA 静态资源托管。协议版本为 1。

## 默认构建方式

默认栈是 **TanStack Start + React + TypeScript + shadcn 配置 + Tailwind CSS**。Start 采用 SPA 模式生成 `ui/dist/client/index.html`；Go 只托管 client 目录，业务逻辑由 Go 执行，生产运行不启动 Node 服务。

```sh
go run ./cmd/omni init --template browser \
  --framework "$PWD" \
  --module example.com/myapp \
  /tmp/my-omniweb-app
cd /tmp/my-omniweb-app
npm --prefix ui ci
npm run build:web
npm start
```

打开 `http://127.0.0.1:7331`。当前这是浏览器宿主，不是原生桌面窗口。目标路径必须为空或不存在；CLI 不覆盖已有项目。`--framework` 是本地替换路径。使用 `--framework-version` 固定依赖时，请选用与 CLI 配套的框架版本。

开发时分别执行 `npm run dev:host` 和 `npm run dev:web`，访问 `http://127.0.0.1:5173`。Vite 将 `/omniweb/` 代理到 Go，浏览器仍使用同源请求。默认没有时钟或状态轮询。

shadcn 目录别名、CSS 主题变量与 `components.json` 已配置，模板包含按相同约定编写的 Button/Input。可以在 `ui` 目录执行 `npx shadcn@latest add dialog` 添加官方组件。这不表示整个 shadcn 控件库已被内置，也不表示 Web 与原生控件已经视觉一致。

配置参考：[TanStack Start SPA 模式](https://tanstack.com/start/latest/docs/framework/react/guide/spa-mode)、[shadcn TanStack Start 安装](https://ui.shadcn.com/docs/installation/tanstack)。

## 浏览器项目的 TypeScript 契约

模板已包含 `ui/src/lib/generated.ts`，`services.ts` 将其中的 `Services` 传给统一 SDK。修改 Go 接口后，在项目根目录运行以下命令。生成过程会执行本地 Go 入口，只对可信项目运行。无需安装 Node.js、构建静态资源或启动 HTTP 服务。

```sh
omni generate -package ./app -out ui/src/lib/generated.ts
```

旧版浏览器项目升级框架后，在所有方法注册完成、读取静态资源和创建 HTTP 服务之前加入以下代码。若使用事件或流，把对应的 `nil` 替换为宿主实际使用的注册表。

```go
generated, err := omniweb.GenerateTypeScriptIfRequested(router, nil, nil)
if err != nil { log.Fatal(err) }
if generated { return }
```

然后将 `ui/src/lib/services.ts` 中手写的 `Services` 声明替换为 `import type { Services } from "./generated";`。生成的文件只包含类型声明，客户端继续使用 `omniweb.ts`。

## 线协议

单次调用：`POST /omniweb/v1/call`，Content-Type 为 `application/json`。

```json
{"v":1,"id":"42","method":"app.greet","params":{"name":"OmniWeb"}}
```

成功：

```json
{"v":1,"id":"42","result":{"message":"你好，OmniWeb。"}}
```

失败：

```json
{"v":1,"id":"42","error":{"code":"forbidden","message":"Permission denied"}}
```

`result` 与 `error` 必须且只能出现一个；`result: null` 是合法成功。客户端必须校验版本、请求 ID 和结果形状。契约泛型只提供编译期结果类型，不会自动进行业务数据的运行时 schema 校验。

批处理：`POST /omniweb/v1/batch`，请求体是请求数组，响应按输入顺序返回。批量内 ID 不得重复。全部信封在执行前校验；方法本身逐个执行，失败不会回滚已经发生的业务修改。批处理不是事务，也没有自动重试。

错误码：`invalid_params`、`not_found`、`forbidden`、`busy`、`too_large`、`canceled`、`deadline`、`internal`。普通业务错误与 panic 不向浏览器泄露原始错误文本。需要公开业务错误详情的应用应将其设计成显式响应类型。

信封或 HTTP 不合法时返回非 2xx 状态及 `{code,message}`，不执行服务。合法调用中的方法错误返回 200 和带 ID 的 error 响应。

## 容量与安全边界

- 默认请求上限 1 MiB、响应发送上限 4 MiB、批处理上限 64。响应上限在编码后检查，**不能阻止业务函数自己分配过大的结果**。
- Go Router 默认最多 64 个正在执行的调用；TS 客户端默认最多 64 个在途调用。过载返回错误，不无限排队。
- 客户端默认等待 30 秒，允许设置大于 0 且不超过 600 秒的超时。HTTPTransport 将本次调用的毫秒数放在 `X-OmniWeb-Timeout-Ms` 中。取消通过 AbortSignal、fetch 和 HTTP 请求上下文传播。Go 服务与自定义 Transport 必须协作处理取消。
- 桌面本地 HTTP 服务和新建 browser 项目为普通与批量 RPC 设置 `HTTPOptions.MaxCallDuration`，上限为 10 分钟。受信任的宿主配置决定上限，客户端只能缩短它。服务端从客户端预算中预留 5%（最多 1 秒）用于编码和回传，默认调用约有 29 秒处理时间。没有该请求头的旧客户端使用宿主上限。一个批次共用截止时间，超时后尚未执行的方法返回 `deadline`。处理器应检查上下文，已发生的业务修改不会自动回滚或重试。
- 支持 `http.ResponseController` 的连接为普通与批量 RPC 单独设置写期限，处理结束后最多再等待 10 秒写出响应，不改变静态资源、事件或流的超时策略。外部宿主的 `MaxCallDuration` 零值保留原有 HTTP 策略。原生 WKWebView 和 WebView2 消息桥使用独立的 30 秒限制。
- 宿主精确匹配 Host 与 Origin，拒绝缺失/不可信来源、错误媒体类型与压缩请求体；不提供通配 CORS。Vite 代理仅用于开发，不放宽生产来源。
- 权限只从宿主初始化配置传入；请求不接受 grants 字段。权限属于进程内服务策略，不是任意 Go 代码的 OS 沙箱。
- 默认生成程序只绑定 loopback。Origin 校验用于浏览器来源隔离，**不等同于用户身份认证**；本机任意进程可主动构造 HTTP 请求。远程部署需另行实现身份认证和逐用户授权。
- 静态宿主只能接收可信的 client 文件系统；不应指向项目源码或含敏感文件的目录。导航请求可回退 SPA shell；不存在的脚本、隐藏路径、协议路径不会回退。

## 性能口径

批处理减少 HTTP 往返次数，复用 Go 路由避免第二套业务分发器。SDK 不引入第三方运行时依赖，空闲时没有周期定时器。以上是结构特征，不是相对参考框架更快的实测结论。

后续基准必须比较同一业务负载的 IPC 延迟、吞吐、序列化分配、首次可交互时间、开发冷/热构建和空闲内存。当前没有可证明“优于 golet”的等价对照数据。

事件分发按主题查找订阅者。在 Apple M5（darwin/arm64）上，向 1 个订阅者发送整数并取出该事件，五次基准的中位耗时如下。测量范围包括 Go 端 JSON 编码和队列收发，HTTP 和页面渲染耗时需单独测量。

| 订阅其他主题的连接数 | 优化前 | 优化后 |
| ---: | ---: | ---: |
| 0 | 83.27 ns/op | 81.12 ns/op |
| 31 | 404.0 ns/op | 80.88 ns/op |
| 127 | 1,422 ns/op | 79.97 ns/op |

复现命令为 `go test ./omniweb -run '^$' -bench '^BenchmarkEventRouting' -benchtime=400ms -count=5`。

## 类型化事件

在窗口启动前注册主题。将同一个 broker 传给 `omnigo.Options.Events`，然后用 `app.WriteTypeScript` 生成前端契约。权限名称应与应用为可信前端配置的授权一致。

```go
type Progress struct {
    Completed int `json:"completed"`
}
events := omniweb.NewEvents()
publish, err := omniweb.RegisterEvent[Progress](events, "task.progress", "task.read")
if err != nil { return err }
_, err = publish(Progress{Completed: 3})
```

前端使用生成的 `Events` 类型订阅。独立 Web 宿主可通过 `omniweb.GenerateTypeScriptWithEvents(router, events)` 生成相同契约。通过 `events.Register` 注册的动态主题在契约中使用 `unknown`。

```ts
import type { Events } from "./generated";
import { OmniWebEvents } from "./omniweb";

const events = new OmniWebEvents<Events>();
const off = events.on("task.progress", value => console.log(value.completed));
await off.ready;
// 在组件卸载时调用 off()。
```

## 类型化流

在生成前用 `omniweb.BindStream` 注册流，将同一份注册表传给 `omnigo.Options.Streams`。`app.GenerateTypeScript()`、`app.WriteTypeScript(path)` 和生成模式都会输出 `Streams`。独立宿主使用 `omniweb.GenerateTypeScriptContracts(router, events, streams)`，不需要的事件或流注册表可传 `nil`。

```go
streams := omniweb.NewStreams(4)
err := omniweb.BindStream(streams, "records.list", "records.read",
    func(ctx context.Context, limit int, out *omniweb.Channel[string]) (int, error) {
        for i := range min(limit, 100) {
            if err := out.SendContext(ctx, strconv.Itoa(i)); err != nil {
                return i, err
            }
        }
        return max(0, min(limit, 100)), nil
    })
```

应用需要为可信调用方配置 `records.read`。生成的契约描述请求、每条数据和最终返回值，仍由统一 SDK 执行协议校验、取消和消费确认。

```ts
import type { Streams } from "./generated";
import { OmniWebStreams } from "./omniweb";

const client = new OmniWebStreams<Streams>();
try {
    const records = client.call("records.list", 5);
    for await (const row of records) console.log(row);
    console.log(await records.result);
} finally {
    client.close();
}
```

## macOS 主 Web 窗口标题栏

主 WKWebView 在页面开始加载时向 `:root` 写入 CSS 变量，标题栏样式和交通灯位置改变时更新。默认标题栏和全屏使用零边距。Go 控件内嵌的 WebView 和浏览器页面不注入这套脚本。变量值以逻辑像素表示。

| CSS 变量 | 含义 |
| --- | --- |
| `--omnigo-titlebar-height`、`--omnigo-safe-area-inset-top` | 与当前 `TopInset` 相同的顶部保留高度 |
| `--omnigo-titlebar-inset-left`、`--omnigo-titlebar-inset-right` | 标题栏左右控件占用宽度。macOS 右侧为零 |
| `--omnigo-titlebar-controls-left`、`--omnigo-titlebar-controls-right` | 控件距所属窗口边缘的距离。macOS 右侧为零 |
| `--omnigo-titlebar-controls-bottom` | 从窗口顶部到交通灯底部的距离 |

`TitleBarHidden` 和 `TitleBarHiddenInset` 可配合 `WindowOptions.WebTitleBarDrag: true` 启用自定义区域。只在 macOS 11+ 主窗口的原生标题栏高度内启用，交通灯所在的左侧区域保留给系统。页面用 `--app-region: drag` 或 `data-omnigo-drag` 声明区域，用 `--app-region: no-drag` 或 `data-omnigo-no-drag` 排除控件。按钮、链接、输入框、可编辑文本等默认排除。为自定义交互控件显式添加排除标记。系统只接受来自主页面、匹配近期原生鼠标按下事件的单击拖动。

```css
.app-title {
    box-sizing: border-box;
    height: var(--omnigo-titlebar-height, 40px);
    padding-inline-start: calc(var(--omnigo-titlebar-inset-left, 0px) + 12px);
    --app-region: drag;
}
.app-title .actions { --app-region: no-drag; }
```

在 macOS 上执行 `CGO_ENABLED=0 go run ./examples/webview-smoke -titlebar` 检查首屏和重载、样式切换、脚本隔离和合成事件拒绝。运行 `OMNIGO_NATIVE_TITLEBAR_TEST=1 CGO_ENABLED=0 go test -count=1 ./omniwindow/host` 检查 AppKit 坐标、鼠标按下与释放、区域排除和关闭清理。仍需人工验证物理拖动、跨屏移动和全屏动画。
