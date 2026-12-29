# Cera UI · 素瓷

Cera UI 是可按需导入的纯 Go 控件库。组件与 [baseui](../baseui/README.md) 共用布局、焦点、输入法、辅助功能树和绘制器，桌面端可用 `CGO_ENABLED=0` 构建，无需 WebView 或前端运行时。样式和交互参考 OpenVibeKit 的 `CeraUI/`，核对版本为 `7078aef6f482e150fa95ffd86c467ef895f5796b`，见 [MIT 许可](LICENSE-CeraUI)。

## 运行画廊

从 OmniGo 仓库根目录运行以下命令。画廊支持按中英文名称或分类搜索、逐项切换组件、切换釉色、表面效果和明暗模式。

```sh
CGO_ENABLED=0 go run ./examples/ceraui-gallery
```

[组件目录](../../examples/ceraui-gallery/catalog.go) 的 82 个条目各有同名的 `Theme` 方法和可单独挂载的示例。

| 分类 | 数量 | 代表组件 |
| --- | ---: | --- |
| [基础控件](../../examples/ceraui-gallery/controls.go) | 17 | Calendar、Dial、LevelSlider、TimePicker、Countdown、Switch、Rating |
| [表单](../../examples/ceraui-gallery/fields.go) | 17 | UploadPanel、PinInput、ColorPicker、DateRangePicker、Combobox、Transfer |
| [导航](action_dock.go) | 6 | ActionDock、Tabs、Steps、Pagination |
| [浮层](overlays.go) | 7 | Dialog、Sheet、Drawer、Command |
| [展示](../../examples/ceraui-gallery/display.go) | 18 | Surface、Card、Carousel、Tree、Splitter、DataTable |
| [反馈](feedback.go) | 7 | Alert、Toast、ProgressRing、Skeleton |
| [图表](charts.go) | 8 | MetricCard、Sparkline、AreaChart、RadarChart、RadialChart |
| [媒体](media.go) | 2 | VideoPlayer、AudioPlayer |

## 在 Go 窗口中使用

在窗口工厂中调用一次 `settingsView`，将返回的函数赋给 `ContentWindowOptions.View`。文本缓冲区、选择状态和其他可变数据需要跨帧保留。元素 ID 在同一个窗口内应唯一且稳定。

```go
import (
    ui "github.com/herlanai/omnigo/omniui/baseui"
    c "github.com/herlanai/omnigo/omniui/ceraui"
)

func settingsView(theme c.Theme, save func(string)) func() *ui.Element {
    name := ui.NewTextBuffer("")
    enabled := false
    return func() *ui.Element {
        return theme.Surface("panel",
            theme.Input("name", "工作室", name, c.InputOptions{Placeholder: "名称"}),
            theme.Switch("enable", "启用", enabled, func(v bool) { enabled = v }),
            theme.Button("save", "保存", func() { save(name.String()) },
                c.ButtonOptions{Variant: c.Primary}).Disabled(!enabled),
        ).Padding(24).Gap(16)
    }
}
```

用 `theme := c.CeraProvider(false, c.Celadon, c.Raised)` 创建浅色青瓷主题。`c.Theme{}` 默认使用浅色象牙白和浮起效果。可复制主题后修改字段，为子树设定独立外观。

- `Glaze` 支持象牙白 `Ivory`、青瓷 `Celadon`、雾蓝 `Mist`、胭脂 `Rose`、丁香 `Lilac`。
- `Finish` 支持浮起 `Raised`、内凹 `Inset`、平面 `Flat`。槽、按键和面板分别绘制阴影、边缘高光与渐变。
- `Dark` 切换明暗。离屏渲染使用 `ui.NewSurface(w, h, theme.Base())`。原生窗口在 `BeforeRender` 中仅当 Surface 或主题改变时调用 `s.SetTheme(theme.Base())`，避免每帧清空字体缓存和打断按压。可切换主题的窗口应在每次 View 中读取当前主题，见[画廊入口](../../examples/ceraui-gallery/main.go)。

## 对接应用

