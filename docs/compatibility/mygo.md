# OmniGo 与 MyGo 同机对照

2026-12-29 UTC。测试机为 Apple M2 Max，macOS arm64。MyGo 取本地已有的
`bc92d2ab6f8f4d81ae0cd66570cbe36f1955ce64` 归档，OmniGo 的优化前基线为
`4b543e7381a78f74fb07cc175db617b79f96a639`。两个归档目录独立。参见[复测命令](../../tools/compare/README.md)。

## 已完成的测量

使用 Go 1.27.5、CGO_ENABLED=0 和单个逻辑处理器。三组程序按轮次轮换顺序。文档等核心操作每项每轮 400 ms，CPU 离屏帧每项每轮 1,610 次。下面列出这次九轮采样的中位数。采样早于最后的尺寸绑定和 AppKit 遮挡修复，不能据此推断该修复的耗电量或帧率。

| 操作 | OmniGo | MyGo |
| --- | ---: | ---: |
| 打开十万行多语文本 | 4.30 ms | 5.46 ms |
| 4,096 处编辑并撤销 | 1.15 ms | 40.84 ms |
| 3,000 处分散的行差异 | 1.69 ms | 16.51 ms |
| 忽略大小写并切换查询 | 182 µs | 200 µs |
| 编辑后写入复用内存缓冲区 | 72.5 µs | 115.9 µs |
| 十万行列表滚动一帧 | 0.254 ms | 0.840 ms |
| 网格更新 600 格并绘制 | 0.860 ms | 2.084 ms |
| 网格更新一格并绘制 | 0.775 ms | 1.498 ms |

- [30 项核心操作](../benchmarks/mygo-2026-12-29/core.md)的[逐轮结果](../benchmarks/mygo-2026-12-29/core-raw.txt)和[范围](../benchmarks/mygo-2026-12-29/core-ranges.csv)保留首轮的高波动。Slice 返回不可变字符串，连续内容可共享源存储。Save 校验写出的字节，未计入磁盘写入。
- [5 项离屏帧](../benchmarks/mygo-2026-12-29/frames.md)的[逐轮结果](../benchmarks/mygo-2026-12-29/frames-raw.txt)和[范围](../benchmarks/mygo-2026-12-29/frames-ranges.csv)包含连续滚动、跳转、两种网格更新和换行重排。两边使用各自默认字体，输出为 1× RGBA 图片。早期[六轮预试](../benchmarks/mygo-2026-12-29/frames-pilot.md)中换行比旧版慢，保留[原始样本](../benchmarks/mygo-2026-12-29/frames-pilot-raw.txt)供复核。
- 以上 35 项中，OmniGo 在这台机器上的 315 次同轮耗时比较均低于 MyGo。测量只覆盖这些输入和接口。分配字节、次数与进程物理占用分开统计。
- [长选项列表](../benchmarks/mygo-2026-12-29/options-own.txt)与[终端](../benchmarks/mygo-2026-12-29/terminal-own.txt)只有 OmniGo 自身前后对比，采用 Go 1.26.6，六轮交替执行。旧版十万项触发[节点预算上限](../benchmarks/mygo-2026-12-29/before-options-limit.txt)，该项没有旧版耗时。

## 原生窗口和剩余差距

[六轮](../benchmarks/mygo-2026-12-29/native-1.csv)和[九轮](../benchmarks/mygo-2026-12-29/native-final.csv)原生计数器在本轮开发中途采集，均移除了调试符号。九轮时，Go-only、含 Web 主窗口支持的 OmniGo 和 MyGo 的可执行文件分别为 8.03、11.73、8.63 MB。就绪且 WindowServer 可见的中位时间分别为 236、268、261 ms。含 Web 主窗口支持的构建体积更大，可见时间也曾落后。窗口可见是观测上界，不能确定首个像素呈现的时刻。

锁屏时的连续动画试跑未形成有效配对，已排除。原生窗口改为按 AppKit 可见区域暂停显示链接和备用定时器。回归覆盖完全遮挡、重复暂停、按需重启和关闭。解锁后的持续呈现、跨平台 GPU、移动设备、人工读屏等仍缺同条件证据。[历史控件审计](controls/README.md)继续保留各项差距。
