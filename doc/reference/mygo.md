# 本地这份 MyGo 与上游的差

`third_party/mygo` 不是 `github.com/egoist/mygo@v1.0.0-beta.20` 的原样副本，是一份**本地分支**，装了上游没有的能力。升级 MyGo 前先读这一页。

差了几个文件、分别是哪些，不写在这里：跑 `make fork-diff` 现算（它按 `go.mod` 钉住的版本去模块缓存里跟 `third_party/mygo` 比）。手抄的数字没有一次活到下一次补丁。

## A 组：把引擎契约导出（上游 beta.15 已公开，本地两包已删）

v1.0.0-beta.15 把播放引擎的类型搬到公开包：`ui.VideoEngine`、`ui.VideoPicture`、`ui.VideoState`，一帧由 `ui/video` 的 `PictureNV12` / `PictureBGRA` / `PictureD3D11` 构造，`internal/media` 只剩 `mediatest`。所以本地原来那两个重导出包 media/、scene/ 已经删掉，应用与 `ui/engine_export.go` 都直接用 `ui.VideoEngine`。

`ui.VideoPlayer.Engine()`（`ui/engine_export.go`）仍然是本地的：应用自己给的引擎要能取回来，才能在留着声音的同时关掉视频轨。1.0 起播放器把引擎存在 `p.eng` 上，返回类型随上游改成 `ui.VideoEngine`。

**发号器仍是上游的。** 0.11 时代本地在 `internal/scene` 里加过 `NextSurfaceID()`；1.0 上游给了 `scene.NextNativeID()`（`internal/scene/surface.go:10`），本地那份已删。`internal/scene` 还留在 `internal/` 下，只有模块内（`plugins/video`）能 import。

## B 组：把 GPU 画的那一帧读回来

要在**真构建**上录/截「用户看到的那一帧」，只能从交换链后备缓冲读。`ui.Window.CapturePage` 画的是内存里的最后一帧（raster），不是 GPU 画的。本地给渲染器加了帧 sink：`ui/record.go` 与 `internal/gpu/d3d11/capture.go` 是新增，`d3d11.go` 与 `ui/window.go` 各改一处（`windowHost` 加 `frames`，`makeGPU` 里接 `SetFrameSink` / `SetCaptureErrorSink`）。

升级时：这套 API 是新增的，不会与上游冲突；但 `drawFrame` 里那条 `r.sink == nil` 必须还在（`internal/gpu/d3d11/d3d11.go`）——它保证「要读整帧时别只画脏区」，否则读回的帧四周是旧画面。

## C 组：mpv 播放引擎

`plugins/video/`：上游没有的 optional content engine。用 purego 加载 `libmpv-2.dll`，软件渲染拿 bgr0 帧（RGBA 每帧要大一倍多，注释里算了），另有 D3D11 共享纹理零拷贝路径和给截图/CPU 光栅器用的 `ReadBack`。`plugins/internal/contentlib/` 是它专用的库加载器，按「显式路径 → 可执行文件旁边 → 打包的 Resources」的顺序找人要的 DLL。

**1.0 的接口适配在应用侧**：`internal/playback/engine.go` 实现 `ui.VideoEngine`。GPU 帧用 video.ShareTexture(handle) 缓存一枚 ui/video.SharedTexture、交给 ui/video 的 PictureD3D11——同一个句柄必须复用同一枚，纹理 id 才跨帧稳定，渲染器才只打开一次；换尺寸换了句柄才换新的。软件帧用 ui/video 的 PictureBGRA，并把 bgr0 第四个字节（mpv 文档说它是 uninitialized garbage）一律写成 255：1.0 的 BGRA 帧按预乘 alpha 上屏，上屏着色器不看 alpha，但 CPU 光栅器（截图、Tester）看。

demuxer 缓存上限：`Options.CacheBytes` 透传到 `engine.go` 的 `newNative`，把 `demuxer-max-bytes` 钉在调用方给的值（直播设 32MiB）。mpv 默认 150MiB 前向缓存对每一路直播都会一路填满，单路播放页的内存会持续上涨——这条是上限兜底，不是墙那侧的主要开销（墙的大头是非堆的 GPU 纹理与解码缓冲）。

