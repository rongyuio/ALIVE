# 本地这份 MyGo 与上游的差

一句话：`third_party/mygo` 不是 `github.com/egoist/mygo@v0.11.1` 的原样副本。
它是一份**本地分支**，装了三块上游没有的能力。升级 MyGo 前先读这一页。

## 事实（可复跑）

```
go.mod:
  require github.com/egoist/mygo v0.11.1
  replace github.com/egoist/mygo => ./third_party/mygo
```

核对本地改了什么：

```powershell
$up = "$(go env GOMODCACHE)\github.com\egoist\mygo@v0.11.1"
git diff --no-index --name-status -- $up third_party/mygo
```

当前结果：**5 个文件被改，20 个文件是新增**（`2348 insertions(+), 7 deletions(-)`）。
`go.mod` 里那句「上游代码一行未改」在过去某次改动后已经不成立，已改掉。

分组如下。每组都给了「为什么」和「升级时怎么办」，原因取自代码自己的注释，
不是事后推断。

---

## A 组：把引擎契约导出（4 新增 + 1 修改）

| 文件 | 干什么 |
|---|---|
| `media/media.go` | 类型别名重导出 `internal/media` 的 `Engine`/`Picture`/`State` |
| `scene/scene.go` | 类型别名重导出 `internal/scene` 的 `Surface`/`Plane`/`SurfaceFormat`/`YUVMatrix` |
| `internal/scene/surface_id.go` | `NextSurfaceID()`：全进程唯一的 `Surface.NativeID` 发号器 |
| `ui/engine_export.go` | `(*ui.VideoPlayer).Engine() media.Engine` |

为什么：`ui.NewEngineVideoPlayer(e media.Engine)` 是导出的，但 `media` 在
`internal/` 下，应用写不出参数类型。别名指向同一个类型对象，所以不需要动
`internal/` 的实现（`media/media.go:1-7`）。

`surface_id.go` 的原因更硬：渲染器按 `NativeID` 缓存已打开的纹理，而两个生产者
（`plugins/video` 的 mpv、`ui/video` 的 Media Foundation）各自从 1 数会撞号，
撞号就是整墙同一画面（`internal/scene/surface_id.go:5-9`，`ui/video/mf_windows.go`
因此从本地计数器改成 `scene.NextSurfaceID()`）。

升级时：上游若把 `internal/media`、`internal/scene` 变成可命名的公开类型，删掉
`media/`、`scene/`，把应用与 `engine_export.go` 的 import 换回上游路径；否则保留。
（v0.11.1 查过：两处仍然是 `internal/`，保留。）

## B 组：把 GPU 画的那一帧读回来（2 新增 + 2 修改）

| 文件 | 改了什么 |
|---|---|
| `ui/record.go`（新增） | `PresentedFrame`、包级 `FrameSink` / `FrameErrorSink`、`windowHost.framed` |
| `internal/gpu/d3d11/capture.go`（新增） | `Renderer.SetFrameSink`、`SetCaptureErrorSink`、`captureFrame`、丢帧计数 |
| `internal/gpu/d3d11/d3d11.go`（改） | `Renderer` 加 `sink`/`captureErrs`/`captureLog`；`drawFrame` 在 Present 前调 `captureFrame()`，并且**有 sink 时不再只画脏区**（`known = known && r.held && r.sink == nil`） |
| `ui/window.go`（改） | `windowHost.frames` 计数；`makeGPU` 里在首帧前把 sink 交给渲染器 |

为什么：要在**真构建**上录/截「用户看到的那一帧」，只能从交换链后备缓冲读。
`ui.Window.CapturePage` 画的是内存里的最后一帧（raster），不是 GPU 画的
（`ui/record.go` 的类型注释说清了这两者的区别）。没有 sink 的窗口只多一次指针判断。

升级时：这套 API 是新增的，不会与上游冲突；但 `drawFrame` 里那条
`r.sink == nil` 必须还在——它保证「要读整帧时别只画脏区」，否则读回的帧四周是旧画面。

## C 组：mpv 播放引擎（14 个新增文件）

`plugins/video/`：上游没有的 optional content engine。用 purego 加载
`libmpv-2.dll`（`plugins/video/player.go:1-3`），软件渲染拿 **NV12** 帧
（`engine.go:15-22` 解释了为什么不是 RGBA：1080p 每帧 3MB vs 8.3MB），另有
D3D11 共享纹理零拷贝路径和给截图/CPU 光栅器用的 `ReadBack`（两处都标了
「ALIVE 本地补丁」，见 `engine.go:26-38`、`plugins/video/d3d11_windows.go`）。

