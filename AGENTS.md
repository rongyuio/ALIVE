# AGENTS.md

ALIVE 是 Windows 上的直播桌面客户端。界面是 MyGo 的原生 UI（D3D11 自绘，没有 webview），
播放是 libmpv 的 DLL 经 purego 加载（没有 cgo）。入口 `main.go`，窗口内容是 `App.Shell`。
产品怎么用、界面长什么样，看 [README.md](README.md)；这份文件只管"把活干对"。

## 先读什么

动手前按需读，不要凭记忆：

- [third_party/mygo/AGENTS.md](third_party/mygo/AGENTS.md) —— 框架的硬规则：无 cgo、线程模型、
  purego 回调、只为用到的功能付费。动任何 UI 代码前先读它。
- `.agents/skills/mygo-maintenance/SKILL.md` —— MyGo 官方给应用维护者的技能（生命周期、身份、
  线程、测试、验证）。**改代码或写测试前先读它。** 技能随 CLI 版本走，`go tool mygo install-skills .` 更新。
- [doc/reference/onevra.md](doc/reference/onevra.md) —— 组件库换过来了什么、哪些地方
  **明明有对应组件却留着自绘**，以及三条踩过的机制约束（换面只能走 `Material`、按钮的
  hover 在构造期定稿、尺寸锚在主题上）。**动 `internal/ui` 里任何 Onevra 控件之前先读它。**
- `third_party/mygo/docs/ui/views.md` —— 构建生命周期、事件、Key、跨 goroutine。
- `third_party/mygo/docs/ui/migration.md` —— 只在升级 MyGo 时读，`0.x` 的 minor bump 也算升级。
- `third_party/mygo/docs/ui/testing.md` —— Tester。真窗口 e2e 看 `third_party/mygo/docs/plugins/automation.md`。
- 某个 API 在钉住的版本（v0.10.0，见 `go.mod`）里存不存在、签名是什么：读 `third_party/mygo/ui/` 源码或 `go doc`。

**现有代码不是标准。** 仓库里带着不合下面规矩的遗留，改到哪改对哪，
别拿"代码里本来就是这样"当依据。

**`third_party/mygo` 不是上游原样。** 它被改过：5 个文件改、20 个文件新增（引擎契约导出、
GPU 帧回读、mpv 播放引擎、安装器文案）。逐文件的原因和升级办法在
[doc/reference/mygo.md](doc/reference/mygo.md)。

## 命令

全在 `Makefile` 里，`make help` 列全。天天用的是这些：

```sh
make dev        # go run .，数据在 %APPDATA%\ALIVE Dev，不碰正式版；带上 libmpv
make mock       # 假数据层（直播 + 弹幕），不联网
make mock-blocked  # 风控失败态：取流/弹幕都返 ErrBlocked
make mock-timeout  # 超时态：取流/弹幕都返 DeadlineExceeded
make build      # mygo build 打包到 build\
make deps       # 下 30MB 的 mpv 7z，按 sha256 验包、解出 116MB 的 DLL（都不入库）
                # dev / e2e / build 缺它时会自己跑，不用先记一条命令

make test       # go test -tags mock；要隔离的测试自己 t.Setenv(t.TempDir())
make race       # 同上再加 -race（要 cgo + gcc）
make lint       # golangci-lint run --build-tags mock，版本必须与 CI 钉的一致
make vet        # build + vet 三个构建面（无 tag / mock / e2e）+ go tool mygo vet
make check      # fmt-check + vet + lint + test + race + agents-check
make e2e        # go run -tags e2e：真窗口等 mygo-automation 连 .tmp/e2e/alive.sock
```

判据不是各写一份。gofmt 的检查域只在 `tools/gofmtcheck` 里；Makefile、
[.github/workflows/check.yml](.github/workflows/check.yml)、`.githooks/pre-commit` 三处掉的
是同一条命令。`make help` 与 Makefile 目标集的双向一致由 `make agents-check` 机器验。

提交前跑 `make check`。它和 [.github/workflows/check.yml](.github/workflows/check.yml) 逐 step 一一对应，
改一边就同步另一边。

`go tool mygo` 的子命令也会用到：`vet .`（查构建值逃逸）、`migrate-ui .`（旧元素 API 迁移，
预览；加 `-write` 应用）、`install-skills .`（更新技能）、`doctor`（环境体检）。

