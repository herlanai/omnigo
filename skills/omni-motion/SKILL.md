---
name: omni-motion
description: 用 OmniGo 的 Omni Motion Go 插件制作、修改和导出程序化短片、动态字幕、配乐和音视频合成。用户要求用 Motion 创建视频、按帧动画、用 SF2 自动编曲或在 Studio 预览合成时使用。
---

# Omni Motion 创作

在 OmniGo 仓库根目录工作。先读 [插件 API](../../omniui/plugins/motion/README.md)，参考 [示例分镜](../../examples/motion/film/film.go) 和 [编曲](../../examples/motion/film/score.go)。在 github.com/herlanai/omnigo/omniui/plugins/motion 下按需导入公开子包。用 timeline.Composition 编排分镜，用 animation.Frame 驱动动画和 scene3d.Shot，用 transition 和 effects 处理画面，用 media 读取素材，用 player 预览，用 export 导出。

1. 确认目标时长、画幅、帧率、声音和输出路径。保留用户素材，缺少视觉素材时用画笔原创图形。新建独立的作品包，避免把文案和项目资源写入引擎。
2. 按帧列出分镜。场景时长之和减去转场重叠应等于总帧数。场景内动画用局部 Position，跨场景字幕和视频放在 Composition.Layers 上。图层从 Start 进入，源帧从 Offset 开始。用同一帧率读取视频，检查源长度，预览和导出各自独占读取器并 Close。
3. 用 audio.Arrange 生成可编辑四轨，记录 Seed、节奏和音色。4/4 拍时每小节秒数等于 240 除以 BPM。按需加载可信 SF2，缺失指定的音色时说明原因。旁白和音效用 Clips 混合，检查开头、转场和结尾，避免误裁剪或意外静音。
4. 在导出前用 export.Image 抽查首帧、转场两侧、字幕最长的一帧和尾帧。检查边缘、层序和可读性。需要运动模糊时基于浮点位置采样。先在 CPU 确认结果，再按需启用 GPU。
5. 用 context 支持取消，报告 export.Options.Progress。压缩格式需 FFmpeg。导出后读回文件，检查尺寸、帧数、音轨、时长及可播放性，交付文件链接与复现命令。

在仓库内可先跑示例验证工具链。修改作品后改用作品自己的入口。

```sh
CGO_ENABLED=0 go run ./examples/motion -frame 119 -out build/motion/check.png
CGO_ENABLED=0 go run ./examples/motion -music ballad -seed 7 -out build/motion/check.wav
CGO_ENABLED=0 go run ./examples/motion -music ballad -seed 7 -scale 2 -samples 2 -out build/motion/check.mp4
```
