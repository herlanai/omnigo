# Bloub 动态头像

参考 [Bloub Playground](https://bloub.meowsora.com/) 和[上游头像接口](https://github.com/meowsora/bloub/blob/main/docs/avatars.md)，为 OmniUI 提供两个可选 Go 控件。图形、眼睛和毛绒纤维都在本地绘制，不需要 React、浏览器、外部贴图或网络。没有引入上游实现和角色素材。

```go
import (
    "image/color"

    ui "github.com/herlanai/omnigo/omniui/baseui"
    "github.com/herlanai/omnigo/omniui/plugins/bloub"
)

func avatars() func() *ui.Element {
    var flat, plush bloub.State
    thinking := false
    return func() *ui.Element {
        o := bloub.Options{
            Size: 112, Shape: bloub.Cloud, Expression: bloub.Curious,
            Color: color.NRGBA{R: 125, G: 87, B: 238, A: 255},
            Follow: true,
        }
        label := "Assistant"
        if thinking {
            o.Mode, label = bloub.Thinking, "Assistant is thinking"
        }
        return ui.Column("chat",
            ui.Row("faces",
                bloub.BloubBot("flat", label, &flat, o),
                bloub.PlushBot("plush", label, &plush, o)),
            ui.Switch("busy", "Thinking", thinking, func(v bool) { thinking = v }),
        )
    }
}
```

在窗口工厂里调用一次 `avatars()`，将返回的函数交给 `ContentWindowOptions.View`。每个头像独占一个 `State`，跨视图重建保留。使用下方的循环或定格代码时还需导入 `time`。

## 外观和动作

| 字段 | 可选值或用途 |
| --- | --- |
| `Shape` | Ghost、Circle、Pebble、Squircle、Capsule、Triangle、Hexagon、Cloud、Droplet、Square、Diamond、Pentagon、Jellyfish、Octopus |
| `Expression` | Neutral、Attentive、Surprised、Excited、Happy、Laughing、Angry、Sad、Scared、Wary、Confused、Curious、Proud、Shy、Unimpressed、Sleepy |
| `Mode` | Idle、Thinking、Wink、Wide、Notify、Asleep、Failed、Orbit、Burst |
| `Color`、`Eyes`、`Badge` | 使用 `color.NRGBA`。零透明度选用默认色，眼睛根据身体颜色自动选择明暗 |
| `Size` | 默认 96 DIP，最大 1024 DIP。可用控件的布局参数改变外框，头像在框内居中 |
| `Follow` | 在 Idle 和 Orbit 时看向同一窗口内的指针。移出窗口或取消后恢复自然视线 |

扁平头像在 Thinking 时变为三个跳动的圆点，毛绒头像在头顶显示圆点。Wink、Wide、Asleep 和 Failed 使用动作自身的眼睛姿态。Notify 显示提示徽标。控件默认使用图片语义，应用应提供能表达当前业务状态的无障碍名称。

## 播放与生命周期

```go
o.Cycle = []bloub.Step{
    {Mode: bloub.Idle, Duration: 3 * time.Second},
    {Mode: bloub.Thinking, Duration: 2 * time.Second},
    {Mode: bloub.Wink, Duration: time.Second},
}
```

- 非空 `Cycle` 循环播放，每段时长必须为正。切换动作或更换序列从头开始。同一配置重建不会重置进度。
- `Paused` 暂停时钟和视线。将 `FrozenAt` 设为某个 `time.Duration` 的指针，可在指定时间采样静止图，传零时长可取首帧。设回 `nil` 继续原时钟。
- 自定义按钮内可使用 `state.Preview(p, bounds, bloub.Plush, o, 150*time.Millisecond)` 绘制定格图。它使用显式时间，不改变动画进度。
- 由 `Surface.Advance` 驱动，无独立 goroutine、定时器或全局缓存。隐藏、禁用、只读、窗口挂起和卸载时不再请求帧。开启 `Theme.ReduceMotion` 时使用静态姿态。单个状态最多缓存一张 768×768 的身体位图，超出后按布局缩放。改变颜色、轮廓或像素尺寸会重建纹理。

## 试用

在 Studio 的插件列表打开 **Bloub · 动态头像**，或在仓库根目录运行以下命令。

```sh
CGO_ENABLED=0 go run ./examples/bloub
CGO_ENABLED=0 go run ./examples/bloub -png build/avatar-lab/frames
CGO_ENABLED=0 go test ./omniui/plugins/bloub ./examples/bloub/...
sh examples/bloub/package.sh
```

最后一条命令在 macOS arm64 上生成本机签名的 Avatar Lab 和 DMG。演示提供 12 种颜色，调用方可直接传自定义颜色。当前实现未包含上游具名角色、WebGL 变形转场、全部粒子状态及时间轴编辑。
