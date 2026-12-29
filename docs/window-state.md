# Go 窗口状态、异步任务与测试

简单计数器仍可用普通变量。当多个控件共享状态、需要缓存计算结果或加载数据时，可以在窗口工厂中创建信号。下面的工厂可同时传给 `omnigo.Options.GoWindow` 和 `apptest.Open`。

```go
package inbox

import (
    "context"
    "fmt"

    "github.com/herlanai/omnigo"
    ui "github.com/herlanai/omnigo/omniui/baseui"
    "github.com/herlanai/omnigo/omniui/state"
)

func Window(load func(context.Context) (int, error)) func(omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
    return func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
        scope := &state.Scope{Invalidate: env.Invalidate}
        count := state.New(scope, 0)
        busy := state.New(scope, false)
        message := state.New(scope, "")
        title := state.Memo(func() string {
            return fmt.Sprintf("未读消息 (%d)", count.Get())
        }, count)

        refresh := func() {
            if busy.Get() { return }
            busy.Set(true)
            err := omnigo.Task(env, load, func(n int, err error) {
                scope.Batch(func() {
                    busy.Set(false)
                    if err != nil {
                        message.Set(err.Error())
                        return
                    }
                    count.Set(n)
                    message.Set("")
                    env.SetTitle(title.Get())
                })
            })
            if err != nil {
                busy.Set(false)
                message.Set(err.Error())
            }
        }
        return omnigo.ContentWindowOptions{
            Title: title.Get(), Width: 420, Height: 260,
            View: func() *ui.Element {
                return ui.Column("root",
                    ui.Text("title", title.Get()),
                    ui.Button("refresh", "刷新", refresh).Disabled(busy.Get()),
                    ui.Text("status", message.Get()),
                ).Padding(20).Gap(12)
            },
        }, nil
    }
}
```

- 在 UI goroutine 读写信号。相等的值不会触发通知。`Batch` 内的写入立即可读，最外层返回时合并通知。宿主仍可能因输入或任务完成而重绘。
- `Memo` 按需计算，需显式列出所有依赖，遗漏会造成缓存过期。计算函数应保持纯净。窗口之间分别创建状态，避免全局引用留住窗口回调。
- `Task` 的直接返回值报告参数和窗口状态错误。业务结果在 UI 回调中处理。加载函数应将收到的上下文传给网络或数据库调用。关窗会取消上下文并丢弃迟到的回调，无法强制终止忽略取消的工作。原生宿主记录工作函数的 panic，业务错误应通过 error 返回。并发任务的完成顺序不固定。
- 整个应用共享的长期任务继续使用 `omnigo.Background`。窗口关闭前需要执行的资源清理请放在 `ContentWindowOptions.Close`，不要依赖任务完成回调。

## 不打开系统窗口的测试

将以下代码保存为同包的 `window_test.go`，执行 `go test .`。

```go
package inbox

import (
    "context"
    "testing"

    "github.com/herlanai/omnigo/apptest"
)

func TestRefresh(t *testing.T) {
    create := Window(func(context.Context) (int, error) { return 3, nil })
    w, err := apptest.Open(t.Context(), false, create)
    if err != nil { t.Fatal(err) }
    defer w.Close()
    if err := w.Click("refresh"); err != nil { t.Fatal(err) }
    if ran, err := w.Step(); !ran || err != nil { t.Fatal(ran, err) }
    if w.Title != "未读消息 (3)" { t.Fatal(w.Title) }
}
```

`Open` 的第二个参数选择深色主题。`Click` 按元素中心坐标派发按下和抬起事件。`Step` 在测试 goroutine 同步执行一个排队任务及回调，可用 `w.Surface.Advance` 设置动画时间。直接操作 Surface 后用 `w.Render()` 重建视图。测试替身不运行应用服务、原生事件循环或 WebView，无法验证真实并发、系统窗口交互或原生剪贴板。

## 用信号局部刷新 Go 窗口

对于常更新的文本、尺寸、进度或禁用状态，可以给窗口开启 `RetainOnBindingChange`。绑定接收 `state.New` 的信号或 `state.Memo` 的派生值。所有读写均在窗口的 UI goroutine 进行。

```go
func Counter(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
    count := state.New(nil, 0)
    title := state.Memo(func() string { return fmt.Sprint(count.Get()) }, count)
    limit := state.Memo(func() bool { return count.Get() >= 10 }, count)
    progress := state.Memo(func() float64 { return float64(count.Get()) / 10 }, count)
    return omnigo.ContentWindowOptions{
        Title: "Counter", Width: 400, Height: 220,
        RetainOnBindingChange: true,
        View: func() *ui.Element {
            return ui.Column("root",
                ui.Text("count", "").Width(120).BindText(title),
                ui.Progress("progress", "完成度", 0).BindValue(progress),
                ui.Button("add", "增加", func() {
                    count.Set(count.Get() + 1)
                }).BindDisabled(limit),
            ).Padding(20)
        },
    }, nil
}
```

- 桌面宿主合并通知，在刷新时读取有变化的绑定。此路径跳过 `View` 和 `AfterMount`，仍执行 `BeforeRender`。没有待更新绑定的帧沿用原有流程。回调中通过 `Get` 读取最新值，避免捕获旧快照。
- 如果同一操作还改变了树结构、虚拟列表数据、弹层或其他未绑定属性，更新全部状态后调用 `env.Invalidate()` 请求完整重建。已有 `Scope{Invalidate: env.Invalidate}` 继续发起完整重建。只绑定属性的信号可传 nil，或使用不设置 Invalidate 的 Scope。
- `BindText` 可用于 Text、Button 和 Badge。文本几何可证明稳定（例如单行 Text 在 Row 中设置 Grow）时只标记重绘，换行或自然尺寸变化可触发重新布局。手动指定的 Label 保留原值。Slider 和 Progress 支持 `BindValue`，滑块仍通过回调更新模型。禁用状态变化会重新挂载已有树以检查继承、焦点和输入法。
- `BindWidth` 和 `BindHeight` 接受 `state.Value[float64]`。单位为逻辑像素，零沿用自动尺寸，传入 nil 解除绑定。宽高和文本变化在一批内校验和布局。负数、无穷大或 NaN 会使整批刷新失败，保留原有几何和文本。修正信号后可重试。
- 自定义宿主在 UI 线程调用 `Surface.FlushBindings()`。可用 `SetBindingInvalidator` 安排后续刷新，回调内不能同步挂载或刷新。组件卸载及 Surface 关闭时取消订阅。`apptest.Window.Render` 走相同的刷新分支。

### 可复测的挂载成本

运行 `CGO_ENABLED=0 go test ./apptest -run '^$' -bench '^BenchmarkLabelRefresh3000$' -benchmem -benchtime=500ms -count=3`。在 Apple M2 Max、darwin/arm64、Go 1.26.6 下，更新 3,000 行非虚拟列表中可见的第 4 行标签。每行包含一个弹性文本和一个按钮，宽 800、高 600 的窗口，上方另有输入框。

[三轮记录与采样摘要](benchmarks/retained-bindings-2026-12-22.txt)中，全量重建中位数为 13.641 ms、25.65 MB 分配、3,000 行构建，绑定路径为 90.85 ns、零分配、零行构建。基准检查末次可访问值和几何。像素一致性另由 `TestBindingFlushMatchesRebuild` 验证。计时仅含信号写入与刷新，不含初次订阅、像素绘制、原生辅助功能、窗口调度和呈现，不推断端到端帧率或跨框架倍率。