`plugins/internal/contentlib/`：只被 `plugins/video` 用的库加载器，负责
「显式路径 → 可执行文件旁边 → 打包的 Resources」的顺序找人要的 DLL
（`contentlib/library.go:13-25`）。

升级时：这 14 个文件是本地新增，冲突面在 `ui.NewEngineVideoPlayer` 的签名和
`media.Engine` 接口；签名一变它们会一起编译失败，这就是最好的提醒。

**2026-12-04 补一条 demuxer 缓存上限**：`plugins/video` 的 `Options.CacheBytes`
与 `internal/playback` 的 `Options.CacheBytes` 透传到 `engine.go` 的 `newNative`，
把 `demuxer-max-bytes` 钉在调用方给的值（直播设 32MiB）。原因是实测：mpv 默认
150MiB 前向缓存对每一路直播都会一路填满——单路播放页七分钟从 578MB 涨到 750MB。
墙那 1.9GB 峰值不是这个原因（非堆的 GPU 纹理/解码缓冲占大头），这项改动对墙
只是上限兜底。这是 ALIVE 本地补丁，升级时和 C 组其余补丁一起搬。

**已知欠账（本章记账，不是规范）**：`plugins/video/README.md:4,6` 指向的
docs/plugins/video.md 与 examples/content-native，两个文件都不存在。

`libmpv-2.dll` 为什么不在这个插件里：mpv 官方不发 Windows 二进制，第三方构建
（shinchiro）只发整个 `.7z`，而 `mygo-plugin.json` 只能吃一个文件 + sha256。所以
我们取包、验包、抽单文件（`tools/buildkit` 的 `fetch-mpv`），产物就是应用资源
`resources/libmpv-2.dll`；运行时只听 `App.Path(PathResources)`。写在这里是为了下一
个人不再一次走弯路（见 `third_party/mpv/README.md`）。

## D 组：安装器文案走 LangString（2 修改）

`cmd/mygo/languages.go`、`cmd/mygo/nsis.go`：安装器里「应用正在运行 / 仍未退出」
两句原本写死英文，声明了语言的安装包只有向导是中文、弹框还是英文。现在按应用声明
的语言取 `LangString`，没有的回落英文。

一个坑写在代码里：`nsisString` 会把 `$` 转义成 `$$`，所以这两句不能过它
（`cmd/mygo/nsis.go` 的注释）。

升级时：代码注释自己写了「升级 MyGo 时这处要一起搬回去」。

---

## 这一跳升级记一笔（v0.10.0 → v0.11.1）

上游从 v0.10.0 到 v0.11.1 动了 1048 个文件（`74249 insertions(+), 5614 deletions(-)`）。
做法是把本地这份当补丁：v0.10.0 的上游树做 base、本地树做一提交、v0.11.1 的上游树做第三提交，
三路合并。**只有 `ui/window.go` 冲突一处**——上游在 `makeGPU` 里加了 `h.tellOccluded()`，
本地在同一处塞 sink，两边都留，先 tellOccluded 再 `SetFrameSink`。
其余三个被改的上游文件（`cmd/mygo/nsis.go`、`internal/gpu/d3d11/d3d11.go`、
`ui/video/mf_windows.go`）是自动合上的，**没冲突不等于语义对，合并后要逐处核**。
`cmd/mygo/languages.go` 上游这次没动，本地补丁整段重放。

应用侧不需要 `go tool mygo migrate-ui -write`：它在 `internal/`、`cmd/` 下一条都不报。
但 v0.11 有三处行为变了要人看（`docs/ui/migration.md` 的 `## v0.11` 一节）：选中行不再靠
`row.Selected()` 上强调色（改 `row.Emphasized()`；本仓库不用）、`Element.Key` 写在读状态之后
会被 `ui.Tester` panic（本仓库一律 `c.Key` 先给）、`AutoFocus` 收 `ui.FocusOptions`
（本仓库按方法直接调用，编译不变）。

还有一处不报错、但会悄悄坏：v0.11 让 `App.Run` 一开头就把崩溃写给 `<PathLogs>/crash.log`
（`crash.go`）。我们的 `applog.Setup` 跑在 `Run` 之前，`debug.SetCrashOutput` 会被框架那份
盖掉，正式版的黑匣子就从 `crash-<run>.log` 变成一份跨运行追加、1 MB 到顶重来的流水账。
现在改成 `App.WhenReady(applog.InstallCrash)` 装（框架文档 `docs/app.md:315` 给的正规口子），
`support` 的日志包也把 `crash.log` 认成一类崩溃证据。