`libmpv-2.dll` 为什么不在这个插件里：mpv 官方不发 Windows 二进制，第三方构建（shinchiro）只发整个 `.7z`，而 `mygo-plugin.json` 只能吃一个文件 + sha256。所以我们取包、验包、抽单文件（`tools/buildkit` 的 `fetch-mpv`），产物是应用资源 `resources/libmpv-2.dll`；运行时只听 `App.Path(PathResources)`。

零拷贝 device 每路一只（`d3d11_windows.go` 的 `newDecoderDevice`，不要改回共用）：所有 `gpuTarget` 共用一只 D3D11 device 能省约 350MB 工作集（#97 实测 12 格墙 8 路在播），但共用的 immediate context 上，躲到播放页背后的墙格做 d3d11va 解码时会把播放页那一路的渲染拖住：真流 6 格墙实测播放页帧间隔 p95 从 18ms 拉到 31–42ms，15 秒 45 个 >33ms 空档。改回每路一只 device、其余不变：同一场景 p95 18.2ms、0 个 >33ms。两条路都试过暂停墙格或运行时切软解——前者让播放位置永久落后直播，后者切回硬解要等关键帧、画面顿住并触发缓冲，都不能用。

视频文档在 `third_party/mygo/docs/ui/video.md`，示例在 `third_party/mygo/examples/video/`。

## D 组：安装器文案走 LangString（上游 beta.16 已做，补丁已删）

安装器里「应用正在运行 / 仍未退出」两句原本写死英文，声明了语言的安装包只有向导是中文、弹框还是英文。本地先按应用声明的语言把它们做成 `LangString`。v1.0.0-beta.16 上游自己做了这件事：`nsisLanguageMacros` 收 `appName`，逐语言取 `InstallerAppRunning` / `InstallerAppStillRunning` 两句 `LangString`，`cmd/mygo/nsis.go` 的提示改用 `$(MYGO_APP_RUNNING)` / `$(MYGO_APP_STILL_RUNNING)`，上游的 `languages_test.go` / `nsis_test.go` 覆盖。本地补丁（`installerTexts` / `installerText` / 手写 `$(MYGO_APP_STUCK)`）整段删掉，两个文件取上游。原坑仍在：`nsisString` 会把 `$` 转义成 `$$`，上游的 `nsisMessage` 出口没有过它。

## E 组：VideoPlayer 的 tick 定时器泄漏（卡死）

`ui/video.go` 的 `VideoPlayer.tick()` 原来只把 `p.timer = nil`，不取消已经挂上的定时器。
引擎唤醒（`setWake`）会把 `p.tick` 直接 post 到主线程，这时如果还有一个 16ms 定时器在引擎的
`timers` 里，它会被丢掉引用但继续留在队列里；每次唤醒都多挂一个。墙上多路真实取流跑一会儿
后，主线程一直在 `runTimers` 里循环处理越来越多的 16ms tick，窗口变「未响应」。
本地改成 tick 开头先 `p.cancelTick()`（从定时器回调进来时该定时器已由 `runTimers` 摘掉，
取消是空操作；从引擎唤醒进来时会真正停掉挂着的那个）。v1.0.0-beta.18 的上游仍然没修（`tick` 开头仍只 `p.timer = nil`），保留。

## F 组：隐藏页里的 tight 布局盒（上游已修，补丁已删）

Router 留在后台的页面是 `Hidden` 的。`layoutTight` 遇到 `underHidden(id)` 的 tight box 直接
`continue`，末尾却把这一轮 `tightDirty` 整段丢掉——页面重新显示时，这个盒子的新内容没有
再排过，尺寸停在旧值或 0。墙上从播放页返回后底栏高度不对、内容不布局，就是这条。

v1.0.0-beta.14 起上游的修法在 `ui/layout_flex.go`：`layoutTight` 的 `underHidden` 分支改调
`markToHidden(id)`，把 id 到隐藏祖先一路标成 `dirtyLayout<<16`（并记 `dirtyKid`），显示时沿
正常的脏标记重排。本地原先在 `ui/engine.go` / `ui/boundary.go` 加的 `hiddenTight` / `showTight`
已删，上游这几个文件保持原样。回归测试 `ui/hidden_tight_test.go` 的
`TestShowWhileHiddenLaysOutOnShow` 保留，对着上游的修法通过。

