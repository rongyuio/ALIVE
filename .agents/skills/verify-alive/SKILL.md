---
name: verify-alive
description: Drive the ALIVE desktop app the way a user does and capture proof that a change works. Use when verifying UI or playback behavior in this repo, when a test suite passes but nobody has looked at the real window, or when asked to check what the app actually does.
---

# verify-alive

ALIVE 的窗口是 MyGo 用 D3D11 自己画的：没有 webview，没有 DOM，Playwright 和 curl 都碰不到它。能碰它的只有一条路——`mygo-automation`，它通过 automation 插件的 socket 读原生 UI 元素树、按元素发事件、截图。

一次验证是五步：launch → doctor → drive → evidence → cleanup。跳过 doctor 的代价是拿旧 CLI 驱动新框架，报的错全是假的。

## Launch

在仓库根：

```sh
go run ./tools/buildkit run -socket-dir .tmp/e2e -env MYGO_AUTOMATION=.tmp/e2e/alive.sock -env ALIVE_MOCK=danmu -- run -tags e2e,mock .
```

- `-tags e2e` 把 automation 插件链进来（`automation_e2e.go`），`-tags mock` 把假数据层链进来（`internal/live/mock.go`）。两个标签都要，缺 `mock` 就是真网络：要登录态、要真主播、还会撞平台风控，那不是可复现的判据。
- **就绪的判据是 socket 文件出现**，不是进程起来了：`.tmp/e2e/alive.sock` 在那里才算能用。这个 app 不往 stdout 打启动日志，别等日志。
- 数据目录是 `%APPDATA%\ALIVE E2E`，和 `make dev` 的 `ALIVE Dev` 分开，单实例锁也分开，所以两边可以同时开着。
- `resources/libmpv-2.dll` 不在时先 `make deps`（`make e2e` 的 target 会自己跑它，直接调 `go run` 不会）。
- `ALIVE_MOCK` 选场景：`danmu`（在播有弹幕）、`offline`（未开播空态）、`blocked`（取流/弹幕返风控错误）、`timeout`（返超时）。列表续取失败用 `ALIVE_MOCK_FEED=partial`。

接上：

```sh
mygo-automation open --socket .tmp/e2e/alive.sock
mygo-automation windows
```

`windows` 打出来的 `w1 [content] "ALIVE"` 就是唯一那个窗口。`[content]` 是原生 UI（`[page]` 才是网页，这个应用没有）。

## Doctor

一条只读检查，答"这个实例值不值得驱动"。**每次觉得哪里不对都先跑它**：

```sh
mygo-automation version                     # 必须等于钉住的 MyGo 版本
go list -m github.com/egoist/mygo
ls .tmp/e2e/alive.sock                      # 不在：没起来，或 MYGO_AUTOMATION 没传进去
mygo-automation windows                     # cannot reach the app = 没监听
```

版本对不上就装一份对齐的，再继续；用旧 CLI 的命令驱动新框架，报的错会指向不存在的东西：

```sh
go install github.com/egoist/mygo/plugins/automation/cmd/mygo-automation
```

## Drive

循环是 snapshot → act → 读 diff → act。refs 从最近一次输出里拿。

```sh
mygo-automation snapshot -i                 # 只看可交互元素
mygo-automation snapshot                    # 全树（首页约 98 行），读文本用这个
mygo-automation press @e33 --settle --timeout 3s
mygo-automation wait --text "播放画面"
mygo-automation key Escape --settle --timeout 3s
mygo-automation screenshot .tmp/e2e/<名字>.png
```

规矩：

- **流媒体界面永远 settle 不到**。弹幕和人气每帧都在变，`--settle` 的默认 10s 一定超时并打一行 warning。给 `--timeout 3s`，然后用 `wait --text` 等你要的那个状态。
- refs 活到它那个元素被 snapshot/diff 判成消失为止。**切页之后老页面的 refs 全失效**，回来的元素拿新号（首页的"配色面板"从 `@e12` 变成 `@e447` 就是这样）。每一步先 snapshot 再动手，别跨页复用 ref。
- 这个应用几乎全是自绘 `[group]`，没有 `key=`，所以只能用 ref，顺序走比并行稳。
- PowerShell 里 ref 要写成 `'@e4'`，不加引号会被当 splatting 吃掉。
- 拿不到你要的元素时先 `snapshot`（不带 `-i`）：文本节点只在全树里出现。

## Evidence

证据落 `.tmp/e2e/`——和 socket 同一个目录，`docs/conventions/artifacts.md` 定下的唯一位置。**cleanup 不许删它**。

一次合格的证明有两样：

1. **snapshot / diff 文本**：app 自己的元素树，证明状态真的变了。这是主证据。
2. **截图**：`mygo-automation screenshot .tmp/e2e/<name>.png`，只在文本说不清（版面、覆盖层叠放、颜色）时截。

要证明的是用户路径：press 卡片进播放页、读播放页的元素，不是去调内部 setter。副作用也看：状态文件在 `%APPDATA%\ALIVE E2E\state.json`。

## Cleanup

```sh
mygo-automation press @e15 --settle --timeout 3s   # 窗口右上角"关闭窗口"，走它自己的退出流程
mygo-automation close                              # 只断开 session，app 还活着
```

`close` 不关 app。关 app 只有两条路：按"关闭窗口"，或者停掉你自己启动的那个进程。

**不许按进程名杀**，`ALIVE Dev` 上可能正开着别人的窗口。启动时记下 `go run ./tools/buildkit run` 那层的 pid，收尾只处理它，动手前核对它的命令行里带 `-tags e2e,mock`。

`.tmp/e2e/alive.sock` 不用清：上次没关干净留下的 socket 由插件下次启动接管（`third_party/mygo/docs/plugins/automation.md:46-48`）。

## Gotchas

- `-tags` 写成 `e2e,mock`（逗号），不要写两个 `-tags`。
- `make e2e` 是**不带 mock** 的那条路：真网络、要登录态。它用来手工看真流，不是判据。
- 播放页在 mock 下会显示"平台没有返回可播放的清晰度"——mock 不起播放器，画面停在封面。这是预期状态，不是 bug。
