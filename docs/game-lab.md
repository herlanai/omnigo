# Game Lab 与游戏开发组件

在仓库根目录执行 `CGO_ENABLED=0 pnpm build`，再执行 `pnpm start` 启动 Studio，在 **游戏控件** 中选择对应的原生演示，或从「游戏 → 接水晶 · 3D」进入 **Game Lab**。所有面板都是可嵌入 Go 窗口的控件。演示用的是 [game_lab.go](../examples/studio/internal/demos/game_lab.go)，应用只需导入用到的公开包。

## Studio 游戏控件

侧栏提供 10 个演示入口。支持按中文名称和 Go API 名称搜索。模型查看、摇杆与小地图、精灵动画、生命值与技能栏以及 Metal 混合渲染可以单独试用。背包装备、场景编辑、地图编辑、角色试玩和关卡读写分别打开 Game Lab 的对应页。每个窗口独立持有状态。若要在同一关卡上连续操作，请在一个窗口内切换标签。Metal 与声音只在点击相应按钮后启动。

## 试做一个关卡

1. 在 **Scene** 选中水晶，在水平面拖动，按弧形箭头每次旋转 15 度。拾取使用最近的世界空间包围盒。
2. 在 **Tiles** 用减号和加号选择地块，拖动绘制，Erase 擦除，Undo 撤销一次笔画。取消捕获会回滚正在画的笔画。离开此页后重新生成 3D 地面。色块只改变外观，擦除不会产生物理洞口。
3. 在 **Play** 拖摇杆并点击 Jump。水晶的位置会影响碰撞。右边的小地图显示角色和水晶。Enable sound 在 macOS 开启循环配乐与跳跃声，离开页面释放设备。下方耗时是当前画布内模拟和绘制的计时，不含窗口提交或显示刷新。
4. 在 **Gear** 点击背包物品装备，再点击装备槽卸下。该页还显示生命值和缓存的模型。示例装备不改变角色属性。
5. 在 **Data** 点击 Export JSON，复制文本自行保存。粘贴同一关卡的布局并点击 Import JSON 可恢复地块与可编辑对象的变换。资源文件、背包和游戏进度不随布局编码。模型按顺序对应，资源顺序必须保持一致。

![地块编辑](images/game-lab-tiles.png)

![关卡试玩](images/game-lab-play.png)

## 从现有应用接入

以下包的公共前缀为 `github.com/herlanai/omnigo/omniui/plugins/game`。将可变对象保留在窗口工厂的状态里。不要在 View 中重新创建角色、资源缓存、动画播放器或渲染器。

| 领域 | 接口 | 使用范围 |
| --- | --- | --- |
| 3D 场景 | [scene3d.World 和 WorldRenderer](../omniui/plugins/game/scene3d/world.go) | CPU 三角形、Y 轴朝上高度场、六面天空盒、方向光平面着色、水平面投影阴影、按深度线性雾、亮部五点分离模糊泛光 |
| 角色与动画 | [Animator 和 Skinner](../omniui/plugins/game/scene3d/skeleton.go) | 命名状态直接切换、循环或末帧保持、父子骨骼、平移与四元数插值、每顶点最多四个关节的线性混合蒙皮 |
| 摄像机 | [Rig](../omniui/plugins/game/scene3d/camera.go) | 第三人称目标跟随、第一人称眼高、自由相机局部位移。角度为弧度，零偏航看向负 Z |
| 2D | [TileMap 和 SpriteSheet](../omniui/plugins/game/tiles.go) | 等距矩形图集、视区裁剪、地图 JSON，另见 [Sprite 和 Stick](../omniui/plugins/game/ui/README.md) |
| 物理 | [Physics 和 CharacterController](../omniui/plugins/game/scene3d/physics.go) | 动静态轴对齐盒、重力、地面判定、跳跃、穿透分离及法向恢复冲量 |
| 游戏 UI | [gameui](../omniui/plugins/game/ui/hud.go) | HealthBar、带冷却的 SkillBar、Inventory 的背包与装备槽、MiniMap、AssetList 与 Profile |
| 特效 | [Particles 和 Trail](../omniui/plugins/game/effects.go) | 有容量上限的粒子、重力、寿命和环形轨迹，使用 DrawEffects 在屏幕空间合成 |
| 音频 | [gameaudio](../omniui/plugins/game/audio/mixer.go) | 48 kHz 单声道 float32 PCM，最多 128 声部，立体声混音、相机声像与距离衰减，macOS AudioQueue 播放 |
| 工具 | [编辑器](../omniui/plugins/game/ui/editor.go)、[Level](../omniui/plugins/game/ui/level.go)、[Assets 和 Profiler](../omniui/plugins/game/tools.go) | 可嵌入场景与地块编辑器、布局读写、资源按需缓存与释放、最近 120 个样本的均值、P95 和超预算数 |

### 每步与每帧

- 用 `game.Loop.Advance` 驱动固定步。在更新函数内先调用 `CharacterController.Drive`，再调用 `Physics.Step`。InverseMass 为零表示静态体。将位置复制到渲染对象的 Transform.Origin。碰撞盒的 Half 是半尺寸。用小步长控制穿透风险，单步最大 100 ms。当前为四次全配对离散求解，体数上限 2048，无高速连续碰撞、旋转刚体、摩擦或关节约束。
- 构建父骨骼在前的 Bones，根节点 Parent 为 -1。每帧关节姿势为本地平移及 XYZW 单位四元数。InverseBind 需显式设置，单位绑定可用 `scene3d.Identity()`。动画状态切换时调用 Play，之后 Advance 返回借用的蒙皮矩阵。保持骨骼和动作定义不变。Deform 的返回网格在下次调用前有效。glTF 加载器仍只导入静态场景，运行动画需另行提供骨骼、权重与关键帧。
- 角色相机调用 `rig.View(position, scene3d.Vec3{})`。自由相机的第二个参数是本次局部右、上、前的位移。需要空间音频时将相机传给 `mixer.Listen`，移动声源使用 Move。播放过程中保持 PCM 切片不变。使用 `gameaudio.Open` 后在窗口关闭时 Close，并检查 Err。其他系统仍能使用 Mix 输出样本。空间化采用双声道声像模型，未实现 HRTF、混响或遮挡。
- `WorldRenderer.Render` 使用 CPU 深度缓冲完成天空背景、雾和泛光。阴影按方向投到指定的平面，不会检测复杂接收曲面。Skybox 顺序为 +X、-X、+Y、-Y、+Z、-Z。它和 [Metal 网格实例化路径](../omniui/plugins/game/gpu/README.md) 各自独立，新效果不会自动应用在 Metal 路径。
- Assets 由单个 goroutine 管理，Load 失败不缓存。卸载前确保其他对象不再使用资源。Profiler 只记录传入样本；自行选择统计范围。Level 只处理地图和物体布局，使用同尺寸地图和同一组对象，并在笔画或拖动结束后导入。

### 验证

```sh
CGO_ENABLED=0 go test ./omniui/plugins/game/...
CGO_ENABLED=0 go test ./examples/studio/internal/demos -run '^TestLab$'
OMNIGO_NATIVE_TEST=1 CGO_ENABLED=0 go test ./omniui/plugins/game/audio -run TestSilentQueue -count=1
```

最后一项需 macOS 可用音频设备。它用静音帧验证回调推进和关闭，音量及声像另用离线样本断言。截图来自深色 baseui Surface，截图里的时长仅代表该次测试。