## G 组：隐藏页里的弹窗不抢信号

Router 留在后台的页面仍然建着，它的 Popover 与显示中的页面盯的是同一枚应用信号：锚点已经
隐藏的弹窗若照常打开，会找不见锚点，顺手把显示中的页面刚设上的开关关掉（搜索框关不住就是
这条）。

本地在 `ui/overlay.go` 的 `popoverBase` 里记下锚点的 id 与 generation，开窗条件加上
「锚点还活着（`alive`）且显示着（`anchorShown`）」。回归测试
`ui/popover_hidden_page_test.go` 覆盖「切走再回来，隐藏页的弹窗不关显示页的开关」。
v1.0.0-beta.18 的上游仍然没有这条（`popoverBase` 开窗仍只看 `open.Get() || held()`，不等锚点可见），保留。

## H 组：动效量宽按帧时间

`ui/transition.go` 里量宽/摆位的 `e.clock()` 换成 `e.time()`（帧时间，见 `ui/frameclock.go`）。
显示按帧节奏给时间时，`e.now` 可以落在主机钟后面；`sized` 用 `e.now`（布局量出的宽），
`arranged` 的盒子却若用主机钟推进轨道，一帧里右对齐的横向子项会把右缘顶出去几个像素，下一帧
再弹回来。回归测试 `ui/transition_clock_test.go` 的 `TestWidthTransitionUsesFrameTime` 把
`host.clock` 和 `e.now` 错开 20ms 盯住这条。v1.0.0-beta.18 的 `ui/transition.go` 里那几处仍用 `e.clock()`，保留。

## I 组：netimage 按请求顺序取图

`ui/netimage` 上游的等待队列是后进先出：`startLocked` 每次取 `queue` 的最后一个，注释把它解释成“what's on screen now”。列表一次从顶部往下建一整批卡片时，最后请求的是最底下的 overscan 行，于是封面从下往上加载。浏览器处理同级图片是按发现顺序取的，列表的发现顺序就是从上到下。

本地把普通取图队列改成先进先出，预取单独排队，最多占 `preloadWorkers` 个 worker；已经离开视口的请求在轮到时直接丢弃，不再等固定宽限期。回归测试是 `ui/netimage/netimage_test.go` 的 `TestImageListFirstAskedFirst` 和 `TestFirstAskedFirst`。

升级时：如果上游把 netimage 改成优先级队列或按可见性调度，先对照它的语义；只要不是“先请求的先取、预取让路”，这组补丁继续保留。v1.0.0-beta.18 的上游仍是后进先出，保留。

## 上游 v1.0.0-beta.19 → v1.0.0-beta.20 的变化

这一版对本仓库用到的面：

- **`ui/markdown` 的 `Options.LoadImage` / `FileImages` 改签名**（Breaking，#4983、#4975）：收 `context.Context`，每份 `Options` 最多 6 个并发加载、128 MiB LRU 缓存、`ClearImages` 清缓存。ALIVE 没用 markdown（取图走 `internal/images` 的 `netimage`），编译不受影响。
- **默认 `netimage` 客户端加 SSRF 防护**（#4996）：没 `SetClient` 时只放行公网地址的 http/https 并挡内网跳转。ALIVE 的 `internal/images` 自己设了客户端，走的是自定义客户端那条路（只校验 scheme），行为不变。新的 `ui/netimage/client.go` 与本地 I 组的 FIFO/preload 队列合并后共存。
- **URL 出口校验**（#4981）：`ui.Link` / `Context.OpenURL` / `OpenExternal` 只放行已知 scheme（新增 `internal/surface/url.go`）。ALIVE 不用这几个面。
- **Windows IME**（#4969、#5038、#5050）：按键移动焦点后第一个字符等 IME 打开；推迟重放的按键挡掉排队的 `WM_CHAR`；IME 处理按键时挡重入的 `WM_CHAR`。聊天输入受益。
- **D3D11 等首帧的 `GetData` 去掉 `DONOTFLUSH`**（#5072）：有些驱动会一直回 S_FALSE 到截止时间。与 B 组同在 `internal/gpu/d3d11/d3d11.go`，合并后在。
- **剪贴板读格式改 `TYMED_HGLOBAL`**（#4946）：别的程序写的剪贴板内容读得到。
- **有损 WebP 按正确颜色解码**（#4934）：封面图走 WebP 的话受益。
- **布局与列表**：fast 布局路径刷新缓存的 node/style/ext 切片（#5037）；列表行移动节点后重排（#5030）；`RowHeight` 新建行守当前值（#4988）；`AspectRatio` 与 `Image` 的宽也吃高度约束（#3408）；叠加层里不可滚动的装饰放滚动过去（#4959）；被按下的元素在按下期间缩小时按边缘也算点中（#5051）；滑走页面上的移动图形留在自己图层（#5088）。墙与列表受益。
- **测试器**：`Tester.Menu` / `ChooseMenuItem` / `CloseMenu` 能驱动画出来的菜单（#5063）；`Tester.Click` 区分被滚走与被裁掉的元素（#5062）。
- **安装器**（#5031、#5036）：Windows 安装器会退出托盘里的应用、有提权实例在跑时停下。ALIVE 没有托盘，行为不变。
- 其余是终端、编辑器 LSP、语法高亮、移动端/浏览器、macOS/Linux、音频、包格式等本仓库不用的面。

