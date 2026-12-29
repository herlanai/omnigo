# OmniGo 与 MyGo 的本地对照

`compare` 使用同一份输入、计时循环和结果断言，分别编译两个项目的公共 API 适配器。运行时需要两个项目都能使用的 Go 工具链，以及本地已有的构建依赖。参考仓库只用于导出指定版本。适配器位于 `testdata`，MyGo 代码的依赖关系只存在于临时参考模块中。

从 OmniGo 根目录运行以下命令。更换版本时同步更新报告中的版本说明，命令行的 `-revision` 只是报告标签。

```sh
export GOTOOLCHAIN=go1.27.5 CGO_ENABLED=0 GOWORK=off
work=$(mktemp -d "${TMPDIR:-/tmp}/omni-compare.XXXXXXXX")
ref=bc92d2ab6f8f4d81ae0cd66570cbe36f1955ce64
before=4b543e7381a78f74fb07cc175db617b79f96a639
mkdir "$work/mygo" "$work/before"
git -C ../mygo archive "$ref" | tar -xf - -C "$work/mygo"
git archive "$before" | tar -xf - -C "$work/before"
go run ./tools/compare -reference "$work/mygo" -revision "$ref" \
  -baseline "$work/before" -count 9 -benchtime 400ms -out "$work/core"
go run ./tools/compare -reference "$work/mygo" -revision "$ref" \
  -baseline "$work/before" -frames -count 9 -iterations 1610 -out "$work/frames"
```

每个输出目录必须是新目录。保留 `raw.txt`、`summary.md` 和逐轮统计 `ranges.csv`。只测当前实现与参考时可以省略 `-baseline`，指定单项可用 `-bench '^BenchmarkFind$/^Unicode$'`。

- 每个目标一个临时测试程序。每轮轮换执行顺序，每个进程使用 `GOMAXPROCS=1`、`-test.cpu=1`、`-test.benchmem`。不用竞态检测或剖析器采集正式数据。
- 文档打开包含创建缓冲区与取得快照。随机读同时验证行首、行号和内容。编辑与撤销用 ASCII 使两边的字节位置和符文位置相同。Diff 从两个字符串开始，包含构造公共 API 所需对象与读取全部 hunk。分布式修改逐项核对所有区间。原始 OmniGo 缺少其中一部分查找与精确 Diff 行为，表格用空缺标明。
- 查找的 Change 在两个查询之间交替，Next 在热索引上移动。每步都验证总数和选中文本。正则样例覆盖两种 ASCII 模式，不能代表所有 Unicode、捕获组或复杂表达式。翻译包含固定文案、参数、区域回退和复数消息。Derived 测一次写入和一次派生读取，依赖跟踪策略各自采用项目的公开机制。
- 离屏帧每次从数据变更到生成一张新的 1× RGBA 图片。使用默认浅色样式和各自字体。列表每行高 56 像素，展示三段文字，十万行，每帧滚动 8 像素。网格有 20 列、30 行，每格有独立底色和每帧变化的数字。文档有 40 段英文，窗口宽度从 800 到 640 循环，高度 600。预检验证像素位移、每格的颜色和更新、窗口尺寸与各垂直区域有文字。平台字体、行距、滚动条以及布局实现允许有差异。这里没有测量 GPU 展示、输入延迟或原生帧率。
- `B/op` 是 Go 基准记录的累计分配字节数。每一项的中位数独立计算。分配次数、长期持有的数据量、峰值和进程物理占用应分开阅读。

## macOS 原生窗口

该命令会将三个计数器依次放到桌面前台。请先保存当前工作，不要在计时过程中切换窗口。只在本地可信副本上运行。沿用上面的 `work` 和工具链。

```sh
cp tools/compare/native/testdata/reference.go.in "$work/reference.go"
(cd "$work/mygo" && go build -mod=readonly -trimpath -tags mygo_noinspector \
  -ldflags '-s -w -X github.com/egoist/mygo.production=1' -o "$work/ref-counter" "$work/reference.go")
go build -mod=readonly -trimpath -ldflags '-s -w' \
  -o "$work/our-counter" tools/compare/native/testdata/omni.go
go build -mod=readonly -trimpath -tags omnigo_goonly -ldflags '-s -w' \
  -o "$work/compact-probe" tools/compare/native/testdata/omni.go
go run ./tools/compare/native -omni "$work/our-counter" -compact "$work/compact-probe" \
  -mygo "$work/ref-counter" -rounds 9 -idle 5s > "$work/native.csv"
```

程序启动后收集框架就绪信号，并确认 WindowServer 中出现属于该进程的可见零层窗口。两者都满足的时间是观测上界，无法证明首帧像素上屏的时刻。各应用先预热一次，再轮换次序。用 `proc_pid_rusage` 采集子进程的 RSS、物理占用和最后约四秒的进程 CPU 用时。CPU 按 Mach 时基换算，并按退出时的总 CPU 用时校验上限。仅记录子进程，不含 WindowServer、GPU 和其他系统服务。测试结束关闭标准输入，等待应用本身正常退出。监测程序不截图，不向其他应用发送输入。
