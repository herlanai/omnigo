# 桌面 Go 窗口默认 GPU 加速

`gpu.Open()` 在 macOS 使用 Metal，Windows 优先使用 Direct3D 11 硬件设备（功能级别 11.0，系统 d3d11.dll 和 d3dcompiler_47.dll），初始化失败后尝试系统 OpenCL.dll。Linux 离屏使用 libOpenCL.so.1 和厂商 GPU 驱动。Windows、Linux 窗口优先使用 `OpenWindow` 建立原生呈现目标。桌面使用 `CGO_ENABLED=0`。桌面 Go 窗口默认由宿主打开设备并在窗口关闭时释放。初始化失败会记录原因并使用 CPU。超过设备尺寸限制的帧在绘制前切换到 CPU，尺寸恢复后重用 GPU。

## 控制窗口渲染

默认无需配置。在 Canvas 中用 `p.Accelerated()` 检查当前绘制是否使用 GPU。单窗口使用 `DisableGPU: true`，进程使用 `OMNIGO_GPU=0`，或用 `-tags omnigo_cpu` 构建以排除宿主自动引入的 GPU 包。这些开关只影响自动选择。WebView 和移动端保持原有路径。

显式 `Renderer` 优先，由应用管理生命周期。如需强制使用 GPU 并在初始化失败时退出，可在 `GoWindow` 工厂内打开设备。以下代码中的 `view` 是应用自己的 `func() *ui.Element`。

```go
device, err := gpu.Open()
if err != nil {
    return omnigo.ContentWindowOptions{}, err
}
return omnigo.ContentWindowOptions{
    Title: "Dashboard", Width: 960, Height: 720,
    Renderer: device, View: view, Close: device.Close,
}, nil
```

[可运行示例](../../../examples/gpu-layers/main.go)同时使用 GPU 绘制普通控件和渐变预览，运行 `CGO_ENABLED=0 go run ./examples/gpu-layers`。无设备时，应用可以在工厂内记录初始化错误并设置 `DisableGPU: true` 避免宿主再次打开设备。不要把 nil 的 `*gpu.Device` 赋给接口。

独立 Surface 默认 CPU。离屏 GPU 绘制使用 `surface.SetRenderer(device)`，再调用 `Render`、`RenderScaled` 或 `RenderScaledInto`。传入 `nil` 切回 CPU。设备由应用所有，创建、绘制和 `Close` 都在同一个 UI goroutine。多窗口共享设备时，最后一个使用者退出后才可释放。设备错误和预算超限会返回错误，避免二次执行有副作用的 Canvas 回调。

## 绘制范围

- Go 负责控件树、测量、布局、事件和无障碍。Painter 在物理像素空间记录命令，按 16×16 像素分块。每块按原有顺序合成相交命令，支持分数裁剪、独立圆角、内描边、线段、阴影、路径、面积渐变、评分多边形、位图和头像。
- 字体后端生成字形遮罩，GPU 合成文字。图标沿用原有矢量光栅器。Go 逐像素回调和超过 4096 个顶点的单条图表路径在 CPU 采样，再作为局部纹理合成。超大源图可走 CPU 绘制。调用 `Snapshot` 会同步当前结果。单帧第二次采样所在控件绘制完毕后，后续控件直接在可读的 CPU 位图上合成，避免每层玻璃都来回传输整帧。此时 `Painter.Accelerated()` 返回 false。直呈窗口在帧末提交合成结果，下一帧重新选择绘制路径。
- 每次提交上限为 1600 万输出像素、10 万命令、25 万路径顶点或着色指令、400 万分块引用、6400 万字节纹理数据。超出命令预算会返回错误，不会重放 Canvas。

## 着色器与玻璃

[shader.Program](../shader/README.md) 将同一个颜色表达式用于 Metal、D3D11、EGL / OpenGL、OpenCL 和 CPU。可用 `device.SupportsFragments()` 查询设备状态。表达式随命令提交，更新参数会使对应分块失效。普通 Metal 帧使用独立的轻量管线。

`baseui/glass` 和 `omniui/plugins/glass.Box` 共用内置透镜，无需修改调用方。兼容设备通过 `device.SupportsBackdrop()` 声明支持。绘制背景后保留设备缓冲，再进行折射、色散、放大、模糊、着色和边缘高光。裁剪区域彼此分离的面板可以共用背景。出现重叠时重新取当前结果，确保上层能看到下层。使用背景的帧保守地重绘整个输出。设备会多保留一份与输出相同尺寸的背景，随 `Trim` 或 `Close` 释放。

加速适用于主题背景不透明、面板完全处于画布和裁剪区域内、宽高为整数逻辑像素的场景。单边上限 4096，面积上限 4,194,304 逻辑像素，模糊半径为 0–8。单面板的物理像素面积与模糊核面积之积上限为 256,000,000。超出条件时沿用原有 CPU 快照或超大面板的纯着色降级。独立 `glass.Blur` 处理已有图像，仍使用 CPU。窗口设备应在所属 UI goroutine 上按顺序完成每帧，不要在同一设备上交错两个窗口的背景绘制。详见[像素验证与基准](benchmarks/materials.md)。

## 窗口直呈与资源管理

