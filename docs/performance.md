# 性能与健壮性验收

下列算法、离屏绘制和窗口测试的统计口径各自独立。

[MyGo 同机对照](compatibility/mygo.md)列出文档、查找、响应式状态、翻译、离屏帧和原生窗口的测量范围。[复测工具](../tools/compare/README.md)可输出每轮样本、中位数及波动区间。

[2026-12-22 优化记录与复测命令](optimization-2026-12-22.md)分开记录了属性刷新、
CPU 整帧绘制、编辑器构建和测量、Markdown 追加及移动画布分配。

## 基准范围

以下微基准只测算法核心。

baseui 新增 `BenchmarkMount100Controls`，测 100 控件的校验、快照与行列布局，不含窗口、GPU 或像素绘制。Go CPU 画廊是功能/视觉验证，不是性能对照。

- `BenchmarkDiffUnchanged`：复用同一个不可变树，跳过更新。
- `BenchmarkDiffOneOf10000`：10,000 个兄弟节点中更新一个属性；仍需扫描兄弟列表，不是 O(1)。不包含新树创建、布局或绘制。
- `BenchmarkVirtualMillionRows`：计算百万行固定高度列表的可见范围，不含行组件创建或渲染。
- `BenchmarkPublish`：16 个已经满的订阅队列，测丢弃路径；不能拿它与同步调用 16 个回调的基准直接比较。

```sh
go test -run '^$' -bench . -benchmem -count 5 ./omniui ./internal/runtime/event
```

基准必须说明 CPU、OS、Go 版本、构建模式、样本数、工作负载、分配量与测量边界。不可用竞态检测版本的数据当发布性能。

## 100 倍目标的后续验证

| 目标 | 必须测量的内容 |
| --- | --- |
| 运行性能 | 同一应用的启动、空闲 CPU、RSS、输入到显示 P50/P95/P99、帧时间、吞吐与分配 |
| 界面构建速度 | 分别测 UI 树构建、布局、绘制与项目冷/热编译；不能混为一个指标 |
| 大数据界面 | 固定数据集下的列表、表格、编辑器、图表与流式更新；验证结果等价 |
| 健壮性 | 崩溃、资源泄漏、竞态、死锁、故障恢复与取消传播；不是单一倍率 |
| 开发效率 | 固定任务的完成时间、配置步骤、生成物正确率与可维护性；不能由代码行数推断 |
| 兼容性 | 各 OS/架构、DPI、IME、无障碍、GPU/软件路径与安装升级实测 |

当前测试使用确定性同步验证依赖失败、清理、异常、背压、取消和更新协议，另有 RPC 与树差分的模糊测试。它们是建立质量门槛的起点，不是整套桌面框架稳定性的证明。

## 2026-11-19：布局测量缓存与输入脏标记

参考细粒度更新模型（signal 变化只影响读取它的节点），本轮在两个层面减少"没有变化的重复工作"：布局阶段重复测量，以及输入事件后的空帧全量重建。

环境：Apple M2 Max、darwin/arm64、Go 1.26.0，`CGO_ENABLED=0`，非 race 构建，每组 5 个样本，下表为中位数。基准只与本仓库本轮修改前的实现比较。

**测量缓存**：`Surface.measure` 在单次 relayout 内按（元素，可用宽度）记忆化。同一帧布局会因父容器测量、grow 分配与摆放循环对同一元素重复测量 3-4 次，文本测量（`font.MeasureString`）是主要成本。缓存在每次 `relayout` 清空，主题与字体在同一 relayout 内不变，结果一致；`measureContent` 回调从"多次调用结果一致"收紧为"首次调用生效"，与既有行为的差异仅在回调本身不纯时。

| 测量 | 修改前 | 修改后 | 说明 |
| --- | ---: | ---: | --- |
| Mount 100 个文本控件 | 134,201 ns / 101,342 B / 312 allocs | 90,805 ns / 99,741 B / 212 allocs | 耗时约 -32%，分配次数约 -32% |
| 虚拟列表 Mount（1,000 项） | 191,748 ns / 127,205 B / 370 allocs | 46,557 ns / 83,042 B / 230 allocs | 耗时约 -76%，分配约 -35% |

