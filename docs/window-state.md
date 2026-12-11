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
