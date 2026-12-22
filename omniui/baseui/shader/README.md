# 跨后端像素着色器

`omniui/baseui/shader` 把一个颜色表达式编译成不可变的指令序列。在窗口工厂中编译一次，绘制时传入参数。普通桌面 Go 窗口可沿用宿主的后端选择，独立 `Surface` 按需调用 `SetRenderer`。

```go
import (
    ui "github.com/herlanai/omnigo/omniui/baseui"
    "github.com/herlanai/omnigo/omniui/baseui/shader"
)

wave := shader.MustCompile("vec4(0.5+0.5*sin(u*12+phase),v,64/255,205/255)")
opts := shader.Options{Radius: 17, Uniforms: map[string]float32{"phase": 0.25}}
view := func() *ui.Element {
    return ui.Canvas("wave", "Wave", func(p *ui.Painter, r ui.Rect) {
        if err := wave.Draw(p, r, opts); err != nil {
            p.Fill(r, p.Theme().Surface, opts.Radius)
        }
    })
}
```

由 UI 事件更新 `opts.Uniforms["phase"]`，再按应用已有方式触发重绘。每次绘制都会绑定当时的数值，后续更新不会改变已记录的命令。多个窗口可以共享程序。每个窗口应使用自己的参数表，避免并发写入同一张表。动态表达式用 `shader.Compile` 检查错误，静态常量可用 `MustCompile`。

## 表达式

- 返回值为 `vec4(r,g,b,a)`，四个通道用非预乘值表示，输出限制到 0–1。颜色与裁剪、圆角、背景和后续绘图按画笔顺序合成。
- `x`、`y` 是距矩形左上角的逻辑像素距离。`width`、`height` 以逻辑像素计。`u`、`v` 是归一化坐标。`edge` 是到圆角矩形轮廓的有符号距离，内部为负。其他单独出现的标识符从 `Uniforms` 中读取。
- 支持数字、括号、一元正负和四则运算。所有运算按浮点处理，包括 `64/255`。支持 `sin`、`cos`、`abs`、`sqrt`、`floor`、`fract`、`min`、`max`、`mix(a,b,t)`、`clamp(x,lo,hi)`、`smoothstep(lo,hi,x)`。除数为零时返回零，负数开方按零处理。
- 解析采用 Go 表达式语法的受限子集。禁止任意函数调用、分支、循环和访问外部内存。每个表达式最多 4096 字节、96 条指令、48 层嵌套、12 个栈槽。常量和参数须为有限数，绝对值至多 1,000,000。中间结果也按该范围限制。绘制前会验证几何和引用的参数。
- 后端使用同一组指令。设备端使用 FP32，三角函数和浮点舍入可能有微小差异。使用 `floor`、`fract` 等不连续函数时，阈值附近的差异可能更大。

## 执行与降级

Metal、D3D11、EGL / OpenGL 4.3 和 OpenCL 的控件合成管线支持该指令集。程序只传递数值和操作码，运行时不把应用字符串插入原生着色器源码。CPU 帧和未实现该协议的自定义后端走 Go 解释器。原有 `Painter.ShadeRounded` 仍支持任意 Go 回调。纯 CPU 工作负载使用手写回调可能更快，参见[同画面基准](../gpu/benchmarks/materials.md)。

此接口用于无纹理的程序化着色。玻璃对背景的采样、折射和模糊由[内置材质](../gpu/README.md)实现，不向表达式暴露任意像素读取。移动端仅负责呈现的 GLES 2 管线仍由 CPU 执行表达式。设备提交失败会沿用窗口的错误和恢复机制，同一帧内不会重放应用回调。