升级后 `third_party/mygo` 与 `@v0.11.1` 的差当时是 **5 个文件被改、20 个文件新增**
（`2336 insertions(+), 7 deletions(-)`），和对着 v0.10.0 时逐字相同——本地补丁原样搬了回来。
此后 2026-12-04 又补了 demuxer 缓存上限那一条（见 C 组），现为 2348 insertions(+)。

## v0.11 的变更逐条对照

一手材料：GitHub release notes `v0.11.0`（441 个提交）与 `v0.11.1`，加上
`docs/ui/migration.md` 的 `## v0.11`。下面每条都对着我们的代码核过，「结论」那一列是判据。

### 行为/破坏性变更

| 变更 | 落到我们哪 | 结论 |
|---|---|---|
| 未聚焦的 List/Table/Outline 把选中行画成灰（`Emphasized`/`KeepAccent` 配套） | 我们没有任何列表做选择：`ListState` 只设 `NearEnd`/`EndReached`/`FollowEnd`，全仓没有 `Selected`/`Selection`（[home.go:311](internal/ui/home.go)、[pages.go:198](internal/ui/pages.go)） | 不命中 |
| `Element.Key` 写在读状态之后会被日志报一次、`ui.Tester` 直接 panic | 全仓没有元素级 `.Key(`（只有 `c.Key(...)` 和 `ListState.Key`） | 不命中 |
| `Element.AutoFocus` 收 `ui.FocusOptions` | 都是按方法调用（[search_overlay.go:140](internal/ui/search_overlay.go)、[category_bar.go:313](internal/ui/category_bar.go)、[follows_page.go:390](internal/ui/follows_page.go)） | 编译不变 |
| 单行文本框独吞 Enter（改成 `Submitted` 报） | 三个输入框都在 `OnTextKey` 里自己吃 Enter（[search_overlay.go:141](internal/ui/search_overlay.go)、[category_bar.go:318](internal/ui/category_bar.go)、[follows_page.go:394](internal/ui/follows_page.go)）；`OnTextKey` 跑在输入框自己处理之前（`ui/input.go:1231-1233`） | 不命中 |
| 禁用元素/禁用菜单项显示 tooltip；空格按下→抬起才点击按钮 | 我们不用「套一层禁用元素给提示」的写法；[shell_keys.go:42](internal/ui/shell_keys.go) 的全局空格播放/暂停照旧（焦点在按钮上时 v0.10 也是按钮先吃） | 不命中 |
| 设 `ScrollState` 的 offset 会中断进行中的 `ScrollTo` | 没有 `ScrollTo` 调用（只在 [home.go:788](internal/ui/home.go) 注释里提过）；`danmuFilterScroll` 只存位置 | 不命中 |
| 同一元素的多次 `Drop`/`DragOver` 收全部类型 | 我们没有拖放 | 不命中 |
| `App.Run` 把打包版的崩溃写 `<PathLogs>/crash.log` | 命中：我们的 `applog.Setup` 在 `Run` 之前装 `crash-<run>.log`，会被它盖掉 | **已修**（见上一节） |
| 元素身份 stage 2/3：一个身份一个 node、overlay 按 opener 归属、退出副本按离开顺序堆叠、hover/focus 不再在浮层间乱跳 | 行为层，静态查不出；见下面的像素比对 | 已验证 |
| 页面不再 Ctrl+滚轮/Ctrl± 缩放（`PageOptions.ZoomControl` 默认关） | 全程原生 UI，没有 page | 不命中 |
| `Clipboard.ReadText` 改成 LF 换行 | 只用 `WriteText`（[diagnostics_panel.go:74](internal/ui/diagnostics_panel.go)、[:199](internal/ui/diagnostics_panel.go)） | 不命中 |
| `Page.Eval`、`CapturePage` 的行为收紧 | 都不用 | 不命中 |
| updater：只跟 HTTPS 重定向、更新包只解在 app 目录内、8GB 上限、版本号按数值比、读不动的状态文件保留、`SetHTTPClient` | 只调 `updater.CheckForUpdates`，feed 是 GitHub 的 HTTPS；版本 0.2.5 | 不命中，不改代码 |
| 安装器：装进「应用自己的文件夹」（用户选的目录里还有别的文件时）、卸载删掉那个文件夹、清 Run 项、旧文件按 POSIX 语义替换 | 用户看得见 | 下一版 `CHANGELOG.md` 的「安装」段要提一句 |
| `mygo build -version` / `-max-size` | 可选开关，没接 | 不命中 |
| i18n 的 `Q`/`q` 表示季度 | 不用 mygo 的日期格式 | 不命中 |
| `audio` 解码错误语义（坏文件返回 error 不再 panic/截断） | 播放走 mpv，不用 mygo `audio` | 不命中 |
| `ui/markdown` 的 `GFM`/`Default` 收 `ExtTagFilter`，脚本类标签被转义 | 不用 `ui/markdown` | 不命中 |
| `ui/editor`、`ui/richtext`、`ui/command`、`ui.Table` 虚拟列、`SplitGap/limits`、`AlertDialogWith`、`RoleForm`… | 全部不用 | 不命中 |
| 可变字体在 Windows 画中间字重；一个字体只留一份；文本重排 | 主题用系统字体，字重 400/600 之类 | 见像素比对 |
| D3D11 与 DirectComposition 共用设备、空闲纹理回收 | 框架内部；本地 capture 补丁仍读 Present 前的后备缓冲 | 见像素比对 |
| 单实例第二条消息等到 ready；恢复窗口夹进工作区 | 我们用 `RequestSingleInstanceLock`（[main.go:129](main.go)）与 `StateKey: "main"` | 改善，不改代码 |
| `SetBadgeCount`（任务栏）/`SetThumbBar`/`Position`/`ConsumeActivationClick`/`SetAspectRatio`/`WasOpenedAtLogin`/`Tabs.SetTitle`/trash/Documents/`FileWatch.Poll` | 都没用 | 不命中 |