- `DataTable` 固定表头，默认总高度最多 220 个逻辑像素。自定义视口请设置 `DataTableState.MaxHeight`（包括表头，高于 46 且不超过 16384），直接覆盖元素的 `Height` 不会改变预加载范围。表格按 39 像素行高创建可见行，并在上下各预加载两行。请在每次 `View` 中复用同一个 `DataTableState`。手动使用 Surface 时，滚动、排序或数据更新后要重新构建表格并调用 `Mount`。行 ID 中的数字代表当前显示顺序，离开预加载范围的行不在挂载树中。
- 表格排序只维护行索引，保留原数据顺序。默认 `Revision == 0` 时，每次构建会核对当前排序列的值，支持直接修改行数据。大表可将 `Revision` 初始设为 1，在替换、增删、修改或重排行时递增，避免滚动时逐行核对。切换列、方向、区域语言或数值排序模式会自动重建索引。
- 上传面板通过 `UploadOptions.OnBrowse` 请求选择文件。应用将元数据传给 `UploadState.Select`，并在 `OnUpload` 中负责传输。后台任务监听 `UploadRequest.Context`，通过 UI 线程更新 `Progress` 和 `Finish`。释放时调用 `Clear` 取消进行中的请求。
- 画廊的[上传示例](../../examples/ceraui-gallery/studio.go)只模拟选择和进度，不访问磁盘文件或上传到网络。窗口失焦时暂停刷新，重新激活后按经过的时间更新。应用中的真实上传任务可独立于窗口帧时钟运行。
- 媒体控件提供播放状态、进度、音量、倍速等操作。应用提供解码后的 `VideoOptions.FrameAt` 和全屏回调，或将 `MediaState.StereoPCM` 返回的回调交给音频输出设备。画廊使用生成的视频帧与静音示例，详见[数据与媒体示例](../../examples/ceraui-gallery/data.go)。
- 组件状态和窗口操作归 UI 线程所有。后台工作可使用 `env.RunTask` 并返回更新界面的回调。不要跨帧持有 Painter。

## 验证和打包

```sh
CGO_ENABLED=0 go test ./omniui/baseui ./omniui/ceraui ./examples/ceraui-gallery
CGO_ENABLED=0 go run ./examples/ceraui-gallery -out build/ceraui-gallery
sh examples/ceraui-gallery/package.sh
```

离屏命令为每种明暗模式生成 82 张组件图，以及画廊、上传场景、日历设置图。可追加 `-scale 2` 渲染高分辨率图片。打包脚本用于 macOS arm64，在 `build/ceraui-0.1.0/` 中输出应用和带 Applications 快捷方式的 DMG。打包工具会拒绝覆盖现有发布目录，重复发布前请在 [omnigo.json](../../examples/ceraui-gallery/omnigo.json) 中更新版本和目标目录。

### 参考图复测

在 macOS 上，若只读参考仓库位于相邻的 `../openvibekit`，可运行以下命令。仅测试读取解码后的图片，应用和库不依赖这些文件。

```sh
refs=$(mktemp -d)
for name in studio calendar components dark celadon mobile; do
  sips -s format png "../openvibekit/CeraUI/$name.webp" --out "$refs/$name.png"
done
CERA_REFERENCE_PNGS="$refs" CGO_ENABLED=0 go test -count=1 -v -run Reference ./examples/ceraui-gallery
```

[对照测试](../../examples/ceraui-gallery/gallery_test.go) 按原图尺寸取固定区域，对各像素的 R、G、B 通道计算平均绝对误差。下表记录 macOS arm64、1 倍渲染的结果，范围为 0 到 255，越低越接近。WebP 压缩、字体栅格化、阴影边缘和像素取整都会影响结果。

| 参考图 | 取样范围 | 平均绝对误差 |
| --- | --- | ---: |
| studio | 整图 960 × 720 | 2.21 |
| studio | 上传面板 / 悬浮导航 | 3.53 / 3.53 |
| dark | 上传面板 / 悬浮导航 | 3.67 / 6.93 |
| celadon | 上传面板 / 悬浮导航 | 5.14 / 4.61 |
| mobile | 窄屏上传面板 / 悬浮导航 | 7.70 / 7.36 |
| calendar | 日历设置弹窗 | 5.83 |
| components | 旋钮 / 刻度滑块 / 时间选择器 | 5.79 / 10.83 / 6.16 |

以上为选定静态画面的对照。未逐帧核对所有变体和交互动效。标签输入按每组三项排列，Toast 沿用 baseui 的右下角定位，文字换行及窄屏布局与浏览器可能有差异。窄屏图对照仅验证 Go 离屏布局，不代表移动平台实机验证。原有 [baseui 能力审计](../../docs/compatibility/controls/README.md) 单独维护。