**输入脏标记**：`Surface.TakeDirty` 让宿主在输入处理没有改变可见状态时跳过整个 Mount-渲染管线。此前鼠标在静态内容上移动也会触发全量树重建、布局与光栅化。标记是保守的：hover/focus/pressed 变化、拖拽选区、滚动、文本与输入法编辑、键盘与滚轮事件、运行过帧回调或存在活动动画的 `Advance`、以及一切 `relayout` 都会置脏；只有"无按压且悬停目标不变的 move"不置脏。macOS 宿主在事件路径上以 `TakeDirty` 门控重绘，`paint` 完成后消费标记；激活、缩放、无障碍请求与动画唤醒仍强制重绘，行为不变。跳过空帧的收益取决于交互负载，本轮未做端到端空闲 CPU 测量，不声明具体倍率。

验证：`dirty_test.go` 覆盖空 move 不置脏、hover/按键/输入/动画置脏与 `TakeDirty` 消费语义；`TestMeasureCacheStaysConsistentAcrossRelayout` 验证缓存清空后几何一致；`./omniui/... ./omniwindow/...` 全部通过（含 `-race`），其中宿主原生探针（AppKit 窗口、键盘、输入法标记文本）在修改后通过。拖拽、悬停提示与滚动条的原生手感仍需按惯例人工验收。

复现：

```sh
CGO_ENABLED=0 go test ./omniui/baseui -run '^$' -bench 'BenchmarkMount100Controls|BenchmarkVirtualListMount' -benchmem -count 5
CGO_ENABLED=0 go test ./omniui/baseui -run 'TestTakeDirty|TestMeasureCache' -v
CGO_ENABLED=0 go test -race ./omniui/... ./omniwindow/...
```

## 2026-11-11：CPU 光栅化与原生窗口帧缓冲

环境：Apple M2 Max、darwin/arm64、Go 1.26.0，`CGO_ENABLED=0`，非 race 构建，每组 5 个样本，下表为中位数。基准只与本仓库优化前实现比较，不是与 golet 的对照。

CPU profile 在固定控件负载下显示 `Painter.rasterShade` 累计占采样的 91.19%。本次将循环边界和纵向剪裁计算移出像素内循环，避免为完全不可见像素计算颜色，给完全不透明像素直接赋值，并在圆角之外使用轴向距离代替 hypot。抗锯齿、半透明混色和分数剪裁规则保持一致。

负载：640×480 DIP，8 行，每行 Label / Button / Badge，外层 Card。布局在计时之前完成，只测绘制；原有 RenderScaled 仍返回独立快照。

| 测量 | 优化前 | 优化后 | 说明 |
| --- | ---: | ---: | --- |
| 1× 渲染 | 10.735 ms | 6.359 ms | 耗时降低约 40.8% |
| 2× 渲染 | 42.106 ms | 24.397 ms | 耗时降低约 42.1% |
| 2× 每帧分配，独立快照 | 4,950,218 B | 4,950,215 B | 保留快照所有权，分配基本不变 |
| 2× 每帧分配，调用方复用帧 | 4,950,218 B | 34,948 B | 新 RenderScaledInto 路径，降低约 99.3% |
| Mount 100 个文本控件 | 63.247 µs / 81,946 B | 62.655 µs / 81,946 B | 未优化此路径，不将微小波动视为提升 |

Studio 原生窗口使用共享的单个 RGBA 帧、PNG 输出 buffer 和 PNG encoder buffer；多个窗口不会各自保留一套 Go scratch buffer。DPI/尺寸变化时替换帧，最后一个演示窗口关闭时释放全部 scratch 引用。NSData 同步复制编码数据后才允许复用，不改变 Render/RenderScaled 的独立图像所有权。

另一个渲染加 PNG 编码负载（640×480 DIP、2×、Card / Heading / Button）在同一优化后绘制实现上比较临时分配与复用：每帧分配中位数 **5,828,373 B → 20,012 B**，分配次数 **68 → 35**；耗时 **37.018 ms → 37.115 ms**，没有可证明的编码性能提升。这个比较隔离了 buffer 复用的影响，不是完整优化前后的帧管线耗时对比。

