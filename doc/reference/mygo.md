# 本地这份 MyGo 与上游的差

`third_party/mygo` 不是 `github.com/egoist/mygo@v1.0.0-beta.13` 的原样副本，是一份**本地分支**，装了上游没有的能力。升级 MyGo 前先读这一页。

差了几个文件、分别是哪些，不写在这里：跑 `make fork-diff` 现算（它按 `go.mod` 钉住的版本去模块缓存里跟 `third_party/mygo` 比）。手抄的数字没有一次活到下一次补丁。


## A 组：把引擎契约导出

`ui.NewEngineVideoPlayer(e media.Engine)` 是导出的，但 `media` 在 `internal/` 下，应用写不出参数类型。本地加了类型别名重导出（`media/media.go`、`scene/scene.go`），别名指向同一个类型对象，不动 `internal/` 的实现。

`ui.VideoPlayer.Engine()`（`ui/engine_export.go`）也是本地的：应用自己给的引擎要能取回来，才能在留着声音的同时关掉视频轨。1.0 起播放器把引擎存在 `p.eng` 上，这个方法跟着改了一行。

升级时：上游若把 `internal/media`、`internal/scene` 变成可命名的公开类型，删掉 `media/`、`scene/`，把应用与 `ui/engine_export.go` 的 import 换回上游路径；否则保留。（v1.0.0-beta.13 查过：两处仍然是 `internal/`。）

**发号器不再是本地的。** 0.11 时代本地在 `internal/scene` 里加过一个 `NextSurfaceID()`，因为两个生产者（`plugins/video` 的 mpv、`ui/video` 的 Media Foundation）各自从 1 数会撞号，撞号就是整墙同一画面。1.0 上游自己给了 `scene.NextNativeID()`（`internal/scene/surface.go:5`），注释里写的就是这件事，本地那份已删，`ui/video/mf_windows.go` 与插件改调上游的。

## B 组：把 GPU 画的那一帧读回来

要在**真构建**上录/截「用户看到的那一帧」，只能从交换链后备缓冲读。`ui.Window.CapturePage` 画的是内存里的最后一帧（raster），不是 GPU 画的。本地给渲染器加了帧 sink：`ui/record.go` 与 `internal/gpu/d3d11/capture.go` 是新增，`d3d11.go` 与 `ui/window.go` 各改一处。

升级时：这套 API 是新增的，不会与上游冲突；但 `drawFrame` 里那条 `r.sink == nil` 必须还在——它保证「要读整帧时别只画脏区」，否则读回的帧四周是旧画面。接线点在 `windowHost.makeGPU`（1.0 里 `SetFrameSink`/`SetCaptureErrorSink` 那段仍在同一个函数末尾），`h.frames` 计数在 `windowHost` 的字段里。

## C 组：mpv 播放引擎

`plugins/video/`：上游没有的 optional content engine。用 purego 加载 `libmpv-2.dll`，软件渲染拿 NV12 帧（RGBA 每帧要大一倍多，注释里算了），另有 D3D11 共享纹理零拷贝路径和给截图/CPU 光栅器用的 `ReadBack`。`plugins/internal/contentlib/` 是它专用的库加载器，按「显式路径 → 可执行文件旁边 → 打包的 Resources」的顺序找人要的 DLL。

demuxer 缓存上限：`Options.CacheBytes` 透传到 `engine.go` 的 `newNative`，把 `demuxer-max-bytes` 钉在调用方给的值（直播设 32MiB）。mpv 默认 150MiB 前向缓存对每一路直播都会一路填满，单路播放页的内存会持续上涨——这条是上限兜底，不是墙那侧的主要开销（墙的大头是非堆的 GPU 纹理与解码缓冲）。

`libmpv-2.dll` 为什么不在这个插件里：mpv 官方不发 Windows 二进制，第三方构建（shinchiro）只发整个 `.7z`，而 `mygo-plugin.json` 只能吃一个文件 + sha256。所以我们取包、验包、抽单文件（`tools/buildkit` 的 `fetch-mpv`），产物是应用资源 `resources/libmpv-2.dll`；运行时只听 `App.Path(PathResources)`。

升级时：这批文件是本地新增，冲突面在 `ui.NewEngineVideoPlayer` 的签名和 `media.Engine` 接口；签名一变它们会一起编译失败，这就是最好的提醒。视频文档在 `third_party/mygo/docs/ui/video.md`，示例在 `third_party/mygo/examples/video/`；README 原有两处失效链接已改到这两条实际路径。

