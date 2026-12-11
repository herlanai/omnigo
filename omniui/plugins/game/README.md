# OmniGo 2D / 3D 游戏运行时

在 Studio 侧栏打开 **游戏控件**，选择卡片后点击「打开 Go 原生演示」。需要完整游戏时进入 **游戏 → 接水晶 · 2D / 3D**，点击 Start。聚焦游戏画面后可用方向键换道，也可以点击 Left 和 Right。两种视图使用同一套接水晶规则，方便比较正交 2D 绘制和透视 3D 绘制。

场景组织参考了 [Godot 的节点与场景](https://docs.godotengine.org/en/stable/getting_started/step_by_step/nodes_and_scenes.html)。OmniGo 采用 Go 对象保存场景，宿主提供时钟和输入。

| 模块 | 职责 |
| --- | --- |
| `omniui/plugins/game` | 固定步长、暂停、场景树、逐节点更新、2D 摄像机、矩形碰撞查询、图集动画 |
| `omniui/plugins/game/scene3d` | 索引网格、实例变换、3D 包围盒、透视相机、屏幕投影、射线拾取、裁剪、深度缓冲和 CPU 三角形绘制 |
| [game/ui](ui) | 包名 gameui，模型查看器、虚拟摇杆、图集精灵、HUD、场景和地图编辑器 |
| [game/gpu](gpu) | 包名 gamegpu，可选 Metal 渲染器 |
| [game/audio](audio) | 包名 gameaudio，PCM 混音、声像定位和 macOS 设备播放 |
| [game/scene3d/gltf](scene3d/gltf) | 包名 gltf，静态 glTF 和 GLB 导入 |

### 导入路径迁移

以下路径均相对于 `github.com/herlanai/omnigo/omniui/plugins/`。原有的 `game` 包保持不变。旧的四个同级目录已移入 game，外部项目需要更新导入路径。Go 包名与调用方式不变。

| 旧路径 | 新路径 |
| --- | --- |
| `gameui` | `game/ui` |
| `gamegpu` | `game/gpu` |
| `gameaudio` | `game/audio` |
| `scene3d`、`scene3d/gltf` | `game/scene3d`、`game/scene3d/gltf` |

以一个二维角色为例，在窗口工厂创建根节点、角色和时钟，在窗口生命周期内保留它们。

```go
root := new(game.Node[game.Point])
player := root.Add(game.Point{X: 16, Y: 24})
player.Update = func(p *game.Point, dt time.Duration) {
    p.X += 48 * dt.Seconds()
}
loop := game.Loop{}
```

每帧调用 `loop.Advance(now, paused, root.Step)` 并处理返回的错误。用 `root.Walk(game.Point{}, game.Point.Add, visit)` 按绘制顺序读取世界坐标。可以在两次遍历之间增删节点。碰撞检测返回是否重叠，得分、反弹或销毁等响应由游戏决定。

3D 场景可用 `game.Node[scene3d.Transform]`，根节点的 Local 设为 `scene3d.Identity()`，遍历时使用 `scene3d.Transform.Compose`。用 `scene3d.NewMesh` 创建共享几何，将各实例通过 `mesh.AppendTo` 写入三角形列表，再提交给窗口持有的 `scene3d.Renderer`。渲染器返回的图像在下一帧会被复用，需要保存截图时应先复制像素。

可运行示例见 [Studio 游戏演示](../../../examples/studio/internal/demos/catch_game.go)。此演示使用 CPU 渲染。需要硬件加速时可选用 [gamegpu Metal 后端](gpu)，支持网格实例化和 2D 图集精灵。[Game Lab](../../../docs/game-lab.md) 提供盒碰撞、角色动画、场景和地图编辑器。

## 游戏循环与渲染基准

2026-12-02 在 Apple M5、macOS arm64 上测量。下表为同一场景三轮测试的中位数，计时前已建立场景并预热颜色和深度缓冲。1080p 测试在每轮使用同一序列的 64 个相机位置，覆盖 5 万块地面和 10 万个输入三角形。耗时包含视图变换、裁剪、清屏和 CPU 光栅化。整帧还需要计入游戏逻辑、资源准备、窗口合成与呈现。

| 工作负载 | 原耗时 | 优化后 | 每次渲染堆分配（优化后） |
| --- | ---: | ---: | ---: |
| 1080p，10 万三角形，移动相机 | 27.35 ms | 10.96 ms | 0 B |
| 720p，1 万个可见小三角形 | 5.33 ms | 0.83 ms | 0 B |
| 720p，1 万个视野外三角形 | 3.10 ms | 0.18 ms | 0 B |
| 720p，1 万个视野边缘三角形 | 4.37 ms | 0.51 ms | 0 B |
| 720p，8 个大面积重叠三角形 | 17.89 ms | 9.14 ms | 0 B |

2D 基准包含 1 万个活动叶节点，计量固定步长更新和一次世界坐标遍历，在同一设备上约为 0.047 ms，堆分配为零。它未计入碰撞配对或绘制。

从仓库根目录复测：

```sh
go test ./omniui/plugins/game/scene3d -run '^$' -bench World1080p -benchtime=64x -count=3
go test ./omniui/plugins/game ./omniui/plugins/game/scene3d -run '^$' -bench 'Scene10000|Render720p' -benchtime=300ms -count=3
```

## 具名输入动作

每个本地玩家或窗口可以持有一个 `game.InputMap`。在初始化时将多个输入源绑定到同一个动作，宿主收到按下或释放事件时调用 `Set`。以下示例可放入外部游戏的初始化与模拟循环。

```go
var input game.InputMap
input.Bind("keyboard/space", "jump")
input.Bind("button/jump", "jump")

// 宿主依次收到按下和释放，即使两者发生在相邻模拟步之间也能检测到。
input.Set("keyboard/space", true)
input.Set("keyboard/space", false)

// 在每个固定步内让所有消费者读取，再清除本步的边沿。
if input.State("jump").JustPressed {
    jump()
}
input.EndStep()
```

`Down` 在最后一个绑定源释放时清除。失焦时调用 `Reset` 可丢弃待处理事件和按住状态，保留绑定。Studio 的接水晶演示使用离散动作，方向键或 A/D 换道，空格或 Expand 按钮触发 0.75 秒的球拍扩展，发动后 3 秒可以再次使用。