## 目录

新代码进对应的域：

| 放什么 | 在哪 |
|---|---|
| 入口、窗口、生命周期 | `main.go` |
| 四平台协议（分区、列表、搜索、取流、弹幕） | `internal/live` |
| mpv 播放薄壳 | `internal/playback` |
| 视图（全部界面） | `internal/ui` |
| 视觉令牌（颜色、字号、圆角、间距、动效） | `internal/theme` |
| 图片加载与缓存（`MyGo ui/netimage` 薄封装） | `internal/images` |
| 落盘根目录（唯一算 `%APPDATA%` / `%LOCALAPPDATA%` 的地方） | `internal/appdir` |
| 构建信息（链接期写进二进制的 commit 与时间） | `internal/buildinfo` |
| 「悲鸣观测」的纯逻辑：房间上限、布局、会话调度 | `internal/watch` |
| 诊断事件的语言（字段名、事件名、关联标识、脱敏） | `internal/diag` |
| 日志落盘、指标、脱敏导出、主线程卡死观察 | `internal/applog`、`internal/metrics`、`internal/support`、`internal/hang` |

依赖只朝一个方向：`main.go` → `internal/ui` → 其余的 `internal/*` 与 `mygo/*`。
反过来一个都不许——`grep -rl "alive/internal/ui" internal/` 必须为空。
这句是规矩能被执行的样子：它不靠人记，跑一条命令就能证伪。

## 产物

产物只有四个根，每个只有一处。**没有第五处。**

| 产物 | 唯一位置 | 谁产生 | 怎么清 |
|---|---|---|---|
| 打包产物（`ALIVE.exe`、安装器、`SHA256SUMS`） | `build/` | `make build` | `make clean` |
| e2e 的 socket 与截图证据 | `.tmp/e2e/` | `make e2e`、`mygo-automation screenshot` | 手动删 |
| 探针输出（要真网络/真流的实验） | `.tmp/probes/<包名>/` | 探针程序 | 手动删 |
| 用户数据：`state.json`、登录态 | `%APPDATA%\ALIVE`，开发版 `%APPDATA%\ALIVE Dev` | 运行时 | 卸载 |
| 日志、崩溃现场、缓存 | `%LOCALAPPDATA%\ALIVE\logs` | 运行时 | 卸载 |

打包产物只落 `build/`：`mygo.json` 的 `out` 定了这个名字，框架再按 `<os>-<arch>/` 分。
别在别的目录另建一份、别手动把 exe 拷出来验——要验就验 `build/` 里那个。

e2e 没有构建产物：`make e2e` 跑的是 `go run`，二进制进 Go 自己的缓存，
仓库里什么都不留。证据靠 `mygo-automation screenshot <路径>` 显式写进 `.tmp/e2e/`，
不写就什么都没有。上一次中断留下的 socket 不用清，插件自己会接管——
实测杀进程留下的 0 字节 `alive.sock`，下一次起进程直接换掉，mtime 跟着新进程走。

`mygo build` 会往主包写一个 `mygo_windows_<arch>.syso`（图标、清单、版本），
构建结束时自己删——`go build -overlay` 管不到 `.syso`，只能落进包里再收走。
只有构建被打断才留得下，`.gitignore` 兜的就是那一条。

两个 Windows 目录的名字由 `mygo.App.Name()` 决定，`internal/appdir` 是唯一算它的地方。
`go run` 拿到的名字是 `alive`，和 `ALIVE` 在 Windows 上是同一个文件夹——所以开发版
在启动最早期被改成 `ALIVE Dev`。**别在别处拼这两个路径**，走 `appdir.User()` / `appdir.Logs()`。

`.gitignore` 的判据：每一条 ignore 都必须能指出一个"唯一位置"。指不出来的，
说明东西放错了地方，该搬，不该藏。

## 怎么写代码

按 MyGo 的方式。正文里的每条规矩，一手的原文都在下面的 §出处 里。

- **构建值是临时的。** 视图在主线程上按状态建帧，一帧可能构建多次。`ui.Element`、`ui.Context`、
  各控件的 `*Parts` 只能当参数或返回值——不许进结构体字段、包变量、goroutine。元素不存在用
  `ui.Element{}`，可选元素用 `Valid()` 读；但那是读取处的检查，不是遮羞布：过期元素是所有权问题，
  修所有权，别用 `Valid()` 或 `recover` 盖过去。持久的只有三样：应用自己的数据、
  `ui.Handle`（控件身份）、`ui.Services`（跨构建回调）。