复用会保留一帧和编码工作区以减少分配与 GC 压力，**每帧分配降低不等于进程 RSS 同比例降低**。本批没有测量 AppKit 上传/显示、应用启动、空闲 CPU、长期 RSS 或端到端输入延迟，仍需原生设备场景验证。绘制按需运行策略不变。

验证：确定性随机几何逐像素对照旧光栅器，覆盖 1/1.25/2/3×、透明度、圆角边框和分数剪裁；验证帧重用清屏、快照独立、无效目标拒绝与关闭释放；按钮、卡片、输入框、树形表格的 8 张 2× 明暗 PNG 与优化前字节一致。

复现与原始记录：

```sh
CGO_ENABLED=0 go test ./omniui/baseui -run '^$' -bench 'BenchmarkControlsRender|BenchmarkMount100Controls' -benchmem -count 5
CGO_ENABLED=0 go test ./omniwindow/host -run '^$' -bench BenchmarkFramePipeline -benchmem -count 5
```

- [优化前](benchmarks/render-2026-11-11-before.txt)
- [优化后及复用路径](benchmarks/render-2026-11-11-after.txt)
- [原生帧 PNG 管线](benchmarks/frame-pipeline-2026-11-11.txt)

## 虚拟列表新增实现的规模检查

`BenchmarkVirtualListMount` 包含 VirtualList 构建与 Surface.Mount，640×480 Surface、240 DIP 视口、48 DIP 行高、overscan=2，每个可见项包含选择按钮与文本。同一机器 Go 1.26.0 / Apple M2 Max / darwin arm64、CGO_ENABLED=0，3 次采样中位数：1,000 项 **70.766 µs / 72,843 B / 300 allocs**；1,000,000 项 **71.057 µs / 72,843 B / 300 allocs**。这说明该固定视口没有随总行数构建全部元素；不代表真实数据获取、可变行高或像素绘制性能。原始输出见 [虚拟列表记录](benchmarks/virtual-list-2026-11-11.txt)。


## 2026-11-14：缓存与原生提交测量

Apple M5 / darwin arm64 / Go 1.26.2，CGO_ENABLED=0。DiffView 预热后只测构建，不含 Mount、首次 diff、绘制：1,000 行与 100,000 行均约 9.4 KB、30 allocs/op，3 次样本见 [原始记录](benchmarks/alignment-diff-2026-11-14.txt)。与全量检查并行执行，耗时存在竞争，不声称相对 golet 的性能倍率。

运行 CGO_ENABLED=0 go run ./examples/studio/cmd/framecheck，在主线程创建并关闭 AppKit 窗口；640×480 DIP、2×、100 次 image copy / setImage / displayIfNeeded 提交，P50 935 µs、P95 1.958 ms、P99 3.154 ms。见 [原生提交](benchmarks/native-submit-2026-11-14.txt)。不包含硬件输入、应用绘制和 compositor 呈现。首次 Go benchmark 线程被 AppKit 拒绝，已改用主线程命令。

运行 go run ./tools/cmd/idle PID 60 可采样 CPU/RSS；CPU 是系统平滑值，RSS 单位 KiB。30 秒样本不构成长期泄漏验收。真正输入到屏幕延迟仍需平台呈现时间戳或外部仪器验证。

[30 秒原生计数器采样](benchmarks/native-idle-2026-11-14.csv)末段 CPU 0%，RSS 119200–129888 KiB；不代表长期稳定上界。


## 2026-11-14：CodeEditor 文档快照缓存

Apple M5 / darwin arm64 / CGO_ENABLED=0，三次采样。未修改文档的热构建：
1,000 行为 11,486 B/op、38 allocs/op；100,000 行为 11,497 B/op、38 allocs/op。
测量只包含 CodeEditor 构造，不包含 Mount、首次词法分析、编辑更新、绘制或呈现。
与全量检查并行运行，耗时存在竞争，不据此声称 Golet 对照加速或端到端提升。
原始记录：[editor-cache-2026-11-14.txt](benchmarks/editor-cache-2026-11-14.txt)。

