# OmniGo 2D / 3D 游戏运行时

[刚体、场景资源、动画状态机、3D 导航和独立游戏导出](../../../docs/game-export.md) · [Marble Drop 示例](../../../examples/marbledrop)

在 Studio 侧栏打开 **游戏控件**，选择卡片后点击「打开 Go 原生演示」。需要完整游戏时进入 **游戏 → 接水晶 · 2D / 3D**，点击 Start。聚焦游戏画面后可用方向键换道，也可以点击 Left 和 Right。两种视图使用同一套接水晶规则，方便比较正交 2D 绘制和透视 3D 绘制。

场景组织参考了 [Godot 的节点与场景](https://docs.godotengine.org/en/stable/getting_started/step_by_step/nodes_and_scenes.html)。OmniGo 采用 Go 对象保存场景，宿主提供时钟和输入。

| 模块 | 职责 |
| --- | --- |
| `omniui/plugins/game` | 固定步长、暂停、场景树、逐节点更新、2D 摄像机、射线与矩形扫掠、角色滑动、触发区、瓦片寻路、图集动画 |
| `omniui/plugins/game/scene3d` | 索引网格、实例变换、3D 包围盒、透视相机、屏幕投影、射线拾取、裁剪、深度缓冲和 CPU 三角形绘制 |
| [game/ui](ui) | 包名 gameui，模型查看器、虚拟摇杆、图集精灵、HUD、场景和地图编辑器 |
| [game/review](review) | 包名 gamereview，固定时钟回放、明暗双主题截图、游戏状态与 PNG 摘要校验 |
| [game/gpu](gpu) | 包名 gamegpu，可选 Metal 渲染器 |
| [game/audio](audio) | 包名 gameaudio，PCM 混音、声像定位和 macOS 设备播放 |
| [game/scene3d/gltf](scene3d/gltf) | 包名 gltf，静态 glTF 和 GLB 导入 |

## 快速试玩与验收

从仓库根目录启动 Marble Drop，或用脚本验证一次通关。后台监听可在 `-play` 后加 `-watch` 开启。脚本输出需要一个新目录。自有项目接入、热重载和打包见[导出指南](../../../docs/game-export.md)。

```sh
go run ./tools/cmd/gameexport -config examples/marbledrop/export.json -play
go run ./tools/cmd/gameexport -config examples/marbledrop/export.json \
  -review examples/marbledrop/review.json -out build/marble-review
```

## 3D 几何与画质

[圆柱、圆锥与圆环](scene3d/primitives.go)均以原点为中心、Y 轴向上。用 `Cylinder(radius, height, segments, tint)` 或 `Cone(radius, height, segments, tint)` 创建带底面的网格。水平圆环 `Torus(radius, tube, segments, sides, tint)` 的 radius 是中心线半径，tube 是圆管截面半径。两种分段数各为 3–4096，圆环最多 50 万个顶点。初始化时创建一次网格，实例通过 Transform 调整位置与缩放。

用 `camera.ScreenRay(x, y, width, height)` 得到从眼睛出发的射线。随后调用 `ray.AtY(0)` 得到地面交点，可用于点击移动。平行或交点在射线背后时返回 false。射线求交本身不限制在相机的近远裁剪面内。

CPU 路径默认使用 `WorldRenderer.Render`。静帧、低分辨率画布和斜边较多的场景可调用相同签名的 `RenderSupersampled`。它在每个输出像素上采样 2×2 次，逐样本计算深度、天空和雾，按预乘透明度合并后再做泛光。输出每边最多 1024 像素，Stats.Pixels 统计通过深度测试的样本写入次数。两个入口都复用图像缓冲，保留截图时请复制。

Apple M5、macOS arm64、Go 1.26.6，预热后测量。720p 泛光对同一伪随机像素序列做五轮，每轮 20 次，包含重置图像的复制。原版中位耗时 15.38 ms，改为只保留五行后为 5.86 ms，临时缓冲从 3,686,400 字节降到 25,600 字节。[回归测试](scene3d/bloom_test.go)逐像素比对旧算法。640×360 单三角形加雾和泛光，三轮各 50 次，中位耗时从普通采样的 1.83 ms 增至超采样的 3.56 ms。两种模式在此基准预热后均为零堆分配。这些数字不含窗口合成或呈现。

```sh
CGO_ENABLED=0 go test ./omniui/plugins/game/scene3d -run '^$' -bench Bloom720p -benchtime=20x -count=5
CGO_ENABLED=0 go test ./omniui/plugins/game/scene3d -run '^$' -bench WorldQuality -benchtime=50x -count=3
```

## 导入路径迁移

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

每帧调用 `loop.Advance(now, paused, root.Step)` 并处理返回的错误。用 `root.Walk(game.Point{}, game.Point.Add, visit)` 按绘制顺序读取世界坐标。可以在两次遍历之间增删节点。`Box.Overlaps` 判断当前矩形是否重叠，连续移动与阻挡可使用下面的 `Space2D`。

3D 场景可用 `game.Node[scene3d.Transform]`，根节点的 Local 设为 `scene3d.Identity()`，遍历时使用 `scene3d.Transform.Compose`。用 `scene3d.NewMesh` 创建共享几何，将各实例通过 `mesh.AppendTo` 写入三角形列表，再提交给窗口持有的 `scene3d.Renderer`。渲染器返回的图像在下一帧会被复用，需要保存截图时应先复制像素。

可运行示例见 [Studio 游戏演示](../../../examples/studio/internal/demos/catch_game.go)。此演示使用 CPU 渲染。需要硬件加速时可选用 [gamegpu Metal 后端](gpu)，支持网格实例化和 2D 图集精灵。[Game Lab](../../../docs/game-lab.md) 提供盒碰撞、角色动画、场景和地图编辑器。

## 2D 碰撞与寻路

从[可执行 Go 示例](example_navigation_test.go)开始，或在 [Studio 演示](../../../docs/game-lab.md#2d-碰撞与寻路)中修改地图。下面的代码为横版角色创建一块薄平台。速度单位是每秒世界单位，Y 轴向下。

```go
const terrain = 1 << 0
world := game.Space2D{Solids: []game.Collider2D{{
    Layer: terrain,
    Bounds: game.Box{Min: game.Point{Y: 96}, Size: game.Point{X: 320, Y: 2}},
}}}
hero := game.CharacterBody2D{
    Bounds: game.Box{Min: game.Point{X: 12}, Size: game.Point{X: 16, Y: 24}},
    Mask: terrain,
}
step := func(dt time.Duration, jump bool) error {
    if jump && hero.OnFloor {
        hero.Velocity.Y = -320
    }
    hero.Velocity.Y += 960 * dt.Seconds()
    return hero.MoveAndSlide(world, dt)
}
```

在每次固定步调用 `step` 并处理错误。步长须大于零且不超过 100 ms。角色以左上角定位，碰到静态矩形会消除法向速度，沿另一轴走完剩余时间。落地、贴墙和顶头标志反映本步结束时的接触。出生点已穿入障碍时返回错误并保持原状态，应用应修正出生点或地图。

- **查询**　`Space2D.Raycast(from, to, mask)` 使用两个端点，`Sweep(box, delta, mask)` 使用位移。命中条件为 `Layer & mask != 0`，零掩码忽略所有层。返回最近命中的行程比例、法线和位置。起点在障碍内时比例和法线均为零。纯擦边不算命中。无效的静态矩形和地图层会被跳过。
- **地块**　`TileLayer2D` 用 `Origin` 和正的 `CellSize` 定义网格，`Layers` 把地块编号映射为碰撞位。空格和未映射地块不阻挡。地图只遍历扫掠包围矩形附近的格子，独立矩形按切片顺序扫描。修改地图后，下次查询直接读取新值。
- **触发区**　每步移动结束后向 `Area2D.Update` 传入所有被监测物体的快照，保持 ID 唯一且稳定。返回进入和离开的 ID，切片有效至下次调用。移除物体或改变掩码也能触发离开。两次采样间完全穿过的物体可能漏报，高速命中请用扫掠查询。
- **寻路**　`AStarGrid2D.FindPath` 接收格子坐标，普通地面权重取 1，障碍取 0，泥地可取 3。权重回调也会收到空格编号 -1。直走基础代价 10，开启 `Diagonal` 后斜走代价 14，夹角两侧都可通行才允许斜走。返回路径含起点和终点，不可达时返回 nil。编辑地图后重新调用即可。搜索器按用过的最大地图保留工作内存，每个并发搜索应单独持有一个实例。

设计参考 Godot 的 [CharacterBody2D](https://docs.godotengine.org/en/stable/classes/class_characterbody2d.html)、[Area2D](https://docs.godotengine.org/en/stable/classes/class_area2d.html) 和 [AStarGrid2D](https://docs.godotengine.org/en/stable/classes/class_astargrid2d.html)。这些 Go 接口独立运行，未实现 Godot 场景文件加载。当前 2D 碰撞仅处理轴对齐静态矩形，尚无斜坡、移动平台或刚体冲量。寻路以单格为单位，大型角色需要自行预留净空。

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
