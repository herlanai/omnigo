# 从编辑关卡到发布 Marble Drop

在仓库根目录使用 Go 1.26.6 或以上版本。原生导出目前面向 macOS Apple Silicon，生成本机临时签名的应用和含 Applications 快捷方式的 DMG。公开分发仍需 Developer ID 签名和公证。

## 编辑和试玩

1. 构建并启动 [Studio](game-lab.md)，打开「游戏控件 → 刚体关卡编辑器」。初始选中斜坡。点「+5°」把轨道从 5° 调至 10°，点「试玩」观察弹珠滚落并命中接收槽。
2. 返回编辑，拖动弹珠、挡板、圆钉或接收槽。位置吸附到 0.1 米网格，旋转步长为 5°。撤销和重做最多保留 128 次变更，取消拖动恢复原位置。试玩使用独立的物理世界。
3. 在 macOS 点击「另存为」，例如保存到仓库的 `build/my-level.json`。也可以直接修改「场景 JSON」里的具名资源，再点「导入场景」。四颗圆钉共用 `peg`，修改该资源会一起生效。打开文件或成功导入会替换当前场景及编辑历史，请先保存要保留的编辑。
4. 运行下方命令校验并导出。省略 `-scene` 时使用配置指定的[示例关卡](../examples/marbledrop/level.json)。每次发布应选择尚不存在的输出目录。

```sh
go run ./tools/cmd/gameexport -config examples/marbledrop/export.json -check
go run ./tools/cmd/gameexport -config examples/marbledrop/export.json \
  -scene build/my-level.json -out build/my-release
```

启动 `build/my-release/Marble Drop.app`，或打开同目录的 `Marble Drop-darwin-arm64.dmg`。玩家可以调角度、释放和收回弹珠。该示例只有一关，提供一次演示所需的规则。关卡结构验证不能判断关卡是否一定可通关。

## 接入自己的游戏

导出命令需从 OmniGo 仓库根目录运行。复制[导出配置](../examples/marbledrop/export.json)，修改 Name、ID、Version、Width、Height、Game、Scene 和 Icon。Scene、Icon 和额外的 Licenses 文件列表相对配置文件解析，命令行覆盖参数相对工作目录解析。使用项目自己的 SVG 图标。Game 为本模块可导入的 Go 包，需提供下列函数。

```go
func Validate(scene []byte) error
func NewPlayer(scene []byte) (func() *ui.Element, error)
```

`ui` 是 `github.com/herlanai/omnigo/omniui/baseui`。参考[关卡校验与模拟](../examples/marbledrop/play.go)、[窗口视图](../examples/marbledrop/view.go)。在 NewPlayer 中创建每个窗口独有的运行时状态。额外纹理、音频和模型可由游戏包通过 `go:embed` 提供。导出器只自动嵌入选定的场景和图标，不追踪任意外部路径。

仅使用可信项目。即使传了 `-check`，命令也会编译并运行项目的 Go 代码执行 Validate。工具先检查 PackedScene 结构，再用临时入口验证游戏规则，随后调用已有的 macOS 打包器。打包前收集依赖模块的常见许可文件及框架字体、图标声明。额外素材和非标准许可文件请在 Licenses 中列出，发布前核对包内清单。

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
