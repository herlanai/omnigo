# 可选 GPU 图层

`gpu.Open()` 在 macOS 使用 Metal，Windows 优先使用 Direct3D 11 硬件设备（功能级别 11.0，系统 d3d11.dll 和 d3dcompiler_47.dll），初始化失败后尝试系统 OpenCL.dll。Linux 使用 libOpenCL.so.1。OpenCL 路径还需厂商提供 GPU 驱动。后端动态加载，支持 amd64 和 arm64 桌面目标，构建使用 `CGO_ENABLED=0`。普通 Go 控件应用无需导入本包。

`Device.Render` 按像素中心覆盖矩形。`Device.RenderLayers` 支持圆角抗锯齿、从上到下的预乘色渐变及图层顺序合成。半径限制在短边的一半。两种接口均同步读回独立的 RGBA 图像，可以交给 `Painter.Image`。在同一 UI goroutine 打开、渲染并关闭设备，避免每帧重建设备。没有匹配的 GPU 时，应用可通过 `errors.Is(err, gpu.ErrUnavailable)` 判断并自行选择 CPU 路径。

[示例](../../../examples/gpu-layers/main.go)将两层渐变合成到画布，只在滑杆改变圆角时重新计算。运行 `go run ./examples/gpu-layers`。示例需要真实 GPU，初始化失败会报告错误。

| 目标 | 验证方式 |
| --- | --- |
| macOS arm64 | Metal 及 OpenCL 真实 GPU 像素通过，默认选择 Metal |
| Linux arm64 | Ubuntu 容器内使用 PoCL CPU 验证内核与 Linux 运行库，显卡待验收 |
| Windows 11 ARM64（Parallels） | ARM64 与 x64 兼容程序在虚拟显卡和 WARP 上通过 D3D11 像素验证。无 OpenCL 平台 |
| Windows 原生 x64、Linux amd64、macOS Intel | 交叉编译，目标设备待验收 |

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

每帧最多 1600 万像素、4096 层，像素数乘以图层数上限为 6400 万。每个像素遍历所有图层，同步读回也有成本。控件布局、文字、路径、阴影和窗口呈现仍走原有管线。暂无整窗 GPU 直呈、异步读回、设备丢失恢复或 Vulkan 支持。游戏渲染插件是独立路径。