| 窗口 | 普通帧提交 | 设备或呈现路径不可用时 |
| --- | --- | --- |
| macOS | Metal 计算合成并直接写入 CAMetalLayer drawable，优先复用已空闲且容量足够的输入缓冲，最多三组，drawable 数量使用系统默认值 | 无匹配 drawable 时同步读回 RGBA，设备不可用时 CPU |
| Windows | D3D11 保留合成纹理，复制到双缓冲 DXGI flip-discard 交换链，Present(1,0) | D3D11/OpenCL 位图提交或 CPU |
| Linux X11 | EGL + OpenGL 4.3 计算着色器，保留纹理并翻转到窗口帧缓冲，swap interval 1 | OpenCL 位图提交或 CPU。需要 libX11、libEGL、libGL 和兼容默认 visual。软件 Mesa 不计硬件加速 |

- 自动设备直呈成功后跳过系统位图提交。离屏、显式普通设备及 Snapshot 屏障仍写入 RGBA。Metal 单队列按提交顺序访问合成缓冲，普通窗口帧不逐帧等待完成，复用在途槽、同步读回、释放缓存和关闭时才等待。GPU 错误在回收提交时检查。macOS 优先使用显示链接报告的刷新周期，启动时和无法取值时参考当前屏幕最大刷新率。实际节奏受合成器和负载影响。
- macOS 自动管理的 Metal 窗口用 `Surface.RenderWindow` 绘制。直呈时可以只创建图像头，按需分配 CPU 像素。截图、软件绘制屏障和 drawable 尺寸不匹配时仍会生成可读像素，绘制回调只执行一次。空背景可直接填充 drawable。独立图像请继续使用 `RenderScaled`。
- 字形遮罩和图像共用 GPU 图集，按 4 KiB 对比上传。Metal 比较当前槽的共享内存；D3D11 和 GL 对比 CPU 镜像并合并相邻变化页。镜像每个窗口上限 16 MiB，超出后完整上传。只复用位置和内容未变化的页，图集重新排布仍会增加上传。CPU 仍负责字形光栅化、图集构造和变化检测。
- 各直呈路径逐项比较绘制命令、路径和图集数据，按 16×16 像素取变化前后分块的包围矩形，在该区域内按原顺序重新合成。Metal 使用紧凑的分块偏移表。同一图层的尺寸、背景、命令和引用的图集内容都未改变时，Metal 保留上一画面，免去申请和提交 drawable。背景或尺寸变化、读回及释放后全量重建。动态内容仍逐帧生成命令。已挂载视图中的首段连续内置富文本在独占图集前缀、样式与布局不变时，可复用已有绘制命令和字形数据。重新挂载、滚动、缩放、主题变化、读回屏障或自定义绘制会限制复用。
- 默认字体按字形和亚像素位置缓存遮罩，每个字体实例上限 2048 项、1 MiB 遮罩像素。同一帧重复使用的遮罩可共享图集区域。缩放变化时重新选择栅格化字体。
- 自动设备提交失败时释放设备并请求新的 CPU 帧，1 秒后有新绘制时尝试重建。初始化失败后等待 5 秒再随新帧重试。窗口空闲 30 秒后由 UI 线程释放设备输入输出缓冲、绘制暂存和历史记录，保留管线与屏幕内容。显式设备由应用自行在帧间调用 `device.Trim()`。
- macOS arm64 的 Metal 和 OpenCL 已通过控件像素测试。Windows 11 ARM64 虚拟机已通过 D3D11 设备与 WARP 像素测试及 DXGI 直呈探针。Linux ARM64 虚拟机已通过 EGL 直呈、缓存释放后重建和像素对照，使用 Xvfb 与软件 Mesa。验证范围见[当前状态](../../../docs/status.md)。

Alpine 等 musl 环境使用纯 Go 入口时，libc 的进程名可能为空。Mesa 25.1.9 在这种情况下可能在初始化时崩溃。OmniGo 会跳过 EGL 并尝试其他后端。可以在启动前设置 `MESA_PROCESS_NAME`，例如 `MESA_PROCESS_NAME=my-app ./my-app`。在 Alpine ARM64 的验证中还为测试程序指定了 `-ldflags="-I /lib/ld-musl-aarch64.so.1"`，以匹配系统加载器。

## 独立图层 API

`Device.Render` 按像素中心覆盖矩形。`Device.RenderLayers` 支持抗锯齿圆角和从上到下的预乘色渐变。两者同步返回独立 RGBA 图像，可交给 `Painter.Image`。图层接口每帧上限为 1600 万像素、4096 层、6400 万像素与层的乘积。该限制与分块控件管线分开计算。

## 验证

原生测试会先比较控件与 CPU 的输出，再检查独立图层。运行仪表盘的像素测试和基准见[性能记录](../../../docs/performance.md)。

```sh
# macOS Metal
OMNIGO_NATIVE_TEST=1 CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run 'TestMetal(NativePixels|DrawableDamage)'
OMNIGO_NATIVE_TEST=1 CGO_ENABLED=0 go test -count=1 ./omniwindow/host -run TestDefaultMetalWindowRenderer
# WKWebView 与 Metal 叠放、导航和脚本
CGO_ENABLED=0 go run ./examples/studio/cmd/webviewcheck
# Windows 或 Linux X11，要求可创建直呈设备
OMNIGO_TEST_DIRECT=1 CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run '^TestNativeDirect$'
# Windows（Git Bash），通过 Open 验证 Direct3D 11，选中 OpenCL 会报错
OMNIGO_TEST_D3D11=gpu CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run TestD3D11NativePixels
# Windows 的 WARP 软件对照组，仅测试代码可选
OMNIGO_TEST_D3D11=warp CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run TestD3D11NativePixels
# 使用显卡的 OpenCL 测试
OMNIGO_TEST_OPENCL=gpu CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run TestOpenCLNativePixels
# 仅测试代码允许指定 CPU ICD
OMNIGO_TEST_OPENCL=cpu CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run TestOpenCLNativePixels
```