升级后 `make check` 全绿（build / vet / lint / test / 打包，装出来的包打 `MyGo!!!!! v1.0.0-beta.20 build`）。

## 上游 v1.0.0-beta.18 → v1.0.0-beta.19 的变化

这一版对本仓库用到的面：

- **Windows 一律走 `IDXGISwapChain1::Present1`**（#4880）：`internal/gpu/d3d11` 去掉 `scPresent`，`presentCall` 连整帧也走 `Present1`（空的 `fullPresentParams`），交换链不再在 Present / Present1 之间来回切（GamePP、RTSS 这类同时钩两个会打架）。B 组只读后备缓冲、`r.sink == nil` 那条不受影响。
- **隐藏窗口回收 GPU 渲染器**（#4914，#4132）：`ui/window.go` 的 `windowHost` 加 `hidden` / `hiddenRelease`，窗口隐藏满 `hiddenIdle`（30s）后放掉渲染器与共用的 D3D11/Vulkan 设备，显示时于 `makeGPU` 重造一个。B 组的 sink 在每次 `makeGPU` 里重新接上，隐藏期间无帧可读、放出渲染器不影响录制。
- **`ui.FindBar` 返回 `*FindBarElement`、`ui.TimeInput` 返回 `*TimeInputElement`**（Breaking，#4872、#4878）：ALIVE 没用这两个面，编译不受影响。
- **`Updater.JudgeStart`**（#4882）：`App.Run` 前校验启动、回滚坏更新。ALIVE 的 `mygo.json` 有 `updates`，但没接这个钩子，行为不变。
- **Windows 无障碍与输入**：DirectWrite `usesIntegerPPEM` / `cellShifts` 并发安全（#4887）；UIA 暴露表格单元与名字（#4870）、角色词按语言本地化（#4890）、校验键盘焦点（#4920）；任务对话框不可用时 fail closed（#4902）；透明窗口里嵌入的 webview 随尺寸增长（#4911）；DirectManipulation 改由 `WM_TIMER` 驱动（#4889）。
- **布局/渲染修错**：`GridView` 部分行的格子列宽相等（#4893）；`revealRect` 穿过虚拟容器到外层滚动视图，聚焦的 `List` 行滚进视野（#4918）；摆位移动跨像素时对齐整像素（#4840）。墙与列表受益。
- 其余是终端、编辑器 LSP、markdown 数学、macOS/iOS Video 等本仓库不用的面。

升级后 `make check` 全绿（build / vet / lint / test / 打包，装出来的包打 `MyGo!!!!! v1.0.0-beta.19 build`）。

## 上游 v1.0.0-beta.16 → v1.0.0-beta.18 的变化

两版一起升（beta.17、beta.18）。这一版对本仓库用到的面：

