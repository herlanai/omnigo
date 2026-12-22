# 材质绘制基准与像素验证

在 Apple M2 Max、macOS arm64、Go 1.26.6、`CGO_ENABLED=0` 测量。以下为同机交替运行改动前后两个测试程序各五轮的中位数。每轮先预热五帧，再计时 400 ms。每帧改变背景条纹颜色，波纹场景还改变相位。目标为 800×600、1×、复用 RGBA 缓冲。工作量包括全部绘制、设备提交和同步读回，不含挂载、程序编译、设备初始化或显示器呈现。分配量来自 Go 基准，不涵盖驱动和显存。

| 场景 | 基线 ms/帧 | 当前 ms/帧 | p95 基线 → 当前 ms | Go B/帧基线 → 当前 |
| --- | ---: | ---: | ---: | ---: |
| Metal 普通绘图 | 0.475 | 0.463 | 0.567 → 0.542 | 1,771 → 1,786 |
| Metal 玻璃，同一透镜调用 | 9.987 | 1.178 | 11.370 → 1.911 | 3,438,999 → 2,918 |
| Metal 波纹，保留逐像素 Go 回调 | 12.679 | 12.582 | 14.540 → 14.580 | 1,777 → 1,793 |
| Metal 波纹，回调迁移至表达式 | 12.679 | 0.789 | 14.540 → 1.188 | 1,777 → 1,980 |
| CPU 玻璃 | 10.082 | 9.746 | 10.280 → 10.080 | 3,435,714 → 3,435,826 |
| CPU 波纹，保留 Go 回调 | 14.355 | 13.660 | 16.210 → 13.990 | 308 → 308 |
| CPU 波纹，回调迁移至表达式 | 14.355 | 27.102 | 16.210 → 29.230 | 308 → 453 |

每列单独取五次结果的中位数，帧耗时取 `ns/op`，p95 取每轮帧耗时的第 95 百分位。设备负载有波动，普通绘图和保留回调的微小变化不足以证明加速。解释器让相同表达式可在禁用 GPU 时继续工作，CPU 上手写回调更快。

## 过程与范围

1. [测试场景](../material_test.go)使用 16 条竖带、半透明圆角图形和前景覆盖。玻璃位于 (9,13)，大小 773×551、圆角 21、模糊半径 5、折射量 4、着色 alpha 65。波纹使用相同矩形、圆角 17、红色正弦渐变和纵向绿色渐变。对照图使用 CPU 同一绘制顺序。旧版和新版的 Go 回调保留独立计时。
2. 先采集基线，玻璃和波纹合并的 CPU 采样中，`rasterSpans` 的累计占比为 49.76%，内存采样中 `image.NewNRGBA` 占 93.13%。分别改为设备内背景采样和共用的表达式指令。普通 Metal 帧单独编译无表达式栈的管线。
3. 第一版 1.25× 透镜在 (77,18) 出现最大通道差 8。定位为逻辑像素最近邻边界的浮点舍入，改用 Go 生成两条一维采样索引后再复测。1×、1.25×、2× 的单层玻璃、双层带阴影放大透镜、动态表达式与 CPU 参考逐通道最大差为 1，裁剪回退最大差为 2。相同参数的 CPU 表达式和 Go 回调在测试图中逐像素一致。
4. macOS arm64 实测 Metal、OpenCL。CAMetalLayer 测试直接读取完成后的设备合成缓冲，确认窗口绘制无需 CPU 目标，并验证 Trim 后重建。独立 Go 模块使用公开 `glass.Box` 和 `shader.Program` 在 1.25× 对照 CPU 与 Metal，最大通道差为 0。
5. Windows arm64 虚拟机验证 D3D11 设备、WARP 和 Direct 窗口。Linux arm64 验证 Xvfb 下的 EGL、Mesa 25.0.7 llvmpipe。跨平台探针逐像素比较离屏输出，再验证窗口直呈和缓存释放。拆分 Metal 专用管线后已在这两个环境复测，另测了 Windows x64 兼容模式的 WARP。[复测记录](../../../../docs/native-acceptance-2026-12-23.md)列出了运行环境。WARP 和 llvmpipe 为软件实现，不能据此推断物理显卡或其他平台的性能。

[原始基准、采样和像素记录](materials.txt)保留了各轮数据和测试命令。可用以下命令复测当前版本。当前 `Wave` 与 `Shader` 可以在同一个二进制中比较。复现历史玻璃路径时，可在单独测试副本中让 `optics.Lens.Paint` 跳过 `TryGlass` 采用原有 `Snapshot` 后续流程。

```sh
CGO_ENABLED=0 go test -c -o build/materials.test ./omniui/baseui/gpu
OMNIGO_NATIVE_TEST=1 OMNIGO_TEST_OPENCL=gpu build/materials.test -test.v \
  -test.run 'TestShaderMatchesCallback|TestMetal(NativePixels|DrawableDamage)|TestOpenCLNativePixels'
OMNIGO_NATIVE_TEST=1 build/materials.test -test.run '^$' -test.bench '^BenchmarkMaterials$' \
  -test.benchmem -test.benchtime 400ms -test.count 5
```
