# OmniGo 游戏渲染后端

`github.com/herlanai/omnigo/omniui/plugins/game/gpu` 在同一张离屏图像中绘制 3D 网格和 2D 精灵。当前使用 macOS Metal，已在 Apple Silicon 上原生验证，支持 `CGO_ENABLED=0`。普通 Go 窗口无需导入该包。

## 怎样选择

- **2D 游戏**只传图集，省略网格、相机和批次。按绘制顺序提交精灵，所有精灵共用一次实例化绘制。
- **3D 游戏**将不变网格在初始化时上传一次，每个 `Batch` 指定一个网格下标和一组世界变换。相同网格尽量放在一个批次。每个非空批次提交一次绘制。
- **混合场景**先提交 3D，再用精灵画角色标记、血条和界面。用 `Camera.Project` 将世界坐标转换为屏幕位置。它只判断视锥范围，遮挡需另行判断。
- 继续使用 [game](..) 的固定步长、场景树和输入映射。已有 `scene3d.Renderer` 仍走 CPU。未支持的平台上 `Open` 对合法输入返回 `ErrUnavailable`，由应用决定是否使用 CPU 渲染。

## 窗口接入

[完整混合场景测试](example_test.go) 包含网格、两个实例、图集、变时长动画接口和画面断言。窗口工厂中可用以下方式接入，假设已创建 `mesh` 和 `atlas`，并导入 `baseui` 为 `ui`。

```go
renderer, err := gamegpu.Open([]*scene3d.Mesh{mesh}, atlas)
if err != nil {
    return omnigo.ContentWindowOptions{}, err
}
frame := gamegpu.Frame{
    Width: 960, Height: 540, Camera: scene3d.DefaultCamera(),
    Batches: []gamegpu.Batch{{Mesh: 0, Instances: []scene3d.Transform{scene3d.Identity()}}},
    Sprites: []gamegpu.Sprite{{Source: atlas.Bounds(), X: 48, Y: 48, Width: 32, Height: 32}},
}
return omnigo.ContentWindowOptions{
    Title: "Game", Width: 960, Height: 540, Close: renderer.Close,
    View: func() *ui.Element {
        return ui.Canvas("world", "Game", func(p *ui.Painter, rect ui.Rect) {
            frame.Batches[0].Instances[0] = scene3d.RotationY(p.Now().Seconds())
            img, err := renderer.Render(frame)
            if err != nil {
                log.Print(err)
                return
            }
            p.Image(rect, img, 0)
        }).Height(540).Animate(true)
    },
}, nil
```

- 渲染器由一个 goroutine 持有，使用后调用 `Close`。不要在每帧创建渲染器。返回的 NRGBA 图像复用内存，异步保存前要复制。
- 相机沿 `Target - Position` 观察，FOV 为垂直弧度。使用 `Identity()` 初始化变换，零值会压扁几何体。网格使用不透明面色、双面绘制和深度测试。GPU 采用 float32，CPU 采用 float64，边缘覆盖可能有像素差异。
- 精灵以左上角为屏幕原点，X、Y 为中心像素坐标，正角度顺时针旋转。图集使用直通 alpha 的 NRGBA，最近邻取样，按提交顺序混合到不透明背景。动画用 `game.NewClip` 初始化，在各自的模拟时间调用 `clip.Sample(elapsed, true)`，将返回矩形赋给 `Sprite.Source`。
- 点击拾取时先把指针位置换算到渲染目标的像素坐标，再调用 `camera.ScreenRay(x, y, width, height)`。对每个世界空间包围盒调用 `ray.Intersect(bounds)`，取最近命中。射线起于相机位置，未自动限制到远近裁剪面。包围盒检测不提供逐三角形精度。
- 目标每边最多 4096 像素，总计不超过 900 万像素。图集每边最多 4096，静态网格合计最多 100 万三角形。每帧最多 4096 批次、10 万实例、400 万实例化三角形及 10 万精灵。上限用于输入检查，实际预算还取决于覆盖面积和重叠程度。

## 性能与复测

Apple M2 Max，macOS arm64，Go 1.26.6，CGO 关闭。预热后每轮 64 帧，共三轮。表中分别取三轮平均帧耗时和各轮 P95 的中位数。

| 1920 × 1080 工作负载 | 平均耗时 | P95 | Go 分配次数/帧 |
| --- | ---: | ---: | ---: |
| CPU，10 万三角形移动相机 | 18.64 ms | 19.01 ms | 0 |
| Metal，同一网格和相机序列 | 3.47 ms | 3.85 ms | 312 |
| Metal，1 万个 16 × 16 半透明旋转精灵 | 4.53 ms | 5.08 ms | 325 |

3D 基准复用静态地面，CPU 预先展开三角形，GPU 预先上传几何。计时包含每帧数据准备、提交、同步等待及 GPU 像素读回。没有计入首次着色器编译、模拟、窗口合成或屏幕呈现。两种后端使用独立的裁剪和光栅化实现。同步读回与 Go 到原生接口的分配仍有成本，目前没有直接输出到交换链、材质光照或骨骼动画。

```sh
OMNIGO_NATIVE_TEST=1 CGO_ENABLED=0 go test ./omniui/plugins/game/gpu -count=1 -v
OMNIGO_NATIVE_TEST=1 CGO_ENABLED=0 go test ./omniui/plugins/game/gpu -run '^$' -bench . -benchtime=64x -count=3
```

### 动态三角形与材质

`OpenStream(source, atlas)` 接收应用内置的 Metal 片段函数源码和一张 NRGBA 图集。编译时会先加载 [game.metal](game.metal) 中的 `StreamPixel` 定义。每次调用 `Stream.Render(camera, width, height, vertices)` 按三个顶点一组提交世界坐标、颜色和自定义参数。位置的第四分量作为不插值的材质编号。渲染器生成图集的 mipmap，在设备支持时启用 4× MSAA。图像和窗口线程的所有权规则与静态网格相同，退出时调用 `Stream.Close()`。

[松岭越野](../../../../examples/studio/games/offroad/material.go) 演示了贴图布局、材质选择、渲染器复用和 CPU 回退。着色器入口见 [alpine.metal](../../../../examples/studio/games/offroad/alpine.metal)。