- **Element.DragAxis 变参**（Breaking，#4656，`...style.Axis`，另加 `DragWhere`）：ALIVE 没用，编译不受影响。
- **主题多一对菜单高亮色**（#4251）：`Theme.MenuHighlight` / `MenuHighlightText`，菜单、下拉与组合框的悬停高亮改读这一对，不再借用 Accent。
- **对话框在窄窗口里收在窗口内**（#4618）：面板最小宽随主题 Spacing，窗口太窄时取更小值。这是 `ui/overlay.go` 的上游改动，与本仓库 G 组的弹窗补丁同文件，三路合并自动合上。
- **节点冷字段按需分配**（#4709，`ui/transition.go` 等）：`ext[id]` 的 motion / scroll / access 收进 `more` 子结构，`ext[id].motion` 变 `ext[id].more.motion`。H 组补丁的 `e.time()` 落点照旧，合并后逐处核。
- **指针拖动**（#4328）、**右键菜单后不再弹提示**（#4554）、**触控打开菜单与下拉**（#4581）、**组合框/输入框的撤销重做触发 OnChange**（#4635）、**按钮消失时失焦**（#4636）、**OnFocus/OnHover/OnPress/OnPointerMove 链式而非覆盖**（#4677）、**单行输入框拖选到边缘自动滚动**（#4679）、**Sidebar 键盘导航**（#4683）、**虚拟列表选中边缘滚动与行高变化**（#4736、#4746、#4752）等修错。
- **文字**：Windows 模拟粗体均匀加粗（#4603）、组合符去除 DirectWrite 点圈（#4674）、段落方向按 Unicode bidi 类判定（#4673）、字体变化后重新排版（#4347）、OpenType 替换落到 .notdef 时去掉特性重试（#4606）。
- **视频与播放器**：Windows Media Foundation 引擎构造与释放的 COM 初始化配平（#4572）；`ui/video` 的 E 组 tick 泄漏上游仍未修。
- **更新器**：重启前连续安装两次更新不再丢版本（#4543）。
- **性能**：`DecodeBitmapScaled` 逐行缩放（#4555）、reactive 节点池与链接池（#4707、#4745）、列表与虚拟列表对账走 LIS（#4711）、小面积重绘时回收未用样式与字形图集（#4613）。
- **l10n**：pt-PT 语言包；`docs/ui/migration.md` 的 `Silent changes` 无新增。
- 其余大多是 darwin/macOS、iOS/Android、Linux、浏览器、终端、编辑器等本仓库不用的面；`internal/gpu/d3d11` 只改了测试。

升级后 `make check` 全绿（build / vet / lint / test / 打包，装出来的包打 `MyGo!!!!! v1.0.0-beta.18 build`）。

## 上游 v1.0.0-beta.15 → v1.0.0-beta.16 的变化

这一版对本仓库用到的面：

- **安装器提示本地化，上游自己做了**（#4475、#4469）：`nsisLanguageMacros` 收 `appName`，逐语言取 `installerAppRunning` / `installerAppStillRunning` 两句 `LangString`，`cmd/mygo/nsis.go` 用 `$(MYGO_APP_RUNNING)` / `$(MYGO_APP_STILL_RUNNING)`。这就是 D 组，本地补丁删掉、`languages.go` 与 `nsis.go` 取上游。
- **`ui/video` 在 Windows 上对 H.264 10 位 / 4:2:2 快速失败**（#4359，新增 `ui/video/h264_profile.go`）。
- **D3D11 直接上传 BGRA 视频平面**（#3740，新增 `internal/gpu/d3d11/video_bgra.go`）：与 B 组的帧 sink 不冲突，`r.sink == nil` 那条仍在，`internal/gpu/d3d11` 测试通过。
- **导出签名收紧**（Breaking）：`NumberInput` / `DecimalInput` 返回 `*NumberInputElement`，`SplitElement.Label` 返回 `*SplitElement`。ALIVE 没用到，编译不受影响。
- **主线程外读写信号会报警**（#4496）：`docs/ui/migration.md` 的 `Silent changes` 只加了这一条。

升级后 `make check` 全绿（build / vet / lint / test / 打包，装出来的包打 `MyGo!!!!! v1.0.0-beta.16 build`）。

## 上游 v1.0.0-beta.14 → v1.0.0-beta.15 的变化

这一版对本仓库用到的面：