- **身份用 Key 给，不用位置。** Key 在构造前给，兄弟间唯一：`ui.Column(c.Key("feed"))`、
  `ui.TextInput(c.Key("q"), &q)`；容器的 Key 要在 children 之前，集合变了状态还跟着那个 item。
  有状态的控件在建之前给 `c.Key`，它只留给下一个控件，连写两次只有后一个生效。列表用 `ItemKey`，
  流式配置在 `.Rows` 之前做完；行内样式读 `ListRow` 的 `Selected`/`Hovered`，
  别在行内子元素上读 `Hovered()`——那会抢走行的点击。
- **输入先写回，再决定。** 控件在构造函数返回前把编辑写进指针，下一句读到的就是新值；
  `Changed` 报告这一趟变了，`Submitted` 报告单行输入里按了回车。`Clicked()` 用于内联控制流。
  改正在构建的那个集合时用 `OnClick`——它在构建完成、绑定输入应用之后才跑；`OnChange`/`OnSubmit`
  在构造和绑定输入之后、**重建之前**跑，和 `OnClick` 不是同一个时机。处理过的输入在重建前就被消费，
  一次输入只触发一次；别再用时钟窗口自己去重，那会吞掉真实的第二次按键。
- **跨 goroutine 只走 `Window.Update`。** 只想重绘用 `Invalidate`；轮询少变数据用 `mygo.RunOnMain`
  在主线程比较，变了才 `Invalidate`。慢 I/O 一律离开 UI 线程：构建路径里不放 `time.Sleep`、网络、文件。
  窗口关掉以后不要再往它 `Update`。
- **谁起的活谁收。** ticker、订阅、流式请求用 `ui.Local`——值实现 `io.Closer` 就在元素不再被建时关；
  只跑一次的函数交给 `OnUnmount`，在元素建着的时候、`Key` 之后调，每调一次换掉上一个，给 nil 撤掉。
  绘制回调只画，不做副作用——它会被反复调用。
- **线程模型是框架的，不是可选的。** 主 goroutine 锁在主线程，`App.Run` 必须从它调；后端方法和
  事件回调都在主线程跑；公开方法必须能从任意 goroutine 安全调用；绝不让主线程等一个需要它自己的活。
- **purego 回调建一次。** 每种签名启动时建一次，用 user data 路由，不按窗口/请求/调用新建——
  它们永不释放。我们的原生边界是 `third_party/mygo/plugins/video` 调 libmpv，照这条写。
  常走路径别碰 `reflect` 的方法查找。
- **长集合用虚拟化控件。** `List`、`Table`、`GridView`、`Outline` 只建可见的行；`Scroll` 每帧全建。
  hover 只在 `Draw` 里面读。

本项目另外定的（不是 MyGo 的规定）：视觉令牌只有一个来源，就是 `internal/theme`——`internal/ui`
里不写颜色字面量；协议代码不进 `internal/ui`；错误要能分类（`ErrUnsupported`、`ErrBlocked`、
`ErrAuth`），用户可见的失败是状态不是日志；cookie/token/签名不进日志、截图、诊断包；
`internal/playback` 是薄壳，只做 headers、尺寸、alpha。

## 怎么写测试

测试在 `internal/ui`、`internal/diag`、`internal/theme`、`internal/images` 里，`make test` 跑它们（`-tags mock`）。新写的按这里来。

- 视图测试用 `ui.NewTester(view, w, h)`；要初始偏好或深色，用 `ui.NewTesterWith(view, w, h, ui.TesterOptions{...})`。
- 按用户看得见的东西断言：`tt.Click`、`tt.Find`、`tt.HasText`，元素按文本或 `Label` 找。
- **时间只走 `tt.Advance`**：不 sleep、不按挂钟判过不过。外部改了状态先 `tt.Frame()` 再 `Advance`。
- 无障碍是断言面，不是附加项：`tt.AccessByRole`、`tt.AccessAll`、`tt.Announcements`。
  所以按钮必须有可读名字，角色和状态要真的发出去。