普通输入/文本域绘制通过 rope 行索引跳过屏幕外文本；专项测试用字体测量探针
确认屏幕外行未被测量。复杂文字排版、长行横向裁剪前的测量仍不在本轮覆盖范围。


## 2026-11-14：增量高亮与树形索引

[原始记录](benchmarks/incremental-2026-11-14.txt)，Apple M5 / darwin arm64，CGO=0，
每组 3 次。1 万行 Go 文档交替修改第一行，高亮重新扫描 1 行，约 502 KB/op、
14 allocs/op：行数组/状态索引仍整体分配，不能称为常数空间编辑。

固定视口的增量树热构建，1,000 与 100,000 根节点均约 44.3 KB/op、149 allocs/op。
基准不含 Mount、绘制、真实数据访问及结构变更；模型变更时仍需复制扁平数组。
没有 Golet 等价对照或原生呈现延迟比较，不声明性能倍率。


## 2026-12-10：omnicode 大文档与持续更新

Apple M5 / darwin arm64。框架基准使用 Go 1.26.6，应用基准使用 Go 1.27.3；以下为各自同工具链的前后对照，非 race 构建。原始数据存于相邻 omnicode 项目的 `artifacts/performance-editor`、`artifacts/performance-shared` 和 `artifacts/performance`；编辑器报告记录了基线恢复方式及测量边界。

| 同负载场景（3 次中位数） | 优化前 | 优化后 | 范围 |
| --- | ---: | ---: | --- |
| 10 万行单字符修改及编辑器构建/测量 | 197.56 ms | 22.27 ms | 单线程；不含绘制和原生呈现 |
| 10 万行唯一纯文本冷初始化/测量，最后一轮精确度量循环 | 57.54 ms | 32.90 ms | 单线程；不含文件读取和绘制 |
| 10 万行中插入一行，首次 diff 及控件构建 | 4.07 ms | 2.74 ms | 单线程；不含绘制 |
| 500 节 Markdown 完整重复帧 | 4.739 ms | 2.092 ms | 单线程；包含构建、布局、绘制和 RGBA，不含原生提交 |
| 纯段落流式 Markdown，8 次追加 | 3.670 ms | 1.955 ms | 单线程；同版本强制完整解析与增量解析对照 |
| 2000 行裁剪列表绘制 | 10.801 ms | 0.973 ms | 两侧 GOMAXPROCS=10；固定视口 |
| 1 万行终端历史 View 构建 | 23.1 µs | 5.42 µs | 不含栅格绘制；B/op 从 275633 降至 29921 |

优化包括共享编辑器可视行缓存、逐行精确字体度量复用、纯文本结构扫描快路径、diff 容量预分配、屏幕外普通控件绘制裁剪，以及 RichTextState 有界布局复用。RichText 缓存不保存回调，字体/宽度/内容/排版参数变化使缓存失效。流式 Markdown 只增量处理可安全独立的纯段落；引用、列表、代码围栏、HTML 等采用完整解析。终端快照复用不可变历史行，避免每次输出复制整段历史。

以上不是整个应用相对 Golet 的性能倍率。应用另有同一 7.4 MB 文档的进程启动、打开、CPU 首屏和 PNG 对照，记录在 `omnicode/artifacts/performance/first-image.json`。原生输入到屏幕延迟、长期 RSS、复杂脚本排版未由这些基准证明；10 万行编辑仍存在约 49 MB/op 的分配，不能称为常数空间编辑。

最终 build 64 包内程序复测（同机、GOMAXPROCS=1、预热一次后交替运行 5 次）：7.4 MB / 10 万行文档的启动 + 打开 + 1440×900 CPU 首屏 + PNG，中位数为旧框架版本 **71.94 ms**、迁移后的 build 63 **409.38 ms**、本次 build 64 **104.84 ms**。相对 build 63 降低约 74.4%，但仍比旧版慢约 45.7%；尚未实现整体性能超过旧版。此项比较实际历史二进制，编译器和实现均随版本变化，不将差异全部归因于框架。原始 JSON 保存了二进制与文档 SHA256 及每次耗时。

## 2026-12-12 普通控件 GPU 后端

