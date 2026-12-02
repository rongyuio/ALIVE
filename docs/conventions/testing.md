# 测试规矩

写测试之前读这份。`make test` 跑的是 `go test -tags mock ./...`；`-tags mock` 下才有假数据层（`internal/live/mock.go`），不带标签那些测试会被跳过。

测试住在 `internal/ui`、`internal/diag`、`internal/theme`、`internal/images`，新写的按这一份来。

## 框架的测试机制不在这里

`ui.NewTester`、`Find`/`Click`/`HasText`、`tt.Advance`、`AccessByRole`/`AccessAll` 与 `ReduceMotion` 的语义，一手在 `third_party/mygo/docs/ui/testing.md`，索引是 `third_party/mygo/docs/README.md`。这一份只写项目在它之上加的规矩。

e2e 的驱动命令同理：先跑 `mygo-automation skills` 读那一版 CLI 自带的 guide（存根在 `.agents/skills/mygo-automation/SKILL.md`），本仓不复述它的命令与参数。

## 本项目的规矩

### 时间只走 tt.Advance

测试文件里出现 `time.Sleep` 会红：`make rules-check` 的 `test-no-sleep` 管着。`time.Now()` 不在此列——用真实时间戳搭 fixture 是正当的，靠它判断「时间过去了多久」才是不正当的，后者靠人眼。

### 真窗口 e2e

`make e2e` 起一个带 automation 插件的进程（只在 `automation_e2e.go` 的 `//go:build e2e` 里 import），`MYGO_AUTOMATION=<socket 路径>` 由它设成 `.tmp/e2e/alive.sock`。

直播页每帧人气和弹幕都在变，`--settle` 永远等不到——给 `--timeout`，关键断言改用 `wait --text` 或反复 `snapshot`。PowerShell 里 ref 要写成 `'@e4'`，不加引号会被当成 splatting 吃掉。

### 夹具只付判据要的那部分钱

**非动画判据开 ReduceMotion，验动画的判据不许**。判据读的是最终版面或状态、不验过渡时，用 `ui.NewTesterWith` 起 tester 并打开它：

```go
tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
```

**夹具别让 settle 跟着动画画满二十帧**。动画一关，`settle` 一两帧就停；不关它就会跟着动画画到二十帧。1280×800 的播放页每帧都要重算整窗那层模糊底，这一条把 `internal/ui` 的 `-race` 从 185s 压到 30s 以内（2026-12-01 实测）。

反过来，验动画本身的那一类（有没有中间态、两块浮层是否同进同退）必须留着动画。`NewTester` 之后再用 `SetPreferences` 补不回来——它在 `NewTester` 的 settle 之后才生效，所以只能一开始就 `NewTesterWith`。

## 出处

| 规矩 | 一手出处 |
|---|---|
| 时间只走 tt.Advance | `tools/rulescheck/main.go:51「test-no-sleep」` |
| 真窗口 e2e | `Makefile:124「e2e: $(MPV_DLL)」` |
| 夹具只付判据要的那部分钱 | `third_party/mygo/docs/ui/testing.md:93-94「run the frames the view asks for until it asks for no more, or 20 of them」` |