### 像素比对（行为层那两条的判据）

同一份 mock 数据（`-tags "e2e mock"`、`ALIVE_MOCK=danmu`），在 `06232df`（v0.10.0）的
worktree 与当前树上各起一次真窗口，用 automation 截同一组页面逐像素比（阈值 6/255）：

| 页面 | 差异像素 | 位置 |
|---|---|---|
| 首页网格 | 0.051% | 全在 `x[995..1144] y[20..76]`，顶栏时钟 |
| 播放页 | 0.048% | 同上 |
| 弹幕设置浮层（区域） | 0 | — |
| 顶栏左段（不含时钟） | 0 | — |
| 播放控制条 | 0.27% | 音量滑块附近的 hover 态 |

截图在 `.tmp/e2e/old-*.png` 与 `up-*.png`（不入库，重跑一遍就有）。

一处**非视觉**的差异要记：新构建的无障碍树节点少得多——old 里「关闭窗口」是 `@e243`，
新构建是 `@e15`（v0.11 一个身份一个 node，退出副本不再挂在树上）。靠 ref 的 e2e 脚本
必须每次 snapshot 现取 ref（我们的 `make e2e` 就是这么写的），不要硬编码。

## 上游自己的债（不是我们的，别顺手改）

- `go tool mygo migrate-ui .` 会在 `third_party/mygo` 里列出 14 个文件
  （`examples/` 3、`internal/e2e` 2、`ui/editor` 8、`website` 1）和 7 条 review 提示
  （`plugins/glass` 1、`plugins/sfsymbols` 1、`ui/editor/blocks.go` 1、`ui/editor/parts.go` 4）。
  这是 v0.11.1 自带的形态，固定基线；它变了说明 pin 变了。
- `docs/plugins/` 只有 13 个页面，但 `plugins/` 里有 25 个插件包；`media`、`scene`
  两个公开包没有任何文档；`ui.NativeView` 没有 `docs/ui/` 页面。
  这些都记在上游账上，我们不补——补了下次升级就被覆盖。

## 核对

`make agents-check` 会验这一页引用的每个路径存在、每处行号在文件范围内。

技能（`.agents/skills/`）是跟着 CLI 版本走的文件，升级后要 `go tool mygo install-skills .`：
上游会顺手改技能正文，v0.11.1 就把 `mygo-native-modules` 里「`native.View` 只有 Swift 的
`NSView`」改成「Swift 的 `NSView`/`UIView` 或 Kotlin 的 `android.view.View`」。这一步漏了
没有任何报错，所以由 `make skills-check` 盯着——它让 CLI 自己写一份到临时目录，再逐字节比。