Apple M2 Max，darwin/arm64，Go 1.26.6，CGO_ENABLED=0，非 race。固定使用
`examples/control-showcase` 的浅色仪表盘，1320×1000 DIP，2× 输出
2640×2000。两条路径均预先挂载、预热一次，复用同一尺寸的 RGBA 目标。
每组 5 次 Go benchmark，表中为中位数。

| RenderScaledInto | 耗时 | Go 分配字节 | Go 分配次数 |
| --- | ---: | ---: | ---: |
| CPU | 18.557 ms | 66,888 | 385 |
| Metal | 4.115 ms | 66,283 | 401 |

CPU 五次均值（ms/op）分别为 18.462、18.728、18.557、18.555、19.286。
Metal 为 4.115、4.274、4.109、4.038、6.322。Metal 计入命令生成、上传、
GPU 执行、等待和同步读回。两组均不含建窗、Mount、窗口呈现和输入延迟。
Go 分配统计不计驱动或 GPU 常驻内存。该场景的耗时比约为 4.51，不外推到
其他界面、设备或整应用帧率。深浅主题及键盘操作前后共四帧，CPU 与 Metal
逐像素 RGBA 通道最大差值均为 1（满值 255）。

```sh
OMNIGO_TEST_CONTROL_GPU=1 CGO_ENABLED=0 go test -v -count=1 ./examples/control-showcase -run TestDashboardGPU
OMNIGO_TEST_CONTROL_GPU=1 CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkDashboardRender2x$' -benchmem -count=5 ./examples/control-showcase
```

## 2026-12-18 静态富文本

```sh
CGO_ENABLED=0 go test ./omniui/baseui -run '^$' -bench '^BenchmarkRichPaint$' -benchmem -count=5
```

[富文本命令微基准](benchmarks/rich-paint-2026-12-18.txt)在 Apple M2 Max 上用 Go 1.26.6、CGO_ENABLED=0 运行五次。相同布局、2× 缩放、256 组标题和段落，预热后重新生成命令的中位数为 58.15 µs，允许复用为 0.387 µs。每次分配由 472 B 降至 456 B。此测试使用空渲染器，没有 Markdown 解析、GPU 提交、应用事件调度或窗口采样。自定义画布仍逐帧调用。重挂载、主题变化、滚动和缩放会使旧命令失效。

## 2026-12-18 编辑器

编辑器用有序的括号位置索引支持双向查找，删除旧的逐行宽度估算数组，沿用实际字体测量。按行数预留可视行空间，不换行时跳过额外的字体构造。以下数据是同一台 Apple M2 Max 上 OmniGo 修改前后的 Go 微基准，每组执行三次，每次五次迭代，表内为中位数。计时覆盖构建和测量，不包含 macOS 窗口呈现。

| 负载 | 修改前耗时 | 修改后耗时 | 修改前分配 | 修改后分配 |
| --- | ---: | ---: | ---: | ---: |
| 10 万行 Go 代码，单字符替换 | 22.94 ms | 16.78 ms | 49.28 MB | 24.21 MB |
| 10 万行不同文本，首次构建 | 39.87 ms | 38.02 ms | 57.65 MB | 40.32 MB |

这两项分配量使用十进制 MB。极短的热构建样本波动较大，例如不换行的热构建中位数由 5.58 µs 升至 8.08 µs，不能据此推断所有编辑操作都变快。完整的[修改前数据](benchmarks/editor-before-2026-12-18.txt)和[修改后数据](benchmarks/editor-after-2026-12-18.txt)保留了每次测量。

```sh
CGO_ENABLED=0 go test ./omniui/baseui -run '^$' -bench '^(BenchmarkEditor100K|BenchmarkEditor100KEdit|BenchmarkEditorUnique100KCold)$' -benchmem -benchtime=5x -count=3
```

## 2026-12-18 窗口内存

Metal 直呈按需分配 CPU 帧缓冲。对于 960 × 600 点的 2× 窗口，省去一份 1920 × 1200 的 RGBA 数组可减少约 8.79 MiB 的 Go 堆分配。原生 Metal 测试覆盖了直呈、截图和位图回退。内置 Inter 字体直接解析嵌入字节，省去所用字重的堆副本。实际进程驻留内存还受系统框架、驱动和物理页分配影响。
