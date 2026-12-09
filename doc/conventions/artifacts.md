# 产物与落盘

打包、跑 e2e、写日志、碰任何路径之前读这份。

## 每个产物只有一处，没有第二处

| 产物 | 唯一位置 | 谁产生 | 怎么清 |
|---|---|---|---|
| 打包产物（`ALIVE.exe`、安装器、`SHA256SUMS`） | `build/` | `make build` | `make clean` |
| 开发包（exe、资源副本、native 库副本） | `.mygo/dev/<os>-<arch>/` | `mygo dev`（`make dev`） | 手动删，不进库 |
| e2e 的 socket 与截图证据 | `.tmp/e2e/` | `make e2e`、`mygo-automation screenshot` | 手动删 |
| 探针输出（要真网络/真流的实验） | `.tmp/probes/<包名>/` | 探针程序 | 手动删 |
| 构建输入：libmpv 的运行库 | `resources/libmpv-2.dll` | `make deps`（从上游的 7z 抽出） | 手动删，下次构建重取 |
| 下载缓存：上游的 7z | `.tmp/mpv/` | 同上 | 手动删 |
| 用户数据：`state.json`、登录态 | `%APPDATA%\ALIVE`，开发版 `%APPDATA%\ALIVE Dev`，e2e `%APPDATA%\ALIVE E2E` | 运行时 | 卸载 |
| 日志、崩溃现场 | `%APPDATA%\ALIVE\logs` | 运行时 | 卸载 |

## 打包产物只落 build/

`mygo.json` 的 `out` 定了这个名字，框架再按 `<os>-<arch>/` 分。别在别的目录另建一份、别手动把 exe 拷出来验——要验就验 `build/` 里那个。

`make check` 的最后一项就是 `make build`：它能过，说明应用成包、资源齐全、安装器出得来。打包坏了不该等到打 tag 才发现。

## 构建中断留下的 `mygo_windows_<arch>.syso` 由 `.gitignore` 兜底

`mygo build` 写图标、清单、版本时往主包放一个 `.syso`，正常结束会自己删——`go build -overlay` 管不到它，只能落进包里再收走。只有构建被打断才留得下，`.gitignore` 兜的就是这一条；生成与删除的机制见 `third_party/mygo/cmd/mygo/build.go:621`。

## 开发包落 `.mygo/dev`

`make dev`（`mygo dev`）把整个开发版装进 `.mygo/dev/windows-amd64/`：exe、资源、native 库都在里面。开发版叫 `ALIVE Dev`，identifier 是 `io.github.rongyuio.alive.dev`。它不进库（`/.mygo/` 那条 ignore），换分支不用管它，删了下次重编；装包的机制见 `third_party/mygo/docs/cli.md:124-127`。

## e2e 没有构建产物

`make e2e` 跑的是 `go run`，二进制进 Go 自己的缓存，仓库里什么都不留。证据靠 `mygo-automation screenshot <路径>` 显式写进 `.tmp/e2e/`，不写就什么都没有。

e2e 构建的应用名是 `ALIVE E2E`（`automation_e2e.go`），和 `make dev` 的 `ALIVE Dev` 分开：单实例锁按名字分，两边同时开着时 e2e 才不会把手上的验证让给开发版。

## 上一次中断留下的 socket 不用清

插件自己会接管，`make e2e` 的注释里写着这一条；机制在 `third_party/mygo/docs/plugins/automation.md:46-48`。

## 落盘路径只经 internal/appdir

两个目录的名字由 `mygo.App.Name()` 决定，`internal/appdir` 是唯一算它的地方，位置由 MyGo 的两条 Path 决定：用户数据是 `PathUserData`，日志走 `PathLogs`。

「日志」不能用缓存目录替代：排障时按文档找到的必须是真正在写的那个目录。

`go run` 拿到的名字是 `alive`，和 `ALIVE` 在 Windows 上是同一个文件夹——所以开发构建在启动最早期被改成 `instanceName`（`ALIVE Dev` / e2e 的 `ALIVE E2E`）。**别在别处拼这两个路径**，走 `appdir.User()` / `appdir.Logs()`。

这条由 `make rules-check` 保证：`APPDATA` / `LOCALAPPDATA` / `os.UserConfigDir` / `os.UserCacheDir` 出现在 `internal/appdir` 之外就会红。

## 构建输入：resources/libmpv-2.dll

它是应用运行时读的资源，所以位置只有一个：`resources/`。由 `make deps`
（`go run ./tools/buildkit fetch-mpv`）从上游的 7z 抽出来，两道 sha256 钉在工具里，
产物不入库。`dev` / `e2e` / `build` 发现它不在会自己跑它。

原生库作为资源走 `PathResources`：`mygo build` 拷到 exe 旁边，`mygo dev` 拷进
`.mygo/dev/<os>-<arch>/`，`go run` / `go test` 下它就是仓库的 `resources/`。
运行时不再自己拼路径（以前那套「exe 旁边 → 往上四层仓库」已经删了）。

为什么不是 MyGo 的「native libraries of packages」：那个机制只能吃一个文件的 URL，
而 mpv 只发整个包的——取包、验包、抽单文件只能在我们这头。细节在
[third_party/mpv/README.md](../third_party/mpv/README.md)。

## .gitignore 的判据

每一条 ignore 都必须能指出一个「唯一位置」。指不出来的，说明东西放错了地方——该搬，不该藏。

## 出处

| 规矩 | 一手出处 |
|---|---|
| 打包产物只落 `build/` | `third_party/mygo/docs/distribution.md:21「packages it for each platform in」` |
| 开发包落 `.mygo/dev` | `third_party/mygo/docs/cli.md:126-127「On macOS it is a real app bundle, in」` |
| 开发版叫 `ALIVE Dev`，identifier 是 `io.github.rongyuio.alive.dev` | `third_party/mygo/docs/cli.md:124「The development app is named」` |
| 日志走 `PathLogs` | `third_party/mygo/docs/app.md:296「where to write logs」` |
| 原生库作为资源走 `PathResources` | `third_party/mygo/docs/distribution.md:133「At run time `App.Path(mygo.PathResources)` is where they are」` |
| 构建中断留下的 `mygo_windows_<arch>.syso` 由 `.gitignore` 兜底 | `third_party/mygo/cmd/mygo/build.go:621「go build -overlay does not apply to .syso files」` |
| e2e 没有构建产物 | `Makefile:125「run -tags e2e」` |
| 上一次中断留下的 socket 不用清 | `third_party/mygo/docs/plugins/automation.md:46-48「A socket left at the path by an app that ended without closing it is replaced」` |