- **播放引擎契约公开**：`ui.NewEngineVideoPlayer` 收 `ui.VideoEngine`，`internal/media` 只剩 `mediatest`。本地按 A 组删掉 media/、scene/；应用 `internal/playback/engine.go` 与 `internal/ui/watch_test.go` 换到 `ui.VideoEngine` / `ui.VideoPicture` / `ui.VideoState`。
- **`mygo_updates` 构建标签**：updater 的 HTTP 与「更新后首次启动」判断只在带该标签的构建里链接，好让不用更新的应用不联 `net/http`。`mygo build` 按配置里的 `updates` 段自动加；`go build ./...` 与测试不带，仍然编译。ALIVE 的 `mygo.json` 有 `updates`，打包走 `mygo build`，不受影响。
- **自定义协议移到 `protocol` 包、`updater.SetHTTPClient` 移到 `plugins/updater`**：ALIVE 都没用。
- **`Element.Access` / `Tester.Access` 删除**，换成 `AccessText` / `AccessChildren`：ALIVE 只用 `Tester.AccessNamed` / `AccessByRole` / `AccessAll`，没有命中。
- **`ui/markdown` 的 `Options.OnLink` 改签名、`TreeElement` 链式返回、`NumberInput` 收 options**：ALIVE 没用这些面。
- **netimage 修了 max-age 溢出与 prune 竞态**（`tmp-` 前缀与 `activeTmp`、`no-store` 解析）：与本地的 FIFO 补丁在 `cache` 结构体上冲突一处，两边字段都留。

## 上游 v1.0.0-beta.13 → v1.0.0-beta.14 的变化

这一版对本仓库用到的面，主要是新增能力与几处语义收紧；没有删除 ALIVE 用到的导出接口
（升级后 `go build ./...`、`go vet ./...`、`go test -tags mock ./...` 全绿）。

- **现代 Go 惯用法成了上游硬规矩**：上游 `AGENTS.md` 新增
  `go fix -slicesbackward=false -stditerators=false ./...`，CI 对 `go fix -diff` 打出的
  任何补丁判红。ALIVE 照做（`make fix-check`）：整型 `for ... := range n`、
  `strings.SplitSeq`、`slices.Contains`、`min`/`max`、`sync.WaitGroup.Go` 等。
- **Tester 的钟只由帧推进**：除 `Advance` 外，只有 `Frame`（以及每个输入步末尾的那一帧，
  +16ms）推进 `ui.Tester` 的钟，不再用墙钟。测试里等时间改成按帧/按计数。
- **Router**：新增 `BeforeNavigate`、`Route.PreventPop`、`Route.Active` / `Route.Location` /
  `Route.KeepAlive`、单页的 `Route.Transition` / `Route.Animation`、`Router.Reset`、
  `MaxKeepAlive`，以及浏览器用的 `HistoryMode` / `BasePath`。`ReplaceForward` 与 `Reset`
  的滑动语义也调了。ALIVE 关掉页面过渡、自己管表面切换，升级后与旧行为一致。
- **元素与状态**：新增 `ReparentTo` / `ReparentBefore`（搬节点保状态与绑定）、
  `ui.NewAsyncSource`（应用自己驱动的异步）、`ui.AfterFrame`、`AlwaysBounce`、样式
  `HitSlop` 一组的命中边沿、泛型 Sidebar、Combobox 内联项，以及 `FocusInOverlay` 等上下文
  查询。
- **视频与 GPU**：`VideoPlayer.NativePlayer()` 交出系统播放器对象；`ReaderOptions{Software: true}`
  走 CPU 解码（Windows/Linux）；Direct3D 首帧等 GPU 画完再 present（`awaitFirst`）、
  空闲回收改成 `TrimIdle`（连同原生视频纹理）；Metal 每帧退未用纹理。
- **窗口**：Windows 首帧/DWM 解除 cloaking 的次序调整，隐藏窗口的首帧先画好再显示；
  Windows 10 无标题可缩放窗口把左右下边框交给客户区（`sideBorders`）、无边框窗口扩
  1px 投阴影（`SetHasShadow`）；Linux 帧池与主题色覆盖；macOS 鼠标事件顺序（`mouse_order.go`）。
