# Omni Motion

用 Go 定义画面和配乐，按帧号渲染，无需窗口、WebView 或 Node.js。设计参考 [NSGo Stage](https://github.com/nsgo-dev/nsgo-stage)，实现使用 OmniGo 的公开 Go API。插件不依赖 NSGo。压缩格式使用外部 FFmpeg，SF2 音色库可选。

[同类框架对照、实际测量与后续优先级](COMPARISON.md)

## 音乐视频与 MIDI

先在仓库根目录运行。WAV 和 MIDI 可直接由 Go 生成。需要真实采样音色时，把 MOTION_SF2 指向可信的 General MIDI 音色库。用相同风格、速度、小节数和种子分别生成视频、音频和乐谱。

```sh
go run ./examples/motion -visualizer portrait -music lofi -bpm 96 -bars 8 -seed 13 -scale 2 -workers 4 -out build/motion/afterglow.mp4
go run ./examples/motion -music lofi -bpm 96 -bars 8 -seed 13 -out build/motion/lofi.wav
go run ./examples/motion -music lofi -bpm 96 -bars 8 -seed 13 -out build/motion/lofi.mid
go run ./examples/motion -visualizer square -audio build/motion/lofi.wav -bpm 96 -out build/motion/square.mp4
```

`-visualizer` 接受 portrait、square、wide、比例或像素宽高。时长按音频采样数向上取整到整帧。外部音频采用 LoadAudio 的解码上限，节拍脉冲用指定的 BPM，不自动识别速度。频谱来自实际声音。Studio 窗口中可打开「音乐可视化」，生成配乐后点 MID 保存乐谱。MID 保留音符和 GM 音色编号，混音、音效和采样不随之导出。

## 包结构

从 `github.com/herlanai/omnigo/omniui/plugins/motion/` 按需导入。每个子包都可以独立使用，子包之间通过公开类型协作。根包 [motion.go](motion.go) 保留统一入口，旧项目可继续使用 `motion.Composition`、`motion.NewPlayer` 和 `motion.Video` 等 API。

| 子包 | 职责 | 主要接口 |
| --- | --- | --- |
| [animation](animation) | 帧时间、关键帧、弹簧、随机序列 | `Frame`, `SpringConfig`, `Smooth` |
| [audio](audio) | 编曲、合成、混音、WAV、SF2 与 MIDI | `Arrange`, `Render`, [`sf2.Open`](audio/sf2) |
| [timeline](timeline) | 分镜编排、图层、采样、CPU 与 GPU 离屏渲染 | `Composition`, `Scene`, `Layer`, `NewRenderer` |
| [effects](effects) | 模糊、曝光、饱和度和暗角 | `Settings`, `Processor.Apply` |
| [transition](transition) | 淡化、擦除、推移和溶解 | `Kind.Blend` |
| [scene3d](scene3d) | 按帧采样相机和场景，构建曲线管状网格 | `Shot.Render`, `Tube` |
| [media](media) | 解码素材、流式读取视频、解析字幕 | `OpenVideo`, `LoadClip`, `LoadAudio`, `ParseCaptions` |
| [player](player) | 预览控件、播放和定位、立体声时钟 | `New`, `Preview`, `Player.PCM` |
| [export](export) | 单帧、图片序列、GIF、音视频编码和进度 | `Still`, `Frames`, `Images`, `GIF`, `Audio`, `Video` |

`player` 和 `export` 都使用 `timeline.Composition`，各自创建渲染器。用 `media.Options` 指定解码器，用 `export.Options` 设置编码器、采样和进度。根包仍接受 `motion.Options`。共享的 FFmpeg 进程管理和文件写入放在 `internal/` 下。

## 运行示例

在仓库根目录运行。示例是两段共 8 秒的原创动画，使用 Scene3D 绘制三叶结，并以 120 BPM 合成四轨配乐。

```sh
CGO_ENABLED=0 go run ./examples/motion -out build/motion/cover.png -frame 30
CGO_ENABLED=0 go run ./examples/motion -out build/motion/song.wav
CGO_ENABLED=0 go run ./examples/motion -out build/motion/film.mp4 -scale 2
CGO_ENABLED=0 go run ./examples/motion -gpu -scale 2 -samples 2 -music ballad -seed 7 -sf2 build/motion/GeneralUser-GS.sf2 -out build/motion/arranged.mp4
```

在 Omni Studio 的「扩展插件」中打开 Omni Motion。播放、暂停或拖动滑块，开启「播放配乐」试听。PNG 保存当前帧，WAV 和 MP4 导出整段，文件位于用户下载目录下的独立 Omni-Motion-* 文件夹。MP4 需要安装 FFmpeg，可在预览中输入可执行文件的绝对路径。

### 画幅和分辨率

在 Studio 的「尺寸」页或预览下方点击当前尺寸，选择画幅和导出分辨率。也可以填写宽、高，按 ⇄ 交换方向，然后点击「应用尺寸」。预览采用较小的画布，PNG 和 MP4 按选定的像素尺寸渲染。内置短片和音乐可视化会根据画幅调整构图。

| 画幅 | 默认像素宽 × 高 | 常见用途 |
| --- | --- | --- |
| 16:9 | 1920 × 1080 | [YouTube 横屏](https://support.google.com/youtube/answer/6375112?hl=en) |
| 9:16 | 1080 × 1920 | [Shorts](https://support.google.com/youtube/answer/15424877?hl=en)、[TikTok 信息流](https://ads.tiktok.com/help/article/tiktok-auction-in-feed-ads?lang=en) |
| 3:4、4:3 | 1080 × 1440、1440 × 1080 | 竖版图文、经典横屏 |
| 1:1 | 1080 × 1080 | [方形广告](https://support.google.com/google-ads/answer/13547298?hl=en) |
| 4:5、5:4 | 1080 × 1350、1350 × 1080 | 信息流 |
| 2:3、3:2 | 1080 × 1620、1620 × 1080 | 海报、摄影 |
| 21:9、1:2、2:1 | 2520 × 1080、1080 × 2160、2160 × 1080 | 超宽、长竖屏、宽屏 |

平台标签仅提示适用场景。发布前请核对具体版位的时长、编码和安全区要求。

```sh
go run ./examples/motion -list-sizes
go run ./examples/motion -size 3:4 -out build/motion/post.mp4
go run ./examples/motion -visualizer 9:16 -music lofi -bars 8 -out build/motion/short.mp4
go run ./examples/motion -size 3840x2160 -out build/motion/landscape.png
```

`-size` 可以覆盖可视化的默认画幅，不能与额外的 `-scale` 缩放叠加。Go 代码可用 `motion.VideoPresets()` 枚举画幅，用 `motion.ParseVideoSize("9:16")` 或 `motion.ParseVideoSize("1200x628")` 获取宽高，再赋给 Composition。比例输入以 1080 为目标短边，`size.AtShortEdge(2160)` 可调整分辨率，按原比例取最接近的偶数宽高。精确尺寸要求每边为正偶数且不超过 8192，总像素不超过 16,777,216。自定义 Draw 需按逻辑画布宽高布局。

### Studio 编辑和导出

Studio 示例为 8 秒、30 fps，默认输出 1920 × 1080。可以在时间轴上拖动定位。右侧「画面」调整转场、滤镜和 GPU，「素材」按本地路径导入视频、字幕、音效各一份，切换轨道后调整起止帧。视频预览保留原片比例，缓存前 8 秒，长边为 480 像素。「居中裁切」铺满画布，「完整显示」保留全部画面。PNG 和 MP4 导出时重新读取原片，解码长边上限为 4096 像素，需保留源文件和 FFmpeg。音效修改后点「应用混音」。在「编曲」选择风格和四轨音量，点「生成新配乐」切换种子。MP4 显示提交帧数，可取消。关闭窗口前请导出，当前不保存工程。

## 编写画面

```go
package main

import (
    "context"
    "image/color"
    "log"

    ui "github.com/herlanai/omnigo/omniui/baseui"
    "github.com/herlanai/omnigo/omniui/plugins/motion/animation"
    "github.com/herlanai/omnigo/omniui/plugins/motion/export"
    "github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

func main() {
    c := timeline.Composition{
        Width: 1280, Height: 720, Scale: 2, FPS: 30, Frames: 90,
        Background: color.NRGBA{R: 12, G: 13, B: 23, A: 255},
        Draw: func(p *ui.Painter, f animation.Frame) {
            x := f.Interpolate([]float64{0, 30, 89}, []float64{20, 240, 480})
            y := 130 + 40*(1-f.Spring(animation.SpringConfig{Damping: 12}))
            p.Fill(ui.Rect{X: x, Y: y, W: 130, H: 100},
                color.NRGBA{R: 95, G: 230, B: 200, A: 255}, 20)
        },
    }
    if err := export.Video(context.Background(), c, "film.mp4", export.Options{}); err != nil {
        log.Fatal(err)
    }
}
```

- Width 和 Height 是物理像素，Scale 是 1 到 8 的整数倍，须整除宽高。默认 Scale 为 1。背景默认透明，视频和 JPEG 以黑色打底。FPS 为 1 到 240 的整数，时长最多 24 小时，每边最多 8192 像素，画面最多 16 Mi 个像素。
- 画面选择 Draw、View、Scenes 之一。Draw 回调使用 f.Time、f.Position 和 f.Rand(seed)，画笔只在回调内有效。不要依赖 p.Now()、机器时间或上一次回调。字体、音频、短视频等资源在渲染前加载。跨机器字体可能不同。
- View 接收 func(motion.Frame) *ui.Element。每次采样都会创建独立 Surface、挂载控件并将时钟推进到当前时间。通过帧参数构造完整状态，不能重放用户输入或捕获原生 WebView。预览和导出使用各自的 UI 状态，不要在工作线程读取窗口。
- Scenes 中每段有独立 Frames 和从零开始的局部时间。后一个 Scene 的 Overlap 从前一段末尾借用帧数，Transition 可选 Fade、Wipe、Slide、Dissolve、Iris、Blinds 或 Diagonal。总帧数等于各段长度之和减去重叠部分，可让 Composition.Frames 为零自动推算。禁止三段同时重叠。Scene.Ease 可设为 animation.Smooth 或其他返回 0 到 1 的函数。
- Options.Samples 设为 2 到 16 会在每帧区间内多次采样并平均预乘 RGBA，产生运动模糊。使用浮点 Position 或 Time 才能体现帧内运动。Options.Progress 在导出每帧后同步调用，取消使用 context。
- ParseCaptions 支持 SRT 与 WebVTT 基本文本时间轴，调用 cues.At(f.Time) 获取可见文本，再由画笔排版。多行和内联标记原样保留，无样式解释。cues.Pages(54, 2) 每页最多两行，每行按 54 个显示列估算，每条字幕的时间平均分给各页。
- LoadClip 将本地可信短片解码成指定尺寸、帧率的 NRGBA 切片，通过 p.Image 绘制。音轨由 LoadAudio 单独解码。LoadClip 最多 128 MiB、4096 帧。长视频用 OpenVideo 按帧解码，见下文。

## 图层、视频与滤镜

```go
v, err := media.OpenVideo(path, 640, 360, c.FPS, media.Options{})
if err != nil { return err }
defer v.Close()
c.Layers = append(c.Layers, timeline.Layer{
    Start: 15, Frames: 60, Offset: 10, Bitmap: v.Frame,
    Rect: ui.Rect{X: 20, Y: 20, W: 320, H: 180}, Radius: 12,
})
c.Effects = effects.Settings{Exposure: .2, Saturation: -.1, Vignette: .25, Blur: 1}
```

可在上例的图层上继续配置播放和构图。

```go
layer := &c.Layers[len(c.Layers)-1]
layer.Playback = timeline.Playback{Rate: 1.5, Length: 45, Reverse: true, Loop: true}
layer.Transform = func(f animation.Frame) timeline.Pose {
    t := animation.Smooth(f.Progress())
    return timeline.Pose{Fit: timeline.Cover, Zoom: 1 + .2*t, Opacity: 1, Rotation: .05*t}
}
```

Playback 针对 Bitmap。Rate 默认 1，上限 64，源帧按向下取整采样。Length 从 Offset 算起，循环和倒放需要正长度。越界时保持最后一帧。Transform 使用输出图层的局部时间，Opacity 需显式填写，Rotation 用弧度，按框中心缩放旋转。Fit 可选 Stretch、Contain、Cover。空间变换在 CPU 完成，视频声轨需单独处理。

图层按数组顺序覆盖场景，Start 是全片帧号，Offset 是源素材偏移。Bitmap 和 Draw 二选一，Draw 收到局部帧。示例要求视频至少有 70 帧。VideoReader 在首次读取时启动 FFmpeg，返回的图像仅在下一次读取不同帧之前有效，倒放或大幅跳转会重启解码。每个并行任务独占读取器，持续使用到渲染完成。视频声音另用 LoadAudio 混入。

默认 CPU。可用 `omniui/baseui/gpu.Open()` 打开设备，检查错误后赋给 `c.Backend`，在渲染器关闭后释放设备。每个 goroutine 独占设备。GPU 用于离屏场景绘制与图层合成，转场、快门采样平均和滤镜仍由 CPU 完成，视频编码由 FFmpeg 完成。曝光范围为 ±8 档，饱和度增量为 -1 到 3，暗角为 0 到 1，模糊半径为 0 到 128 物理像素。

## 3D 镜头

用 `scene3d.Shot` 指定像素尺寸和场景函数，按需提供相机函数。两者收到同一个 `animation.Frame`，包含运动模糊所需的帧内位置。调用 `shot.Render(f)` 获取独立图像，再用 `p.Image` 绘制。底层复用 OmniGo 的 CPU 三角形光栅器，单个镜头每边最多 2048 像素。示例中的 [trefoil 和 visual](../../../examples/motion/film/film.go) 展示了闭合曲线建模、着色和相机运动。

## 编曲与混音

```go
song, err := audio.Render(ctx, audio.Composition{
    Bars: 4, Tempo: 120, BeatsPerBar: 4,
    Tracks: []audio.Track{{Instrument: audio.Bell, Gain: .4}},
    Compose: func(bar int, add func(int, audio.Note)) {
        add(0, audio.Note{Beat: 0, Beats: 2, MIDI: 60 + bar, Velocity: .8})
    },
})
if err != nil { return err }
c.Sound = song
```

导入路径为 `github.com/herlanai/omnigo/omniui/plugins/motion/audio`。Sound 使用 48 kHz 双声道交错 float32 PCM。Track.Notes 使用全曲拍数，Compose 内的 Beat 从本小节零点开始。显式设置 Gain 和 Velocity，零表示静音。支持 Sine、Bell、Pluck、Bass、Kick、ElectricPiano、Pad、DrumKit，也可用 Track.Sample 和 RootMIDI 载入乐器单音并线性重采样。Clips 允许配置起点、源偏移、循环、声像和淡入淡出。音轨混合后峰值超限时统一缩小。离线音频最多 10 分钟，视频导出时按帧数和帧率补静音或裁剪。

使用 `audio.Arrange(audio.Arrangement{Bars: 4, Tempo: 120, Seed: 7, Style: audio.Ballad})` 获取可编辑的旋律、和声、贝斯和鼓组。可替换调式、主音和和弦级数。命令行风格为 arpeggio、ballad、dance、lofi、cinematic、funk、jazz。固定种子可复现乐谱。

```go
score, err := audio.Arrange(audio.Arrangement{
    Style: audio.Jazz, Tempo: 132, Bars: 8, Seed: 13, Swing: .92, Humanize: .6,
    Sections: []audio.Section{
        {Bars: 4, Energy: .6, Fill: true},
        {Bars: 4, Energy: .95, Shift: 2},
    },
})
if err != nil { return err }
if err := audio.MIDI(ctx, score, []int{65, 0, 32, 0}, "jazz.mid"); err != nil { return err }
dry, err := audio.Render(ctx, score)
if err != nil { return err }
song, err := audio.Master(ctx, dry, audio.MasterSettings{
    Reverb: .18, Echo: .08, Compression: .55, Peak: .88, FadeOut: 180*time.Millisecond,
})
if err != nil { return err }
c.Sound = song
```

Swing、Humanize 和 Energy 范围为 0 到 1，段落总长度必须等于 Bars。Shift 移动旋律音级，Fill 加入段尾鼓花。MIDI 只写显式音符，采用格式 1、480 PPQ，每轨指定一个从零开始的 GM 音色。Master 保持原时长，尾音需预留时间。Peak 是线性采样峰值，不能用于认定 LUFS 或真峰值合规。Sound.Spectrum(t, bands) 对双声道分别进行 2048 点 FFT，输出 1 到 128 个对数频带的线性振幅。

可选包 `motion/audio/sf2` 通过 go-meltysynth 加载可信本地音色库。用 `sf2.Open(path)` 打开库，`bank.Presets()` 列出预置，将 `bank.Patch(0, 0)` 返回的音色赋给 Track.Patch，检查每一步错误。鼓组使用 bank 128。已有 MIDI 可调用 `bank.MIDI(ctx, reader, time.Second)` 保留一秒尾音。示例见 [score.go](../../../examples/motion/film/score.go)。

运行时可设置 MOTION_SF2 或指定 -sf2。Studio 也会查找应用 Resources 下的 GeneralUser-GS.sf2。可选的 [GeneralUser GS 2.0.3](https://github.com/mrbumpy409/GeneralUser-GS) 由 S. Christian Collins 制作。若需随 macOS Studio 打包，将原始音色库和许可文件分别放在 build/motion/GeneralUser-GS.sf2 和 build/motion/GeneralUser-GS-LICENSE.txt，设置 OMNI_STUDIO_BUNDLE_GS=1 再运行 Studio 构建。构建会核对两个文件的 SHA-256。音色库未提交到 Git，运行时不会自动下载。

## 输出与预览

| 接口 | 行为 |
| --- | --- |
| Still / Image / Images | 独立像素、PNG 或 JPEG、从 0 开始的序列如 frames/%04d.png |
| Frames / NewRenderer | 顺序回调或随机访问，像素在下次渲染前有效。Renderer 由同一个 goroutine 使用并 Close |
| GIF | Go 标准库调色板与抖动，最多 100 fps、10000 帧和 128 MiB 索引像素 |
| Video | MP4、MOV 使用 libx264 和 AAC，WebM 使用 libvpx-vp9 和 libopus。宽高需为偶数 |
| Audio / audio.WAV | WAV 使用 Go，MP3 需要 libmp3lame，AAC 和 M4A 使用 FFmpeg AAC |
| NewPlayer / Preview | 用 ui.Timeline 驱动，Play、Pause、Seek、Index 按帧定位。窗口关闭时调用 Close，错误可通过 Err 读取 |

export.Options.Workers 为 0 或 1 时串行，2 到 16 时并行绘制并顺序提交。并行仅适用于 CPU 和并发安全的绘制回调。使用单个流式 VideoReader 或 GPU 时保持串行。

压缩音视频使用外部 FFmpeg 可执行文件，按 Options.FFmpeg、MOTION_FFMPEG、PATH 的顺序查找。输出先写入同目录临时文件，成功后替换目标。图片序列按单张发布，取消后保留已完成的图片。

Studio 通过 `game/audio.OpenPCM(player.PCM())` 在 macOS 试听立体声。每个输出流使用独立回调，关闭播放器前先关闭输出。预览根据视觉时钟校正音频位置，有缓冲延迟，无法保证设备逐样本同步。创作代理可参考仓库内的 [Omni Motion Skill](../../../skills/omni-motion/SKILL.md)。

```sh
CGO_ENABLED=0 go test ./omniui/plugins/motion/...
MOTION_FFMPEG="$(command -v ffmpeg)" go test -count=1 ./omniui/plugins/motion/...
```

第二条命令在找到 FFmpeg 时额外执行压缩音视频编解码往返测试。完整示例见 [film.go](../../../examples/motion/film/film.go) 和 [命令行入口](../../../examples/motion/main.go)。

## Local MP4 without FFmpeg on macOS

Call `export.NativeVideo(ctx, composition, path, options)` from a worker to
encode a silent H.264 MP4 with AVFoundation. It respects the existing ordered
frame renderer and progress callbacks. Only completed output replaces the
destination. The native encoder may finish draining after cancellation.
Use `media.NativeFrame(ctx, path, at, maxWidth, maxHeight)` for a still from a
trusted local movie. It applies the track transform and returns Go-owned RGBA
pixels. Decoding can block until the OS call returns. Audio muxing, WebM and
streaming playback still use the existing media paths.

The following opt-in test uses a system encoder, cancels an in-progress export,
checks publication and reads a known frame back at half a second.

```sh
OMNIGO_NATIVE_VIDEO_TEST=1 CGO_ENABLED=0 go test ./omniui/plugins/motion/export -run '^TestNativeVideo$' -count=10
```
