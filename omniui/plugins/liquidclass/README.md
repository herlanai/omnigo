# LiquidClass · 轻磨砂

LiquidClass 是 OmniGo 的可选 Go 控件插件。它参考 [Liquid UI Kit 的 Frosted 风格](https://github.com/HyperparameterSI/liquiduikit/tree/49cd6c3ec41be371c781e0607dcec4b46f8362ae)，在同一张 Go 画布上采样背景，绘制模糊、渐变高光和柔和的投影。控件返回 `*baseui.Element`，可与现有布局、文本缓冲和焦点系统一起使用。运行时无需 Node.js 或 WebView。

## 试用画廊

在仓库根目录运行以下命令。第一条打开 macOS 原生窗口，后两条分别导出全部示例和参考尺寸的卡片。

```sh
CGO_ENABLED=0 go run ./examples/liquidclass-gallery
CGO_ENABLED=0 go run ./examples/liquidclass-gallery -out build/liquidclass-previews
CGO_ENABLED=0 go run ./examples/liquidclass-gallery -out build/liquidclass-tiles -tiles
```

[画廊目录](../../../examples/liquidclass-gallery/catalog.go) 的前 65 项与参考目录顺序一致，另有 25 个 OmniGo 示例。可用中文或英文搜索，切换背景和明暗模式。要检查弹层打开过程，可搜索 `Select`、`Combobox`、`DropdownMenu` 或 `DatePicker`，在详情页反复展开和收起。导出的静态图只展示选定时刻。

两种导出方式都会生成 `light/` 和 `dark/`。默认导出包含每个示例和总览首页，`-tiles` 仅导出前 65 张卡片。可加 `-scale 2` 查看高分辨率边缘。macOS arm64 上执行 `sh examples/liquidclass-gallery/package.sh` 可生成本地签名的应用与 DMG，输出位置见 [omnigo.json](../../../examples/liquidclass-gallery/omnigo.json)。

## 接入 Go 窗口

```go
package main

import (
    "log"

    "github.com/herlanai/omnigo"
    ui "github.com/herlanai/omnigo/omniui/baseui"
    lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

func main() {
    err := omnigo.Run(omnigo.Options{
        GoWindow: func(omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
            name := ui.NewTextBuffer("OmniGo")
            enabled := true
            var themed *ui.Surface
            return omnigo.ContentWindowOptions{
                Title: "设置", Width: 480, Height: 320,
                BeforeRender: func(s *ui.Surface) error {
                    if themed == s {
                        return nil
                    }
                    if err := s.SetTheme(lc.Theme(false)); err != nil {
                        return err
                    }
                    themed = s
                    return nil
                },
                View: func() *ui.Element {
                    return ui.Column("root", lc.Card("settings",
                        lc.Switch("enabled", "允许编辑", enabled, func(v bool) { enabled = v }),
                        lc.Input("name", "名称", name).Disabled(!enabled),
                        lc.Button("reset", "重置", func() { name.Set("OmniGo") }).Disabled(!enabled),
                    )).Padding(24)
                },
            }, nil
        },
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

把状态和文本缓冲保存在窗口工厂里，重建 `View` 时沿用相同的控件 ID。示例使用浅色主题。动态切换时，只在画布或明暗模式变化时调用 `s.SetTheme(lc.Theme(dark))`，见 [画廊入口](../../../examples/liquidclass-gallery/main.go)。也可继续使用应用自己的主题。

## 组合与迁移

- `lc.Frost(element)` 为现有组合及其子控件设置轻磨砂绘制。子控件显式设置的绘制器优先。需要默认尺寸、内边距和图标配置时直接使用对应的 `lc` 构造函数。
- `lc.PanelWithMaterial` 支持默认的 `lc.Frosted`、低对比度分组用的 `lc.Thin`、带折射的 `lc.Clear` 和实色的 `lc.Opaque`。采样只涉及同一画布内已经绘制的背景，无法读取窗口背后的桌面。快照不可用时轻磨砂退回着色填充。
- 从 `baseui` 迁移时，`lc.ButtonGroup` 接收 `[]ui.ToolbarItem` 和纵排标志，`lc.DropdownMenu` 接收触发元素，`lc.Tabs` 可附加内容面板。编辑器、树和虚拟列表沿用原有状态与交互。图像、图标和自绘内容保留调用方的像素与绘制逻辑。
- [原有 glass 包](../../baseui/glass/README.md) 仍可单独使用。其单值 `glass.RangeSlider` 对应 `lc.ValueSlider`。双滑钮用 `lc.RangeSlider`，状态与配置分别为 `ui.RangeSliderState` 和 `ui.RangeSliderOptions`。
- [音视频控件](media.go) 提供进度、播放状态和操作回调。应用负责解码、声音输出和提供视频帧。接入播放器时可用 `MediaState.ExternalClock`、`OnChange` 和 `VideoOptions.DrawFrame`。

## 验证范围

```sh
CGO_ENABLED=0 go test ./omniui/plugins/liquidclass ./examples/liquidclass-gallery
CGO_ENABLED=0 go test ./tests/architecture -run '^TestExternalLiquidClass$'
```

[外部模块测试](../../../tests/architecture/liquidclass_test.go) 核对返回单个 `*Element` 的公开构造函数及混用示例。[画廊测试](../../../examples/liquidclass-gallery/gallery_test.go) 检查明暗挂载、导航与代表性画面。目录数量和签名检查不能证明所有状态都与参考一致。Go 字体度量、菜单布局和动画与浏览器渲染仍可能有差异。参考项目的许可见 [LICENSE-LiquidUIKit](LICENSE-LiquidUIKit)。
