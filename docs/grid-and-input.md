# Go 网格布局、分段按钮与快捷键录制

示例将 `github.com/herlanai/omnigo/omniui/baseui` 导入为 `ui`。菜单与录制器的状态由窗口工厂创建。每次 `View` 复用同一份状态。按键录制只在焦点位于录制器时生效。

```go
func Settings(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
    menu := &ui.MenuState{}
    launcher := &ui.ShortcutRecorderState{
        Shortcut: ui.KeyShortcut{Alt: true, Key: "Space"},
        Validate: func(k ui.KeyShortcut) error {
            if k.Super && k.Key == "W" {
                return errors.New("已用于关闭窗口")
            }
            return nil
        },
        OnChange: func(k ui.KeyShortcut) {
            env.SetTitle("快捷键 " + k.Accelerator())
        },
    }
    return omnigo.ContentWindowOptions{
        Title: "快捷键", Width: 480, Height: 320,
        View: func() *ui.Element {
            return ui.TrackGrid("settings", ui.GridOptions{
                Columns: []ui.Track{ui.FitContent(), ui.Fr(1).Min(160)},
                ColumnGap: 12, RowGap: 10, AlignItems: ui.GridCenter,
            },
                ui.GridCell{Child: ui.Text("caption", "启动器")},
                ui.GridCell{Child: ui.ShortcutRecorder("binding", "启动器", launcher)},
                ui.GridCell{
                    ColumnSpan: -1, JustifySelf: ui.GridEnd,
                    Child: ui.SplitButton("save", "保存", func() {
                        env.SetTitle("已保存 " + launcher.Shortcut.Accelerator())
                    }, menu, []ui.MenuItem{
                        {ID: "reset", Label: "重置", Action: func() {
                            launcher.Shortcut = ui.KeyShortcut{Alt: true, Key: "Space"}
                        }},
                    }, ui.SplitButtonOptions{Variant: ui.Outline, MenuLabel: "更多操作"}),
                },
            ).Padding(20)
        },
    }, nil
}
```

示例用标题展示录制和按钮回调，不写磁盘。持久化可保存 `KeyShortcut.Accelerator()`，启动时用 `ui.ParseKeyShortcut` 读取，并处理无效设置。

## 网格

- 保留旧的 `ui.Grid` 等宽列入口。需要明确轨道、单元格位置或跨行跨列时使用 `ui.TrackGrid`。大量项目仅构建可见行时用 `ui.GridView`。
- `Fixed(80)` 固定 80 DIP，`FitContent()` 按子项测量，`Fr(2)` 按权重分配剩余空间。`Min(120)` 指定下限，`MinContent()` 让内容决定弹性轨道下限。可换行普通文本按最长分词估算最小宽度。最小尺寸总和过大时可用支持水平滚动的 ScrollArea 包裹。
- 省略 `Columns` 并设置 `AutoColumnWidth: 160`，可随容器宽度重排等宽列，最少一列。明确指定的列或行各最多 128 条。自动增加的行按内容定高。通过 `ColumnGap` 和 `RowGap` 分别指定间隔。
- `Row`、`Column` 从 1 开始，零表示自动放置。两者都指定时先预留位置，显式重叠按声明顺序绘制。未指定位置时依次填充。跨度默认 1，`ColumnSpan: -1` 可跨至最后一列。响应式列数减少时列位置与跨度裁至可用列。绝对定位和弹层不占单元格。Tab 顺序沿用声明顺序。
- `JustifyItems` 与 `AlignItems` 分别设置水平、垂直对齐。`JustifySelf` 与 `AlignSelf` 可覆盖单个子项。支持起点、居中、终点和拉伸。未实现百分比尺寸、基线对齐、自动外边距和按轨道增量重测。

[600 个控件的重复基准](benchmarks/track-grid-2026-12-22.txt)使用同样的 20 列、30 行和预建标签。两种布局的像素输出由 `TestTrackGridEqualColumnsMatchGrid` 对比。Apple M2 Max、Go 1.26.6 下，最终复测的网格构造与 Mount 三轮中位数从 1.155 ms 降至 0.312 ms，分配从约 2.49 MB 降至 0.823 MB。TrackGrid 直接布局每个标签，减少了旧版每个单元格的额外容器。计时不含标签构建、像素绘制和系统呈现。

## 输入

`SplitButton` 的主操作和箭头分别使用 `id+"/action"`、`id+"/menu"`。Tab 在整组停一次，左右键、Home 和 End 在组内导航。主操作使用 Alt+Down 打开菜单，箭头可用上下键打开。菜单使用现有 Go 弹层和键盘逻辑。设置 `ActionDisabled` 可仅禁用主操作。整组禁用或只读时两侧均拒绝修改。未实现工具栏自动折叠和系统原生菜单替换。

点击录制器或聚焦后按 Enter、Space 开始录制。录制时接受带 Ctrl、Alt 或 Super 的常用键和独立 F1 至 F12。普通字符或仅加 Shift 的字符保留录制状态。Escape 取消，Tab 移动焦点并取消，Backspace 或 Delete 清空。失焦、窗口停用、卸载、禁用或只读均结束录制。`Validate` 返回错误时显示提示并继续录制。`OnRecording` 报告开始和结束，`OnChange` 只报告用户改动。

宿主仅能处理系统送达视图的事件。系统保留组合键和优先被菜单处理的命令可能无法录制。应用负责快捷键注册、菜单冲突检查和持久化。macOS arm64 独立模块验证覆盖 AppKit 视图收到的 Alt+K、菜单打开、选择及焦点返回。其他平台和完整辅助功能播报尚未实机验收。
