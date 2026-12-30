# OmniUI Glass 控件

需要 Liquid UI Kit 的 **Frosted · 轻磨砂** 风格时，使用独立的 [LiquidClass 插件](../../plugins/liquidclass/README.md) 和[原生画廊](../../../examples/liquidclass-gallery)。下文描述原有 `baseui/glass` 包的 API 和透镜效果。两个包通过 [glasskit](../../internal/glasskit) 共享异步按钮、日期滚轮、搜索和通知等行为，各自绘制材质。

`glass` 是可单独导入的 Go 控件包。半透明材质最初借鉴了 [Glisse](https://github.com/0kzh/glisse)。本轮参考 [Liquid Glass UI](https://github.com/bilalgursen/liquid-glass) 的透镜和交互效果，用 Go 实现背景折射、边缘色散、方向高光和弹性反馈。可以在一个布局里同时使用 `glass` 和 `baseui`。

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

## 组件与行为

按 [Liquid Glass UI 组件表](https://github.com/bilalgursen/liquid-glass#the-set) 核对。表中列出 20 个组件和一个转场函数的 Go 入口及行为边界。[Glass Gallery](../../../examples/glass-gallery/main.go) 和 Studio 中的轻磨砂演示现已改用 LiquidClass。

| 参考项 | Go 入口 | 已实现的主要行为 |
| --- | --- | --- |
| GlassButton | `Button`、`IconButton` | 指针高光、按压回弹、键盘激活、主题强调色 |
| GlassActionButton | `ActionButton` | 端部水滴融合，运行中防重入，成功保持，失败可重试 |
| GlassTabs | `Tabs`、`TabBar` | 共用移动选中透镜，方向键导航，跳过禁用选项 |
| GlassBadge | `Badge` | 文本更新时从侧边滑入，保持单行 |
| GlassSlideToConfirm | `SlideToConfirm` | 从滑钮起拖，末端释放提交，提前释放或丢失捕获回弹 |
| GlassCard | `Card`、`PanelWithMaterial` | 逐帧采样，磨砂、清透和实色面板 |
| GlassButtonGroup | `ButtonGroup` | 整组共用表面，等宽横排或纵排，单个 Tab 停靠点 |
| GlassDropdownMenu | `DropdownMenu` | 可传按钮或按钮组。传入按钮组时由末项打开，其他动作保持独立 |
| GlassPopover | `Popup`、`Popover` | 组合触发器或独立锚点，视口避让、Escape 和焦点恢复 |
| GlassMenu | `Menu` | 嵌套菜单、分隔线、勾选、单选和快捷键提示。应用负责注册全局快捷键 |
| GlassDialog | `Dialog`、`AlertDialog` | 遮罩渐入、弹层显现、焦点隔离 |
| GlassAccordion | `Accordion` | 单项或多项展开、方向键切换、内容逐步显现 |
| GlassToaster | `Toaster` | 非模态堆叠、展开、整卡滑动关闭、操作按钮、悬停和聚焦暂停倒计时 |
| GlassDateReel | `DateReel` | 日期、时间或两者，拖动惯性、滚轮、数字输入、键盘和辅助功能调整 |
| RangeSlider | `RangeSlider`、`Slider` | 单值调节、步进、可选轨道色、按压放大透镜。双值场景用 `ui.RangeSlider` |
| Switch | `Switch` | 状态切换时滑钮膨胀，支持中途反转 |
| Checkbox | `Checkbox` | 透明表面、选择过渡和键盘勾选 |
| GlassSearch | `Search` | 可选搜索层、本地过滤、异步结果、乱序保护、方向键选择和输入法 |
| GlassInput | `Input`、`InputWithOptions` | 原生编辑、撤销、组合输入。增强入口提供分离式清除按钮、校验和报错 |
| GlassSelect | `Select` | 弹层展开、选项定位、键盘搜索、焦点恢复 |
| sweepPage | `SweepPage` | 四向、四色波带，可带旧画面逐步揭开新页面 |

`Lens` 为自有内容提供可调折射、模糊、放大与着色。`Panel`、`SegmentedControl` 等既有构造函数继续可用。使用 `ui.MenuItem` 的 `Radio` 字段时，同组选项指向同一字符串，值为选中项的 ID。`MenuItem` 与 `SurfaceAppearance` 增加了字段，外部模块如使用未指定字段名的结构体字面量，需改用具名字段。

## 状态与生命周期

在窗口工厂内创建状态，事件后用同一状态和稳定 ID 重新构造视图。所有完成回调均须回到 UI goroutine。异步任务可通过 `omnigo.Task` 传递结果。下例中的 `env` 来自窗口工厂，`save` 由应用实现并接受取消信号。

```go
var action glass.ActionState
var notices glass.ToasterState
view := func() *ui.Element {
    return ui.Column("root",
        glass.ActionButton("save", "Save", &action, glass.ActionOptions{
            Start: func(finish func(error)) {
                err := omnigo.Task(env, save, func(title string, err error) {
                    finish(err)
                    if err == nil {
                        notices.Add(ui.ToastOptions{Title: title, Duration: 4 * time.Second})
                    }
                })
                if err != nil {
                    finish(err)
                }
            },
        }),
        glass.Toaster("notices", &notices),
    )
}
```

- `ActionState.Reset` 和 `SlideState.Reset` 让控件可再次触发，并作废旧完成回调。业务工作仍需自行响应取消。滑动确认也可按 Right 或 End 准备，再按 Enter 提交。Escape 取消准备。
- `DateReelState.Value` 使用调用方时区。切换月份或年份时，日期会限制在目标月最后一天以内。当前提供公历、英文月份、24 小时制和分钟精度。日期与时间列可分别用 `DateOnly`、`TimeOnly` 或 `DateAndTime` 选择。
- `SearchState.Refresh(layers)` 用于应用直接改写查询词后的异步刷新。用户提交的编辑会自动调用它。结果按来源、选项 ID 区分。远端工作可通过 `omnigo.Task` 返回，过期回调不会替换新结果。
- `ToasterState` 复用 `ui.ToastManager`。用同一个 ID 再次 `Add` 可以把处理中通知更新成结果。零时长一直保留，关闭窗口时无需回收独立计时器。
- `SweepState.Start(previous)` 接受独立的旧页面位图。示例在切换页面的 `BeforeRender` 中调用 `Surface.Render()` 一次，平时不抓帧。传入 `nil` 时只显示新页面上的波带。旧画面在结束、停止或卸载时释放。

### 其他可组合控件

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

`PanelWithMaterial` 提供 `Regular`（磨砂）、`Clear`（清透）和 `Opaque`（实色）三种材质，可按应用的透明度偏好选择。

`Panel` 和 `Dialog` 的子控件各自决定外观。`SegmentedControl` 和 `Select` 也会为自己创建的选项绘制玻璃材质。布局、键盘导航、文本编辑和无障碍语义由 `baseui` 提供。

磨砂面板在中心模糊已绘制的背景，接近边缘时逐渐显露更清晰的折射图像。参考 LiquidUI 的边缘处理，玻璃的折射和高光分开计算。折射区域与中心采用相同的着色比例，高光只在最外侧约 1 DIP 内按输出分辨率绘制，从左上角到右下角形成两处强弱不同的反光。清透面板保留中心细节。实色面板使用主题表面色，不读取背景。三种材质都保留独立的子控件样式。可用父容器的 `PaintSurface` 先绘制带有线条或色块的背景，滚动时能看到折射随背景变化。

- 按钮的高光会跟随指针横向移动，按下和释放时使用阻尼弹簧。滑块拖动时扩大滑钮，开关切换时放大轨道，分段选择和标签栏共用滑动选中层。视觉形变不改变命中范围。
- 过渡由 `Surface.Advance` 和 `NextWakeup` 驱动。静止后不再请求动画帧。设置 `Theme.ReduceMotion` 可直接切换状态。
- 控件与 `omniui/plugins/glass.Box` 共用透镜。满足[设备和尺寸条件](../gpu/README.md#着色器与玻璃)时直接在设备内采样和合成，其他场景走 CPU。采样范围限于同一 Go 画布，无法读取窗口背后的桌面。背景按逻辑像素采样，轮廓和文字按输出 DPI 绘制。超过快照预算时退回主题着色。按钮和清除动作采用局部水滴融合。任意多块玻璃互融、窗口背后的原生材质、WebGL 着色器、通知引起的全页涟漪和弹层逆向收起尚未实现。折叠区按目标高度布局后逐步显现，不连续重排邻项。

```sh
CGO_ENABLED=0 go run ./examples/glass-gallery
CGO_ENABLED=0 go run ./examples/glass-gallery -png build/glass-gallery
```

第一条命令打开可交互的 macOS 窗口。第二条命令离屏导出 2× DPI 的明暗预览。两者展示的都是 LiquidClass 材质。验证本包的原有透镜效果可运行 `CGO_ENABLED=0 go test ./omniui/baseui/glass`。

执行 `sh examples/glass-gallery/package.sh` 可在 macOS arm64 上构建本机签名的应用和 DMG，产物位于 `build/glass-suite/`。示例里的预设保存在窗口内存中，排期只触发演示通知，不会写入系统日历或启动音频。

交互回归见 [suite_test.go](suite_test.go)、[画面测试](lens_test.go) 和 [Gallery 窗口测试](../../../examples/glass-gallery/main_test.go)。

### Studio 重绘基准（组件扩充前的光学优化）

以下数据记录旧版 Studio 使用本包时的表现。当前工作区的同名基准使用 LiquidClass，历史数据不适用于新版材质。

```sh
CGO_ENABLED=0 go test ./examples/studio/internal/demos -run '^$' -bench '^BenchmarkGlassWorkspace$' -benchmem -benchtime=10x -count=5
```

在 Apple M5、macOS arm64 上运行 1040×840 DIP 的浅色 Workspace，挂载并预热一次后复用目标位图。基线为 `dfbecf6`。两版测试程序交替运行，各取五轮的中位数，详见[原始测量](../../../docs/benchmarks/glass-2026-12-22.txt)。

| 输出比例 | 优化前 | 优化后 |
| --- | ---: | ---: |
| 1× | 21.6 ms/帧 | 9.2 ms/帧 |
| 2× | 69.3 ms/帧 | 14.7 ms/帧 |

每次重绘的总分配量约从 6.10 MB 降至 4.13 MB，2× 的分配次数从 119 增至 175。该基准包括 Go 离屏绘制、圆角影像合成和材质计算。首次生成背景、窗口缩放后的缓存重建、布局挂载和 AppKit 显示提交均在计时范围之外。
