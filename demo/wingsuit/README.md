# 穿云 · Sky Pass

用 Go、OmniGo 原生窗口和 Metal 实现的单人翼装飞行 Demo。参考 WorldWalk 的天门山穿洞、辅助回正、双视角和自动开伞玩法。峡谷、翼装和树木均为本 Demo 制作。路线是虚构的，操控采用街机模型。

![游戏内的峡谷飞行](preview.png)

## 开始飞行

在仓库根目录使用 Go 1.26 或更高版本运行下列命令。目标平台为 Apple Silicon Mac，无需 Node、Blender 或外部资源服务器。Studio 的游戏列表中也可以打开“穿云 · 翼装飞行”。

```sh
CGO_ENABLED=0 go run ./demo/wingsuit
```

| 操作 | 效果 |
| --- | --- |
| 空格或回车 | 起飞、暂停、继续、结算后再飞 |
| ← / → | 左右转向 |
| ↑ / ↓ | 俯冲加速、抬升减速 |
| 按住鼠标拖动 | 左右转向，向下俯冲，向上抬升，松开回中 |
| V / H | 切换第一人称和跟随镜头、切换回正辅助 |
| M / R / Esc | 静音、回到起点、暂停 |

全程 2,520 米。默认开启回正辅助，松开方向键会逐渐回到航线中心。第 2 环位于山门中，第 3 环开始有横向和高度偏移。右下角白点表示相对下一道环的位置，穿越时尽量让白点落在金圈中央。最后 220 米自动开伞并对准草地。

穿环得 100 分，每连续多穿一环加 25 分，靠近圆心额外加 75 分。漏环中断连击。安全着陆再得 300 分，满分 2,400。最佳成绩仅保留在本次游戏窗口内。

## 模型和渲染

- [SkyPass.blend](art/SkyPass.blend) 用 Blender 5.3.1 制作。默认展示翼装。其余三个集合分别是岩石山门、石峰和针叶树，在大纲视图中打开对应集合的显示开关即可单独查看。Go 按航线布置模型、生成河谷、驱动角色姿态和降落伞。
- [build.py](art/build.py) 在 Blender 后台从空场景构建模型。它写入可编辑工程、带平滑法线和材质编号的索引网格以及透明树木贴图。脚本会重建并覆盖这些文件，手工改模前请另存副本。若修改山门内缘，请同步更新 [碰撞函数](flight/valley.go)。
- [valley.metal](flight/valley.metal) 分开处理织物、镜片、头盔、植被、岩层、水面和天空。树木使用交叉面片。默认窗口在 Retina 下使用 2,240 × 1,400 离屏缓冲，支持的 Metal 设备启用 4× MSAA。无 Metal 时使用相同主体网格的简化 CPU 渲染，不绘制透明树木或完整材质。
- 游戏运行只读取 Go 嵌入的模型和贴图。以下命令仅用于从脚本重新生成美术资源。

```sh
/Applications/Blender.app/Contents/MacOS/Blender --background --factory-startup --python-exit-code 1 -P demo/wingsuit/art/build.py
CGO_ENABLED=0 go run ./examples/studio/cmd/gamecovers game/wingsuit
```

## 验证与打包

```sh
CGO_ENABLED=0 go test ./demo/wingsuit/...
go test -race ./demo/wingsuit/...
SKYPASS_METAL=1 CGO_ENABLED=0 go test ./demo/wingsuit/flight -count=1 -bench BenchmarkFlight -benchtime=100x
CGO_ENABLED=0 go run ./cmd/omni package -config demo/wingsuit/omnigo.json
```

设置 `SKYPASS_SHOTS` 为已有的目录可在测试时输出起飞、穿洞、滑翔、开伞及结算画面。基准只测离屏绘制和像素读回，不含窗口合成。打包命令会在 `build/wingsuit/1.1.1/` 下生成本地临时签名的应用和 DMG。目标目录已存在时需先在配置中指定新的发布目录。
