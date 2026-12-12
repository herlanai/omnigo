# 可选 GPU 控件渲染

`gpu.Open()` 在 macOS 使用 Metal，Windows 优先使用 Direct3D 11 硬件设备（功能级别 11.0，系统 d3d11.dll 和 d3dcompiler_47.dll），初始化失败后尝试系统 OpenCL.dll。Linux 使用 libOpenCL.so.1，还需厂商 GPU 驱动。桌面使用 `CGO_ENABLED=0`。普通 Go 应用不导入 GPU 包时仍使用 CPU。

## 在窗口中启用

在 `GoWindow` 工厂内打开设备。以下代码中的 `view` 是应用自己的 `func() *ui.Element`。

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

[可运行示例](../../../examples/gpu-layers/main.go)同时使用 GPU 绘制普通控件和渐变预览，运行 `CGO_ENABLED=0 go run ./examples/gpu-layers`。无设备时，应用可以在工厂内记录初始化错误并保留 `Renderer` 的零值。不要把 nil 的 `*gpu.Device` 赋给接口。

离屏绘制使用 `surface.SetRenderer(device)`，再调用 `Render`、`RenderScaled` 或 `RenderScaledInto`。传入 `nil` 切回 CPU。设备由应用所有，创建、绘制和 `Close` 都在同一个 UI goroutine。多窗口共享设备时，最后一个使用者退出后才可释放。设备错误和预算超限会返回错误，避免二次执行有副作用的 Canvas 回调。

## 绘制范围

- Go 负责控件树、测量、布局、事件和无障碍。Painter 在物理像素空间记录命令，按 16×16 像素分块。每块按原有顺序合成相交命令，支持分数裁剪、独立圆角、内描边、线段、阴影、路径、面积渐变、评分多边形、位图和头像。
- 字体后端生成字形遮罩，GPU 合成文字。图标沿用原有矢量光栅器。Go 逐像素回调和超过 4096 个顶点的单条图表路径在 CPU 采样，再作为局部纹理合成。超大源图可走 CPU 绘制。调用 `Snapshot` 会同步当前结果，后续绘制需上传已有像素。
- 每次提交上限为 1600 万输出像素、10 万命令、25 万路径顶点、400 万分块引用、6400 万字节纹理数据。设备复用缓冲区，窗口呈现前同步读回 RGBA。尚无整窗 GPU 直呈、异步读回、设备丢失自动恢复或 Vulkan 支持。
- macOS arm64 的 Metal 和 OpenCL 已通过控件像素测试。Linux 的 OpenCL、Windows 的 D3D11 控件管线仍需目标系统验证，Go 交叉编译不会编译运行时着色器。

## 独立图层 API

`Device.Render` 按像素中心覆盖矩形。`Device.RenderLayers` 支持抗锯齿圆角和从上到下的预乘色渐变。两者同步返回独立 RGBA 图像，可交给 `Painter.Image`。图层接口每帧上限为 1600 万像素、4096 层、6400 万像素与层的乘积。该限制与分块控件管线分开计算。

## 验证

原生测试会先比较控件与 CPU 的输出，再检查独立图层。运行仪表盘的像素测试和基准见[性能记录](../../../docs/performance.md)。

```sh
# macOS Metal
OMNIGO_NATIVE_TEST=1 CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run TestMetalNativePixels
# Windows（Git Bash），通过 Open 验证 Direct3D 11，选中 OpenCL 会报错
OMNIGO_TEST_D3D11=gpu CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run TestD3D11NativePixels
# Windows 的 WARP 软件对照组，仅测试代码可选
OMNIGO_TEST_D3D11=warp CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run TestD3D11NativePixels
# 使用显卡的 OpenCL 测试
OMNIGO_TEST_OPENCL=gpu CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run TestOpenCLNativePixels
# 仅测试代码允许指定 CPU ICD
OMNIGO_TEST_OPENCL=cpu CGO_ENABLED=0 go test -count=1 ./omniui/baseui/gpu -run TestOpenCLNativePixels
```
