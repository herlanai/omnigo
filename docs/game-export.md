# 从编辑关卡到发布 Marble Drop

使用 Go 1.26.6 或以上版本。原生导出目前面向 macOS Apple Silicon，生成本机临时签名的应用和含 Applications 快捷方式的 DMG。公开分发仍需 Developer ID 签名和公证。

## 从命令行开始

在仓库根目录运行。仅使用可信项目，校验、试玩、回放和发布都会编译并执行项目的 Go 代码。

```sh
CGO_ENABLED=0 go build -o build/gameexport ./tools/cmd/gameexport
config=examples/marbledrop/export.json
build/gameexport -config "$config" -check
build/gameexport -config "$config" -play
```

试玩时点一次「+5°」，再点「释放弹珠」。弹珠沿轨道滚落，命中绿色接收槽。关卡只有一关。减少动态效果模式直接显示最终位置和轨迹。

![Marble Drop 回放在第 200 帧的深色画面](images/marble-drop.png)

修改关卡时，可以让同一个试玩窗口跟随工作副本。下面的命令使用一个新文件，避免改动示例。

```sh
scene=$(mktemp build/level.XXXXXX)
cp examples/marbledrop/level.json "$scene"
echo "$scene"
build/gameexport -config "$config" -scene "$scene" -play -watch
```

`-watch` 每 300 毫秒检查文件标识、大小和修改时间。内容变化后检查场景结构，回到 UI 线程调用游戏的 Validate 和 NewPlayer。成功会在原窗口重新开局，失败会保留当前玩家状态并在终端报告错误。保存时建议使用原子替换。修改 Go 代码、图标或窗口配置需重新启动试玩。

## 回放与画面验收