- **应用、更新与国际化**：`CloseEvent.Quitting` 在退出时为真；
  `mygo.CompareUpdateVersions` 供应用自己的更新界面比版本；updater 增静默安装失败重试、
  `LocalizedStrings`，`SetAutomaticDownloads` 会重排定时器；语言包可在运行时
  `Catalog.Add`/`Set`/`Remove` 并即时刷新；`Secrets` 增选项与 `Prompt`；Android 分享文本走
  `App.OnOpenShare`；Shell 启动选项与托盘文件拖放。

## 升级怎么做

把本地这份当补丁：旧版上游树做 base、本地树做提交、新版上游树做第三个提交，三路合并。v0.11.1 → v1.0.0-beta.13 那次（`chore/mygo-1.0`）有三处冲突：`internal/gpu/d3d11/d3d11.go`（本地塞 sink 字段，上游在同一结构体里加了 `built`，两边都留）、`ui/video/mf_windows.go`（发号器改名，取上游的）、`ui/window.go`（上游整个重写了这个文件，取上游的，再把 sink 接回去）。其余被改的上游文件自动合上——**没冲突不等于语义对，合并后要逐处核**。

1.0 是 UI 引擎换代，`docs/ui/migration.md` 里两节必读：`## Silent changes`（编译能过但语义变了）与 `## What 1.0 leaves out`（这些 API 没有了）。本仓库踩到的具体几处：

- `plugins/updater/native` 并进了 `plugins/updater`，`native.Plugin` → `updater.Plugin`（`main.go` 已改）。
- `ui.Recorder` 的帧与 `Window.CapturePage` 的帧仍然都不是 GPU 那一帧，B 组的理由不变。
- 本地那个发号文件已删，改用上游的 `scene.NextNativeID()`，见 A 组。
- `App.Run` 仍然会写崩溃日志，`applog.InstallCrash` 仍挂在 `App.WhenReady` 上，不用改。

升级后 `go tool mygo migrate-ui` 一定要跑（先不带 `-write` 看清单）：1.0 的 migrator 认得 `internal/`、`cmd/`，0.11 那年它在这些目录下一条都不报。它留下的 TODO 逐条要人判断，不是自动能改完。

v1.0.0-beta.13 → beta.14 那次三路合并只有 `ui/layout_flex.go` 一处冲突（上游刚用
`markToHidden` 修了 F 组，本地还在 `underHidden` 分支存 `hiddenTight`），取上游、删 F 组补丁、
跑 `TestShowWhileHiddenLaysOutOnShow` 通过。其余被改的上游文件自动合上，合并后逐处核：
B、C、D、E、G、H、I 上游都还没做，全部保留；A 的两处仍是 `internal/`，media/、scene/ 保留。

v1.0.0-beta.14 → beta.15 那次三路合并只有 `ui/netimage/netimage.go` 一处冲突（本地的
FIFO/preload 队列与上游的 `tmpSeq`/`activeTmp` 在同一个 `cache` 结构体里），两边字段都留。
其余被改的上游文件自动合上，合并后逐处核：B、C、D、E、G、H、I 上游都还没做，全部保留；
A 组因为上游公开了引擎契约，本地 media/、scene/ 删除、`ui/engine_export.go` 改用
`ui.VideoEngine`；应用侧 `internal/playback/engine.go` 与 `internal/ui/watch_test.go` 同步换类型。

v1.0.0-beta.15 → beta.16 那次三路合并两处冲突，都在安装器：`cmd/mygo/languages.go` 与
`cmd/mygo/nsis.go`——上游把 D 组原样做了，两个文件取上游、本地补丁整段删。其余被改的上游
文件自动合上；`internal/gpu/d3d11/d3d11.go`、`ui/overlay.go`、`ui/transition.go`、
`ui/window.go` 四处本地补丁无冲突落地，合并后逐处核：B、C、E、G、H、I 上游 beta.16 都还没做，
保留（`internal/gpu/d3d11`、`ui`、`ui/netimage`、`plugins/video` 测试全过）；A 组不变。
`go tool mygo migrate-ui` 报 “nothing to migrate”。

