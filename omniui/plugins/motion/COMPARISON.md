# Motion 与音视频创作库对照

以下按创作任务比较公开接口。外部项目依据官方文档，Motion 依据本仓库的实现与测试。没有对其他引擎做同素材性能测量。

| 参考 | 值得借鉴 | 本次在 Motion 落地 | 仍需补齐 |
| --- | --- | --- | --- |
| [NSGo Stage](https://nsgo.dev/stage/) | 确定性帧渲染、分小节配乐、声部连接、混响、响度母带和 3D 文件导入 | CPU 并行渲染、四声部转位、段落力度、立体声混响和音频响应 | BS.1770 响度和真峰值限制、跨循环尾音、GLB 场景、静态画面缓存 |
| [Remotion 转场](https://www.remotion.dev/docs/transitions/transitionseries)、[并发渲染](https://www.remotion.dev/docs/renderer/render-media)、[频谱](https://www.remotion.dev/docs/visualize-audio)、[字幕](https://www.remotion.dev/docs/captions/create-tiktok-style-captions) | 可配置转场时序、并发、按频率驱动画面、按词分页 | 自定义转场曲线、七种转场、有序并发、双声道频谱、按显示列分页 | 字级时间戳、高亮、自动转录、无重叠的转场叠加模板 |
| [MoviePy 合成](https://zulko.github.io/moviepy/user_guide/compositing.html)、[特效](https://zulko.github.io/moviepy/reference/reference/moviepy.video.fx.html) | 素材的时间和空间变换可组合 | 图片和视频图层可裁时间、变速、倒放、循环、旋转和缩放 | 变速音频的音高保持、遮罩和混合模式、变速曲线 |
| [Motion Canvas](https://motioncanvas.io/docs/tweening/) | 补间驱动属性变化 | Transform 和 Ease 用局部帧计算属性，可随机定位 | 可复用动画序列、路径编辑和直观的曲线编辑器 |
| [MLT](https://www.mltframework.org/docs/framework/) | 来源、滤镜、转场、输出服务分离 | 延续九个子包，时间轴和导出共用渲染器 | 代理媒体、可序列化的工程模型和滤镜链 |
| [Tone.js](https://tonejs.github.io/guides/basics/transport/) | 音乐时间调度、节拍事件 | 乐谱以拍为单位，导出 MIDI 后可继续编辑 | 速度地图、实时乐器、音频总线和参数自动化 |
| [Magenta GrooVAE](https://magenta.tensorflow.org/groovae) | 力度和击打微时差影响律动 | 使用可复现的规则、摇摆和微时差，支持鼓组加花 | 尚无学习型演奏模型或风格迁移 |

## 优先级与验收

1. **把较长工程做可靠。** 为可持久化素材、剪辑、转场、轨道、乐谱定义独立数据格式。保存后重新载入，逐帧与 PCM 对照。Go 回调需要由宿主注册，不能直接序列化。代理素材只用于预览，最终导出读取原片。
2. **让多轨混音可交付。** 增加分轨文件、发送总线、对白侧链、自动化曲线和流式输出。响度与真峰值使用标准测试信号和独立测量工具交叉验证。当前 Peak 只测采样点。
3. **提高剪辑和渲染上限。** 增加带时间戳的素材索引、可取消的预取、每个工作线程独立的解码器和 GPU 设备、局部缓存。分别量化解码、绘制、回读与编码，记录内存峰值。
4. **提升字幕、三维与配乐表现。** 支持逐词对齐、基于字形宽度的断行、可复用遮罩、3D 文件导入、可编辑音阶与节奏型。优先验证中英文、不同帧率、非整拍结尾和跨平台字体差异。

## 本机验证边界

在 macOS arm64 上使用 film.New 的默认 640 × 360、30 fps、240 帧项目。先构建合成，再计时调用 export.Frames，单次快门采样，每帧按顺序将 RGBA 写入 SHA-256。工作线程依次设为 1、4、4、1。时间分别为 1.212、0.349、0.327、1.126 秒。四次哈希一致。测量包含哈希开销，未包含合成创建、视频编码和写盘。结果仅代表此示例与本机负载。

默认串行。并行时，每个工作线程创建独立渲染器，最多持有一个待交付画面，内存随线程数和分辨率增加。调用者负责确保素材回调和 UI 状态可并发读取。单个 VideoReader 的借用像素、GPU 设备或共享可变控件不能跨线程使用。