- 真窗口 e2e：`make e2e` 起一个带 automation 插件的进程（只在 `automation_e2e.go` 的
  `//go:build e2e` 里 import），`MYGO_AUTOMATION=<socket 路径>` 由它设成 `.tmp/e2e/alive.sock`。
  用 `mygo-automation open` → `snapshot -i` → `press '@eN'` / `fill` → `screenshot` → `close` 驱动。
  直播页每帧人气和弹幕都在变，`--settle` 永远等不到——给 `--timeout`，关键断言改用
  `wait --text` 或反复 `snapshot`。PowerShell 里 ref 要写 `'@e4'`，不加引号会被当 splatting 吃掉。

```sh
go test -tags mock ./... -count=1       # 单测
CGO_ENABLED=1 go test ./... -race       # -race 自身要 cgo，不能同时 CGO_ENABLED=0
```

## 边界

- **别改 `third_party/mygo` 的补丁而不知道自己在改什么。** 先读 `doc/reference/mygo.md`。
  升级 MyGo 时那 25 个文件要一起核对。`go tool mygo migrate-ui .` 在 third_party 里还会列
  14 个上游文件——那是上游的账，别顺手修。
- **别引依赖来解决框架已有的问题**：先看 `third_party/mygo/ui/` 有没有现成控件。
- **别把现有写法当范本。** 照着抄之前先看它合不合下面这些规矩。
- **密钥不进日志、截图、诊断包**；诊断包只打包已经脱敏的产物。
- **只有 Windows 是目标平台。** 别为 macOS/Linux 写分支，也别引 cgo。

## 提交与交付

- 一任务一分支：`feat/`、`fix/`、`docs/`、`chore/` 加主题，同一任务复用一条。不强推、不改写历史、不丢别人的改动。
- 提交信息 `type: 中文`（feat / fix / docs / refactor / test / chore）；不写 `[skip ci]`。
  `.githooks/pre-commit` 拦没 gofmt 的 `.go`，`.githooks/commit-msg` 限 `fix:` 一次不超过 3 个文件。
- 多个 agent 并行时写作用域不相交，同一文件同一时刻只有一个写者；命令、格式化、代码生成器会
  绕过冲突检测，集成方必须复核最终 `git diff` 并补跑 `make check`。
- 交付时说清五件事：改了什么；依据哪份一手材料（文件:行 / 技能条目）；证据在哪（日志、截图、
  `snapshot`）；跑了哪些检查；没跑什么、为什么。"通过了"要能被别人用同一条命令复现。

## 出处

上面每条规矩的一手来源。`make agents-check` 逐行验：文件在、行号在文件里、引号里的话就在那几行；
左栏那句必须还出现在正文里，所以表和正文不可能走散。

