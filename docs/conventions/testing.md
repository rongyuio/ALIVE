# 测试规矩

写测试之前读这份。`make test` 跑的是 `go test -tags mock ./...`；`-tags mock` 下才有假数据层（`internal/live/mock.go`），不带标签那些测试会被跳过。

测试住在 `internal/ui`、`internal/diag`、`internal/theme`、`internal/images`，新写的按这一份来。

## 视图测试用 ui.NewTester

`ui.NewTester(view, w, h)` 起一个没有窗口的视图；要初始偏好或深色，用 `ui.NewTesterWith(view, w, h, ui.TesterOptions{...})`。

## 按用户看得见的东西断言

`tt.Click`、`tt.Find`、`tt.HasText`，元素按文本或 `Label` 找。断言一个控件「内部状态对」而用户看不到它，等于没测。

## 时间只走 tt.Advance

不 sleep、不按挂钟判过不过。外部改了状态先 `tt.Frame()` 再 `Advance`。这条由 `make rules-check` 保证：测试文件里出现 `time.Sleep` 就会红。

`time.Now()` 不在此列——用真实时间戳搭 fixture 是正当的，靠它判断「时间过去了多久」才是不正当的，后者靠人眼。

## 无障碍是断言面

`tt.AccessByRole`、`tt.AccessAll`、`tt.Announcements`。所以按钮必须有可读名字，角色和状态要真的发出去——无障碍不是附加项，是能被断言的契约。

## 真窗口 e2e

`make e2e` 起一个带 automation 插件的进程（只在 `automation_e2e.go` 的 `//go:build e2e` 里 import），`MYGO_AUTOMATION=<socket 路径>` 由它设成 `.tmp/e2e/alive.sock`。

驱动顺序：`mygo-automation open` → `snapshot -i` → `press '@eN'` / `fill` → `screenshot` → `close`。

直播页每帧人气和弹幕都在变，`--settle` 永远等不到——给 `--timeout`，关键断言改用 `wait --text` 或反复 `snapshot`。PowerShell 里 ref 要写成 `'@e4'`，不加引号会被当成 splatting 吃掉。

## 出处

| 规矩 | 一手出处 |
|---|---|
| 视图测试用 ui.NewTester | `third_party/mygo/docs/ui/testing.md:3「ui.NewTester runs a view without a window」` |
| 不 sleep、不按挂钟判过不过 | `third_party/mygo/docs/ui/testing.md:101-102「never sleep to let something happen, advance the clock」` |
| 时间只走 tt.Advance | `third_party/mygo/docs/ui/testing.md:94「A tester has a clock of its own」`；`third_party/mygo/AGENTS.md:212「Tests never pass or fail on wall-clock time」` |
| 无障碍是断言面 | `third_party/mygo/docs/ui/testing.md:139「tt.AccessByRole(role, name) returns what screen readers get」` |
| automation 插件 | `third_party/mygo/docs/plugins/automation.md:23-24「Keep it out of the app's release with a build tag」` |
| MYGO_AUTOMATION=<socket 路径> | `third_party/mygo/docs/plugins/automation.md:39「It listens only when MYGO_AUTOMATION names the path of the socket」` |
