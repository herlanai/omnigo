# Go 游戏控件

在 Studio 的 **游戏控件** 分类选择 **3D 模型查看器**，点击「打开 Go 原生演示」。原有的「游戏 → 接水晶 · 3D → Inspect glTF model」入口仍然可用。拖动或按方向键旋转，点击加减按钮缩放，Home 恢复初始视角。返回游戏后用 Resume 继续。

![由 Viewer 渲染的水晶模型](../../../../docs/images/gameui-crystals.png)

## 把模型放进普通 Go 布局

下面的入口可在仓库外运行。将 [crystals.gltf](../../../../examples/studio/internal/demos/crystals.gltf) 放到 main.go 旁，使用 Go 1.26.6 和本地 OmniGo 模块。替换成自包含 GLB 时修改嵌入路径与传给 Load 的名称。带外部缓冲的 glTF 需要同时嵌入对应的 .bin 文件。

```go
package main

import (
    "embed"
    "log"

    "github.com/herlanai/omnigo"
    ui "github.com/herlanai/omnigo/omniui/baseui"
    "github.com/herlanai/omnigo/omniui/plugins/game/ui"
    "github.com/herlanai/omnigo/omniui/plugins/game/scene3d/gltf"
)

//go:embed crystals.gltf
var assets embed.FS

func main() {
    mesh, err := gltf.Load(assets, "crystals.gltf")
    if err != nil { log.Fatal(err) }
    err = omnigo.Run(omnigo.Options{
        GoWindow: func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
            var viewer gameui.Viewer
            if err := viewer.SetMesh(mesh); err != nil {
                return omnigo.ContentWindowOptions{}, err
            }
            return omnigo.ContentWindowOptions{
                Title: "Crystal", Width: 640, Height: 440,
                View: func() *ui.Element {
                    return ui.Column("root",
                        viewer.View("model", "Crystal cluster").Height(320),
                        ui.Row("tools",
                            ui.Button("out", "−", func() { viewer.Zoom(1 / 1.2) }),
                            ui.Button("in", "+", func() { viewer.Zoom(1.2) }),
                            ui.Button("reset", "Reset", viewer.Reset),
                        ).Gap(8),
                    ).Padding(16).Gap(12)
                },
            }, nil
        },
    })
    if err != nil { log.Fatal(err) }
}
```

每个视口持有独立的 Viewer。模型变更时调用 SetMesh，传 nil 可清空。预览按几何范围自动居中，使用固定方向的双面平面着色，缓存上一次 CPU 渲染图，长边最多 1024 像素。预览变换不修改原始网格。大量实例实时绘制可将同一网格传给 [gamegpu.Open](../gpu/README.md)。

### 模型兼容范围

- `gltf.Decode(data)` 接收 GLB 或自包含 JSON。`gltf.Load(fsys, name)` 也可从同一受信任资源目录读相对路径。不会跟随网络 URL 或上级目录。优先使用 embed.FS。运行时加载大资源时可在 omnigo.Task 的工作函数内解码，回到 UI 回调后再设置预览。
- 解析 glTF 2.0 默认场景，未指定时使用第一个场景。节点的矩阵或平移、四元数旋转、缩放合并到顶点。需要 FLOAT VEC3 位置。支持 TRIANGLES、非索引及 8/16/32 位无符号索引，读取不透明基础色。主文件与缓冲区总和分别限制在 64 MiB，最多 100 万三角形和 300 万展开后的顶点。
- 静态导入忽略动画轨道、纹理、透明度、法线和其他 PBR 属性。蒙皮、变形目标、稀疏访问器、必需扩展和非三角形图元会报错。仅导入可信资源，加载器不提供完整格式校验或隔离环境。

## 虚拟摇杆与图集动画

使用 `github.com/herlanai/omnigo/omniui/plugins/game`。在窗口工厂中初始化摇杆和动画，atlas 为共享的 *image.NRGBA，尺寸至少 64 × 32。

```go
var stick gameui.Stick
clip, err := game.NewClip([]game.Cel{
    {Source: image.Rect(0, 0, 32, 32), Duration: 120 * time.Millisecond},
    {Source: image.Rect(32, 0, 64, 32), Duration: 180 * time.Millisecond},
})
if err != nil { return omnigo.ContentWindowOptions{}, err }
```

在 View 中返回控件，可直接和按钮、进度条等组合。

```go
return ui.Row("controls",
    stick.View("move", "Move", nil),
    gameui.Sprite("hero", "Hero", atlas, clip, nil).Width(96).Height(96),
).Gap(16)
```

在固定模拟步中读取 `stick.Value()`。向下为正 Y，向量长度不超过 1，中心有 10% 死区，释放或取消捕获时归零。Sprite 使用窗口时钟循环，减少动态效果时显示首帧。需要暂停、回放或跟随模拟步时，传入返回 time.Duration 的函数作为时钟，由外层游戏循环驱动重绘。