参考 [OP Nova](https://github.com/ZSeven-W/op-nova) 的项目试玩、关键帧验收和逐次构建记录，OmniGo 让同一份项目配置驱动各阶段。下面用[回放脚本](../examples/marbledrop/review.json)测试默认关卡。回放和发布都要求指定新目录，失败时不会发布半成品。

```sh
build/gameexport -config "$config" -review examples/marbledrop/review.json -out build/review-01
build/gameexport -config "$config" -out build/release-01
```

[gamereview.Run](../omniui/plugins/game/review/review.go) 为明暗主题分别创建一个玩家，用离屏 Go Surface 从零开始推进，每帧时长为 `time.Second / 60`。每一步按以下顺序执行，字段可以组合。

| 字段 | 作用 |
| --- | --- |
| `Click` | 向指定 ID 的控件中心发送按下与抬起。控件必须可命中且未禁用、未只读。 |
| `Frames` | 推进指定帧数，每帧重新挂载并绘制。 |
| `Expect` | 按 ID 精确核对无障碍 Value 或 Description。示例在累计 200 帧时检查 play/field 的 Description 为「命中！」。 |
| `Capture` | 写入「名称-light.png」与「名称-dark.png」。名称使用 1–64 个 ASCII 字母、数字、下划线或短横线，忽略大小写后须唯一。 |
| `LightSHA256`、`DarkSHA256` | 可选。逐主题核对本步 PNG 文件的 SHA-256，差异会使验收失败。 |

输出的 `review.json` 包含尺寸、步长、输入步骤及截图文件名、帧号和哈希。固定游戏随机种子、系统字体、Go 版本和渲染环境后再比较图片哈希。跨环境时优先断言游戏状态。离屏验收不覆盖原生窗口和 Metal 呈现。

脚本最多 1 MiB、256 步、累计 3600 帧，要求 1–32 个截图步骤。每个主题最多绘制 25 亿像素、截取 1.6 亿像素。脚本只覆盖指定的操作路径。`-check` 只验证结构和游戏规则，不能证明一定可通关。

## 编辑和试玩

1. 构建并启动 [Studio](game-lab.md)，打开「游戏控件 → 刚体关卡编辑器」。初始选中斜坡。点「+5°」把轨道从 5° 调至 10°，点「试玩」观察弹珠滚落并命中接收槽。
2. 返回编辑，拖动弹珠、挡板、圆钉或接收槽。位置吸附到 0.1 米网格，旋转步长为 5°。撤销和重做最多保留 128 次变更，取消拖动恢复原位置。试玩使用独立的物理世界。
3. 在 macOS 点击「另存为」，例如保存到仓库的 `build/my-level.json`。也可以直接修改「场景 JSON」里的具名资源，再点「导入场景」。四颗圆钉共用 `peg`，修改该资源会一起生效。打开文件或成功导入会替换当前场景及编辑历史，请先保存要保留的编辑。
4. 运行下方命令校验并导出。省略 `-scene` 时使用配置指定的[示例关卡](../examples/marbledrop/level.json)。每次发布应选择尚不存在的输出目录。

```sh
go run ./tools/cmd/gameexport -config examples/marbledrop/export.json \
  -scene build/my-level.json -check
go run ./tools/cmd/gameexport -config examples/marbledrop/export.json \
  -scene build/my-level.json -out build/my-release
```

启动 `build/my-release/Marble Drop.app`，或打开同目录的 `Marble Drop-darwin-arm64.dmg`。玩家可以调角度、释放和收回弹珠。该示例只有一关，提供一次演示所需的规则。关卡结构验证不能判断关卡是否一定可通关。

## 接入自己的游戏

在游戏的 Go 模块根目录运行导出器，也可以在 OmniGo 仓库内开发。复制[导出配置](../examples/marbledrop/export.json)，修改 Name、ID、Version、Width、Height、Game、Scene 和 Icon。配置最多 1 MiB，Scene 和 SVG 图标分别最多 8 MiB。Scene、Icon 和额外的 Licenses 文件列表相对配置文件解析，命令行覆盖参数相对工作目录解析。使用项目自己的 SVG 图标。Game 为本模块可导入的 Go 包，需提供下列函数。

```go
func Validate(scene []byte) error
func NewPlayer(scene []byte) (func() *ui.Element, error)
```

`ui` 是 `github.com/herlanai/omnigo/omniui/baseui`。参考[关卡校验与模拟](../examples/marbledrop/play.go)、[窗口视图](../examples/marbledrop/view.go)。在 NewPlayer 中创建每个窗口独有的运行时状态。额外纹理、音频和模型可由游戏包通过 `go:embed` 提供。导出器只自动嵌入选定的场景和图标，不追踪任意外部路径。

外部模块应依赖含这些接口的 OmniGo 版本，或在 go.mod 中通过 replace 指向本仓库。先编译上面的导出器，再在游戏项目根目录解析游戏包和启动程序的依赖。将下方两个路径换成自己的路径，参见[外部模块集成测试](../tests/architecture/game_test.go)。

```sh
CGO_ENABLED=0 go list -mod=mod -deps ./... github.com/herlanai/omnigo \
  github.com/herlanai/omnigo/omniui/plugins/game/review >/dev/null
/path/to/omnigo/build/gameexport -config path/to/export.json -check
```

## 构建与性能

开发入口从临时快照加载场景和图标，Go 负责追踪程序依赖。只修改外部 JSON 时可复用启动程序。如果游戏包本身用 `go:embed` 引用了修改的文件，下次启动仍会触发 Go 重建。图标按 SVG 内容缓存在项目的 `build/game-cache/`，缓存缺失或摘要不匹配会重新生成。开发阶段可复用编译好的 gameexport。

发布阶段将场景和图标嵌入播放器，只构建一次。签名前直接用这份二进制执行 `--validate`，成功后再打包、验证签名与 DMG。发布目录中的 `build.json` 包含项目、目标、场景规模、输入哈希、图标缓存命中、准备/编译/校验/打包各阶段耗时，以及签名后主程序和 DMG 的字节数与 SHA-256。打包器收集依赖模块的常见许可文件及框架字体、图标声明。项目自己的条款、额外素材和非标准许可文件请在 Licenses 中列出。发布前核对包内清单。

在 Apple M5、macOS arm64、Go 1.26.6 上，将改动前的导出器（62266a3）和新版分别编译为命令，在同一份当前工作树上校验同一份 Marble Drop 配置和关卡。使用相同的 Go 缓存和 `GOPROXY=off`，各预热一次，交替执行五轮。用 `/usr/bin/time -p` 记录 `-check` 的 real 中位数，旧版 0.73 秒，新版 0.08 秒。测量不含命令本身的编译、首次依赖下载或 DMG 制作。

## 可复用接口

| 接口 | 用法与边界 |
| --- | --- |
| [game.PackedScene[T]](../omniui/plugins/game/packed.go) | 版本 1 的 JSON，最大 8 MiB。父节点排在子节点之前，ID 唯一，Offset 和 Angle 表示局部平移与弧度。Instantiate 深复制 JSON 数据，World 给出初始世界位姿。可用 Assets 和 LoadScene[T] 缓存模板。资源类型应可无损 JSON 往返。 |
| [gameui.PlacementEditor](../omniui/plugins/game/ui/placement.go) | 应用提供绘制和拾取，编辑根节点的位姿。Marble Drop 使用平面关卡，导入时拒绝子节点。此控件没有通用的嵌套场景编辑或脚本调试功能。 |
| [rigid2d.World](../omniui/plugins/game/rigid2d/world.go) | 通过 ByteArena 的 Box2D Go 移植提供静态、动态、运动学刚体。圆和旋转矩形可组成复合形状。支持摩擦、恢复系数、阻尼、休眠、双向过滤、传感器、Bullet 和关节定义。每步返回形状间的进入和离开事件。使用米和弧度，建议 60 Hz。借用 Body 施加力或冲量，勿改变 UserData。见[铰链测试](../omniui/plugins/game/rigid2d/world_test.go)。 |
| [rigid3d.World](../omniui/plugins/game/rigid3d/world.go) | 使用 vu/physics 解算球与旋转盒，负 Y 重力，质量为零表示静态。支持偏心力、中心冲量和姿态读取。使用 Pose 更新网格，网格的缩放由应用负责。当前未开放自定义接触材质、关节或连续碰撞。 |
| [scene3d.StateMachine](../omniui/plugins/game/scene3d/machine.go) | 为 Animator 配置有向转换，Send 发送事件，空事件在非循环动作结束时触发。Fade 从当前骨骼局部姿态过渡，打断时以当时姿态为起点。通过机器调用 Advance，返回借用的蒙皮矩阵。 |
| [scene3d.NavMesh](../omniui/plugins/game/scene3d/navigation.go) | 从世界空间索引网格建立共享边连接。用 allow 筛除障碍和陡坡，用 Path 设定起终点及最大贴近距离。路线经三角形共享边中点，不保证几何最短。按点角色规划，需为实体预留净空。暂无自动烘焙、动态群体避让。 |

两个物理包可以单独导入，不改变原来的 Space2D 和 scene3d.Physics。每个世界由单个 goroutine 持有。由于上游维护全局统计或当前世界，同一后端的 Step 会串行执行。不要并发绕过封装直接推进上游求解器。3D 后端遇到求解失败会返回错误，此时应重建世界。