## D 组：安装器文案走 LangString

安装器里「应用正在运行 / 仍未退出」两句原本写死英文，声明了语言的安装包只有向导是中文、弹框还是英文。现在按应用声明的语言取 `LangString`，没有的回落英文。坑在 `cmd/mygo/nsis.go` 的注释里：`nsisString` 会把 `$` 转义成 `$$`，这两句不能过它。升级时这处要一起搬回去。

## E 组：VideoPlayer 的 tick 定时器泄漏（卡死）

`ui/video.go` 的 `VideoPlayer.tick()` 原来只把 `p.timer = nil`，不取消已经挂上的定时器。
引擎唤醒（`setWake`）会把 `p.tick` 直接 post 到主线程，这时如果还有一个 16ms 定时器在引擎的
`timers` 里，它会被丢掉引用但继续留在队列里；每次唤醒都多挂一个。墙上多路真实取流跑一会儿
后，主线程一直在 `runTimers` 里循环处理越来越多的 16ms tick，窗口变「未响应」。
本地改成 tick 开头先 `p.cancelTick()`（从定时器回调进来时该定时器已由 `runTimers` 摘掉，
取消是空操作；从引擎唤醒进来时会真正停掉挂着的那个）。升级时如果上游已经处理，删掉这处。

## F 组：隐藏页里的 tight 布局盒

Router 留在后台的页面是 `Hidden` 的。`layoutTight` 遇到 `underHidden(id)` 的 tight box 直接
`continue`，末尾却把这一轮 `tightDirty` 整段丢掉——页面重新显示时，这个盒子的新内容没有
再排过，尺寸停在旧值或 0。墙上从播放页返回后底栏高度不对、内容不布局，就是这条。

本地在 `ui/engine.go` 加 `hiddenTight` 记录被跳过的 id，`ui/layout_flex.go` 的 `layoutTight`
在 `underHidden` 分支存进去，`ui/boundary.go` 的 `setHidden` 与 `ui/engine.go` 的
`Element.Hidden` 在显示时调用 `showTight` 把它放回 `tightDirty`。回归测试
`ui/hidden_tight_test.go` 的 `TestShowWhileHiddenLaysOutOnShow` 覆盖「隐藏页里切换内容再返回」。
升级时如果上游已经修好，整组删掉。

## 升级怎么做

把本地这份当补丁：旧版上游树做 base、本地树做提交、新版上游树做第三个提交，三路合并。v0.11.1 → v1.0.0-beta.13 那次（`chore/mygo-1.0`）有三处冲突：`internal/gpu/d3d11/d3d11.go`（本地塞 sink 字段，上游在同一结构体里加了 `built`，两边都留）、`ui/video/mf_windows.go`（发号器改名，取上游的）、`ui/window.go`（上游整个重写了这个文件，取上游的，再把 sink 接回去）。其余被改的上游文件自动合上——**没冲突不等于语义对，合并后要逐处核**。

1.0 是 UI 引擎换代，`docs/ui/migration.md` 里两节必读：`## Silent changes`（编译能过但语义变了）与 `## What 1.0 leaves out`（这些 API 没有了）。本仓库踩到的具体几处：

- `plugins/updater/native` 并进了 `plugins/updater`，`native.Plugin` → `updater.Plugin`（`main.go` 已改）。
- `ui.Recorder` 的帧与 `Window.CapturePage` 的帧仍然都不是 GPU 那一帧，B 组的理由不变。
- 本地那个发号文件已删，改用上游的 `scene.NextNativeID()`，见 A 组。
- `App.Run` 仍然会写崩溃日志，`applog.InstallCrash` 仍挂在 `App.WhenReady` 上，不用改。

升级后 `go tool mygo migrate-ui` 一定要跑（先不带 `-write` 看清单）：1.0 的 migrator 认得 `internal/`、`cmd/`，0.11 那年它在这些目录下一条都不报。它留下的 TODO 逐条要人判断，不是自动能改完的。

## 核对

`make agents-check` 验这一页引用的每个路径存在、行号在文件范围内。技能（`.agents/skills/`）跟着 CLI 版本走，升级后跑 `go tool mygo install-skills .`；漏装没有任何报错，所以由 `make skills-check` 让 CLI 自己写一份到临时目录，再逐字节比。
