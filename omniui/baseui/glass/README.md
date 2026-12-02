# OmniUI Glass 控件

`glass` 是可单独导入的 Go 控件包。它借鉴 [Glisse](https://github.com/0kzh/glisse) 的半透明材质、胶囊轮廓和方向性亮边。可以在一个布局里同时使用 `glass` 和 `baseui`。

```go
import (
    ui "github.com/herlanai/omnigo/omniui/baseui"
    "github.com/herlanai/omnigo/omniui/baseui/glass"
)

// 在 GoWindow 工厂中初始化，供 View 多次调用。
name := ui.NewTextBuffer("")
view := func() *ui.Element {
    return glass.Panel("settings",
        ui.Heading("title", "Preferences", 2),
        glass.Input("name", "Display name", name).Placeholder("Display name"),
        glass.Button("save", "Save", func() {
            save(name.String())
        }).Variant(ui.Primary),
    )
}
```

`save` 是由应用提供的函数。可使用既有的 `Width`、`Disabled`、`ReadOnly` 等 Element 配置。按钮默认使用中性的玻璃外观，`ui.Primary` 使用当前主题的强调色。

| 用途 | 构造函数 |
| --- | --- |
| 容器和提示 | `Panel`、`Dialog`、`Badge` |
| 动作 | `Button` |
| 文本 | `Input`、`Textarea` |
| 选择 | `Checkbox`、`Switch`、`SegmentedControl`、`Select` |
| 导航与动作 | `TabBar`、`Sidebar`、`Toolbar`、`IconButton`、`Toggle`、`Menu` |
| 表单 | `Stepper`、`SearchField`、`RadioGroup`、`Combobox`、`DatePicker` |
| 浮层 | `Popover`、`Sheet`、`AlertDialog` |
| 编辑与组织 | `NumberInput`、`TimeInput`、`TokenField`、`Accordion` |
| 浏览与辅助 | `Breadcrumb`、`Pagination`、`ContextMenu`、`HoverCard` |
| 数值 | `Slider`、`Progress` |

`PanelWithMaterial` 提供 `Regular`（磨砂）、`Clear`（清透折射）和 `Opaque`（实色）三种材质，可按应用的透明度偏好选择。

`Panel` 和 `Dialog` 的子控件各自决定外观。`SegmentedControl` 和 `Select` 也会为自己创建的选项绘制玻璃材质。布局、键盘导航、文本编辑和无障碍语义由 `baseui` 提供。

材质根据当前 Surface 主题自动选择明暗配色，并在 Go CPU 渲染器中将渐变色和亮边与已绘制背景做 alpha 合成。现阶段的光学效果包括透明度和边缘高光，面板和弹层会采样当前 Go 画布，做分离式模糊并沿圆角边缘偏移采样，形成折射效果。超过画布快照预算时使用半透明渐变。建议将材质用于有明暗变化的背景，文字和暗色版式沿用当前主题的前景色。

```sh
CGO_ENABLED=0 go run ./examples/glass-gallery
CGO_ENABLED=0 go run ./examples/glass-gallery -png build/glass-gallery
```

第一条命令打开可交互的 macOS 窗口。第二条命令离屏导出 2× DPI 的明暗预览。

### Studio 重绘基准

```sh
CGO_ENABLED=0 go test ./examples/studio/internal/demos -run '^$' -bench '^BenchmarkGlassWorkspace$' -benchmem -benchtime=3x -count=3
```

Apple M5、macOS arm64、1040×840 DIP 的浅色 Workspace，挂载并预热一次后复用目标位图。三轮测量的中位数如下。

| 输出比例 | 优化前 | 优化后 |
| --- | ---: | ---: |
| 1× | 54.7 ms/帧 | 16.0 ms/帧 |
| 2× | 153.8 ms/帧 | 42.3 ms/帧 |

每次重绘分配的内存约从 15.3 MB 降至 6.1 MB。该基准包括 Go 绘制和背景合成。首次打开时生成背景、窗口缩放后的缓存重建、布局挂载和 AppKit 显示提交均在计时范围之外。