| 正文里的规矩 | 一手出处 |
|---|---|
| 构建值是临时的 | `third_party/mygo/docs/ui/views.md:12「Each ui.Element value belongs to one build pass.」` |
| 不许进结构体字段、包变量、goroutine | `third_party/mygo/docs/ui/views.md:18「Keep build values out of app state and background work.」` |
| 元素不存在用 ui.Element{} | `third_party/mygo/docs/ui/migration.md:38「Use ui.Element{} instead of assigning or returning nil.」` |
| 别用 `Valid()` 或 `recover` 盖过去 | `.agents/skills/mygo-maintenance/SKILL.md:15「Constructors return checked ui.Element values.」` |
| 身份用 Key 给 | `third_party/mygo/docs/ui/views.md:152「Give a control its key before construction」` |
| 有状态的控件在建之前给 | `third_party/mygo/docs/ui/migration.md:57-58「Use Context.Key for stateful widgets, including custom base controls.」` |
| 持久的只有三样 | `third_party/mygo/docs/ui/migration.md:99「Store ui.Handle instead of an element」` |
| 行内样式读 ListRow | `third_party/mygo/docs/ui/migration.md:176-177「ListRow supplies the shared Context, index, selection, list focus」` |
| 改正在构建的那个集合时用 `OnClick` | `third_party/mygo/docs/ui/views.md:81-82「Use callbacks for actions that modify the collection being built」` |
| 跨 goroutine 只走 Window.Update | `third_party/mygo/docs/ui/views.md:185-186「Change it from other goroutines with Window.Update」` |
| 只想重绘用 Invalidate | `third_party/mygo/docs/ui/views.md:197「Window.Invalidate only draws a new frame」` |
| 慢 I/O 一律离开 UI 线程 | `.agents/skills/mygo-maintenance/SKILL.md:30「Keep slow I/O and expensive computation off the UI thread.」` |
| 谁起的活谁收 | `third_party/mygo/docs/ui/views.md:222-223「closes when the element is no longer built」` |
| 只跑一次的函数交给 OnUnmount | `third_party/mygo/docs/ui/views.md:226「A view that only needs to run a function as an element goes」` |
| 绘制回调只画 | `.agents/skills/mygo-maintenance/SKILL.md:31「Keep drawing callbacks limited to painting」` |
| 主 goroutine 锁在主线程 | `third_party/mygo/docs/architecture.md:216「The main goroutine is locked to the main thread」` |
| 公开方法必须能从任意 goroutine 安全调用 | `third_party/mygo/docs/architecture.md:233「Every public method is safe from any goroutine.」` |
| 后端方法和事件回调都在主线程跑 | `third_party/mygo/AGENTS.md:38「Backend methods and handler callbacks run on the main thread.」` |
| purego 回调建一次 | `third_party/mygo/AGENTS.md:41「purego callbacks are a scarce, never-freed resource.」` |
| 不按窗口/请求/调用新建 | `third_party/mygo/docs/architecture.md:286-287「Never create callbacks per window, per request or per call.」` |
| 常走路径别碰 reflect 的方法查找 | `third_party/mygo/AGENTS.md:49-50「Never call reflect.Type.Method, Value.Method or MethodByName there」` |
| List、Table、GridView、Outline 只建可见的行 | `third_party/mygo/docs/ui/performance.md:51「List and Table build only the rows in view」` |
| Scroll 每帧全建 | `third_party/mygo/docs/ui/performance.md:52-53「Put long collections in them rather than in a Scroll that builds every row.」` |
| hover 只在 Draw 里面读 | `third_party/mygo/docs/ui/performance.md:62「read Hovered in its Draw callback instead」` |
| 视觉令牌只有一个来源 | `internal/theme/theme.go:1「Package theme 是全部视觉令牌的唯一来源」` |
| 协议代码不进 internal/ui | `internal/live/README.md:29「协议代码不进 internal/ui。」` |
| 错误要能分类 | `internal/playback/engine.go:33「ErrUnsupported —— 这一条流解不了」` |
| 诊断包只打包已经脱敏的产物 | `internal/support/bundle.go:3「它只打包已经脱敏的产物，绝不读取 state.json 或登录态文件」` |
| internal/playback 是薄壳 | `internal/playback/README.md:3「这一层是薄壳：真正的播放全在 mpv 里」` |
| 视图测试用 ui.NewTester | `third_party/mygo/docs/ui/testing.md:3「ui.NewTester runs a view without a window」` |
| 不 sleep、不按挂钟判过不过 | `third_party/mygo/docs/ui/testing.md:101-102「never sleep to let something happen, advance the clock」` |
| 时间只走 tt.Advance | `third_party/mygo/docs/ui/testing.md:94「A tester has a clock of its own」`；`third_party/mygo/AGENTS.md:212「Tests never pass or fail on wall-clock time」` |
| 无障碍是断言面 | `third_party/mygo/docs/ui/testing.md:139「tt.AccessByRole(role, name) returns what screen readers get」` |
| automation 插件 | `third_party/mygo/docs/plugins/automation.md:23-24「Keep it out of the app's release with a build tag」` |
| MYGO_AUTOMATION=<socket 路径> | `third_party/mygo/docs/plugins/automation.md:39「It listens only when MYGO_AUTOMATION names the path of the socket」` |
| 打包产物只落 `build/` | `third_party/mygo/docs/distribution.md:21「packages it for each platform in」` |
| `mygo build` 会往主包写一个 `mygo_windows_<arch>.syso` | `third_party/mygo/cmd/mygo/build.go:607-608「go build -overlay does not apply to .syso files」` |
| e2e 没有构建产物 | `Makefile:125「go run -tags e2e」` |
| 上一次中断留下的 socket 不用清 | `third_party/mygo/plugins/automation/listen.go:13-14「A socket left there by an app that ended without closing it」` |



