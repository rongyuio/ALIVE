# 产物与落盘

打包、跑 e2e、写日志、碰任何路径之前读这份。

## 产物只有四个根，每个只有一处

没有第五处。

| 产物 | 唯一位置 | 谁产生 | 怎么清 |
|---|---|---|---|
| 打包产物（`ALIVE.exe`、安装器、`SHA256SUMS`） | `build/` | `make build` | `make clean` |
| e2e 的 socket 与截图证据 | `.tmp/e2e/` | `make e2e`、`mygo-automation screenshot` | 手动删 |
| 探针输出（要真网络/真流的实验） | `.tmp/probes/<包名>/` | 探针程序 | 手动删 |
| 用户数据：`state.json`、登录态 | `%APPDATA%\ALIVE`，开发版 `%APPDATA%\ALIVE Dev` | 运行时 | 卸载 |
| 日志、崩溃现场、缓存 | `%LOCALAPPDATA%\ALIVE\logs` | 运行时 | 卸载 |

## 打包产物只落 build/

`mygo.json` 的 `out` 定了这个名字，框架再按 `<os>-<arch>/` 分。别在别的目录另建一份、别手动把 exe 拷出来验——要验就验 `build/` 里那个。

## mygo build 会往主包写一个 mygo_windows_<arch>.syso

那是图标、清单、版本，构建结束时自己删——`go build -overlay` 管不到 `.syso`，只能落进包里再收走。只有构建被打断才留得下，`.gitignore` 兜的就是那一条。

## e2e 没有构建产物

`make e2e` 跑的是 `go run`，二进制进 Go 自己的缓存，仓库里什么都不留。证据靠 `mygo-automation screenshot <路径>` 显式写进 `.tmp/e2e/`，不写就什么都没有。

## 上一次中断留下的 socket 不用清

插件自己会接管：实测杀进程留下的 0 字节 `alive.sock`，下一次起进程直接换掉，mtime 跟着新进程走。

## 落盘路径只经 internal/appdir

两个 Windows 目录的名字由 `mygo.App.Name()` 决定，`internal/appdir` 是唯一算它的地方。`go run` 拿到的名字是 `alive`，和 `ALIVE` 在 Windows 上是同一个文件夹——所以开发版在启动最早期被改成 `ALIVE Dev`。**别在别处拼这两个路径**，走 `appdir.User()` / `appdir.Logs()`。

这条由 `make rules-check` 保证：`APPDATA` / `LOCALAPPDATA` / `os.UserConfigDir` / `os.UserCacheDir` 出现在 `internal/appdir` 之外就会红。

## .gitignore 的判据

每一条 ignore 都必须能指出一个「唯一位置」。指不出来的，说明东西放错了地方——该搬，不该藏。

## 出处

| 规矩 | 一手出处 |
|---|---|
| 打包产物只落 `build/` | `third_party/mygo/docs/distribution.md:21「packages it for each platform in」` |
| `mygo build` 会往主包写一个 `mygo_windows_<arch>.syso` | `third_party/mygo/cmd/mygo/build.go:607-608「go build -overlay does not apply to .syso files」` |
| e2e 没有构建产物 | `Makefile:126「go run -tags e2e」` |
| 上一次中断留下的 socket 不用清 | `third_party/mygo/plugins/automation/listen.go:13-14「A socket left there by an app that ended without closing it」` |