v1.0.0-beta.16 → beta.18 那次三路合并三处重叠文件：`ui/overlay.go`、`ui/transition.go`、
`ui/window.go`，三处都无冲突自动合上（`git merge-file` 退出码 0），合并后逐处核：G、H、B
三组补丁仍在，上游新改的对话框窄窗收边与 `more` 子结构都在。其余上游改动文件直接取
beta.18；本地新增的 20 个文件上游没碰同名路径。逐组核：A 不动（`ui/engine_export.go`）；
B 的 `r.sink == nil` 仍在（`internal/gpu/d3d11/d3d11.go` 上游未改）；C 上游没有 `plugins/video`；
E、G、H、I 上游仍未做，保留。`go mod tidy` 更新了 go.sum（4 行）；`go tool mygo migrate-ui`
报 “nothing to migrate”；`make skills-check` 通过（技能文件与 beta.18 的 CLI 逐字节一致）。
`make check` 全绿（build / vet / lint / test / 打包，装出来的包打 `MyGo!!!!! v1.0.0-beta.18 build`）。

v1.0.0-beta.18 → beta.19 那次三路合并两处重叠文件：`internal/gpu/d3d11/d3d11.go` 与 `ui/window.go`，
都无冲突自动合上（`git merge-file` 退出码 0），合并后逐处核：B 的 sink 字段、`r.sink == nil`、
`makeGPU` 里的 sink 接线都在，上游新改的 Present1 与 hidden 回收也在。其余 171 个上游改动文件
直接取 beta.19，10 个新增照拷，无删除、无重命名；本地新增的 20 个文件与 5 个未与上游重叠的补丁
文件（`ui/netimage/netimage.go`、`netimage_test.go`、`overlay.go`、`transition.go`、`ui/video.go`）
原样保留。逐组核：A 不动；B 保留（Present1 与隐藏回收都不影响后备缓冲回读）；C 上游没有
`plugins/video`；E、G、H、I 上游仍未做，保留。`go mod tidy` 未改 go.sum；`go tool mygo migrate-ui`
报 “nothing to migrate”；`make skills-check` 通过（技能文件与 beta.19 的 CLI 逐字节一致，`install-skills`
无改动）。`make check` 全绿（build / vet / lint / test / 打包）。

v1.0.0-beta.19 → beta.20 那次三路合并五处重叠文件：`internal/gpu/d3d11/d3d11.go`、`ui/netimage/netimage.go`、
`ui/netimage/netimage_test.go`、`ui/transition.go`、`ui/window.go`，都无冲突自动合上（`git merge-file`
退出码 0），合并后逐处核：B 的 sink 字段、`r.sink == nil`、`makeGPU` 里的 sink 接线都在，上游新改的等首帧
`GetData` 也在；H 的 `e.time()` 五处都在；I 的 FIFO/preload 队列与上游新加的 `client.go` SSRF 校验共存，
`fetch` 里用自带客户端那条不变；上游 `window.go` 的 shaping 静默条件改法与本地 sink 字段同在。其余 350 个
上游改动文件直接取 beta.20，49 个新增照拷（含 `ui/netimage/client.go`、`internal/surface/url.go`），无删除、
无重命名；本地新增的 20 个文件与 2 个未与上游重叠的补丁文件（`ui/overlay.go`、`ui/video.go`）原样保留。
逐组核：A 不动；B 保留；C 上游没有 `plugins/video`；E、G、H、I 上游仍未做，保留。`go mod tidy` 未改
go.sum（beta.20 的 go.mod 依赖与 beta.19 相同）；`go tool mygo migrate-ui` 报 “nothing to migrate”；
`make skills-check` 通过（技能文件与 beta.20 的 CLI 逐字节一致）。`third_party/mygo` 的 `internal/gpu/d3d11`、
`ui`、`ui/netimage`、`plugins/video` 测试全过；`ui/video` 的 `TestFormatMatrix` 两条 HLS 在 Windows 上
等不到结束（1 分钟超时），这个目录 beta.20 上游没改，与本地的补丁无关。`make check` 全绿
（build / vet / lint / test / 打包，装出来的包打 `MyGo!!!!! v1.0.0-beta.20 build`）。

## 核对

`make agents-check` 验这一页引用的每个路径存在、行号在文件范围内。技能（`.agents/skills/`）跟着 CLI 版本走，升级后跑 `go tool mygo install-skills .`；漏装没有任何报错，所以由 `make skills-check` 让 CLI 自己写一份到临时目录，再逐字节比。
