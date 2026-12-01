# third_party/mpv

libmpv 的 Windows 头文件，以及运行库的来源记录。运行库本身不在这个目录里——它是应用的资源，见下面。

## 运行库从哪来

`libmpv-2.dll` 不入库（116MB），也不由我们自己发布：它由
`go run ./tools/buildkit fetch-mpv`（`make deps`）从**上游的包**里抽出来，直落
`resources/libmpv-2.dll`：

- 包：`shinchiro/mpv-winbuild-cmake` 的 `mpv-dev-x86_64-20261111-git-bcde6b93cc.7z`
  - 地址：https://github.com/shinchiro/mpv-winbuild-cmake/releases/download/20261111/mpv-dev-x86_64-20261111-git-bcde6b93cc.7z
  - 包 sha256：`273c079b11ea5575822f972756f4c9a71149a5c10130353abeb8586738938452`
  - 包 30MB；里面只抽运行库：`libmpv-2.dll` 121,789,952 字节，
    sha256 `88504ee5560942a955405e99dfb5971368e4cf851321f36565bf2a667271db1b`
- 两道哈希都钉在 `tools/buildkit` 的 `fetch_mpv.go` 里（不是 Makefile：CI 没有
  make，两边要能调同一条命令）。改任一个都要同时改这一页。
- 抽出来的文件是**应用资源**：`mygo build` 拷到 exe 旁边，`mygo dev` 拷进
  `.mygo/dev/<os>-<arch>/`，`go run` / `go test` 下 `PathResources` 就是仓库的
  `resources/`。运行时只有一处判断：`internal/playback` 的 `libraryPath` 读
  `mygo.App.Path(mygo.PathResources)`。

### 为什么不是 `mygo-plugin.json`

MyGo 给「包要的原生库」准备了那个机制：声明 url + sha256，CLI 取到用户缓存再装进
资源。它在这里用不上，原因是两边对不上：

- mpv 官方**不发** Windows 二进制；
- 第三方构建（shinchiro 等）只发整个 `.7z`；
- 而 `mygo-plugin.json` 只能吃「一个文件 + sha256」，`fetchNative` 是直接下载、
  不拆包（`native_swift.go` 才是拆 `.tar.gz` 的那条，只服务 macOS 的 Swift 框架）。

所以要么我们把 DLL 单发一份到自己的 release（多一次转手、并且还得躲开
`releases/latest`），要么在构建前从上游抽一次。选后者：一个上游、两道哈希、没有
中间资产。

顺带记一笔：v0.10.0 的 `internal/download` 把下载上限写成 64 MiB，上游
`0156e440`（#2311）改成了 2 GiB。我们不走那条路，所以 fork 里不需要这个修改。

## 头文件

- `include/mpv/render_d3d11.h`：**2026-11-23 从上游 master 补的**，D3D11 渲染
  后端（`MPV_RENDER_API_TYPE_D3D11`）的参数结构体只在这个头里。原包里没有它，
  靠记忆猜字段顺序写出过一版实现——结构体只有一个字段，猜错不影响偏移，但
  猜本身不该发生。
- `include/mpv/*.h`：只作参考。绑定走 purego 的 `RegisterFunc`，不需要编译期头文件，
  但这些头文件是 `MPV_RENDER_PARAM_*` 那些常量与类型定义唯一的权威来源，读文档比猜参数快
- 客户端 API v2（mpv 0.35+），`engine.go` 里会校验 `mpv_client_api_version()>>16 == 2`

## 为什么是运行时加载而不是 cgo 链接

链接期依赖意味着 DLL 缺失时进程起不来，一行 Go 代码都跑不到。运行时加载则可以
让它失败在这一路：上层看到 `ErrUnsupported`，回退 relay，应用照常启动。

副作用是播放层不需要 CGO，`CGO_ENABLED=0` 能编译、能交叉编译，构建机也不需要 gcc。

## 升级

换版本要同时换三样，缺一样就会「本机能跑、别人装不上」：

1. 改 `tools/buildkit/fetch_mpv.go` 里的 `mpvURL`、`mpvArchiveSHA`、`mpvDLLSHA`；
2. 换 `include/`；
3. 在本机用真实流跑一轮：首帧、音频连续、CPU 转换的 alpha（做法见
   [internal/playback/README.md](../../internal/playback/README.md) 的「测试」一节，
   手动探针不进仓库），再跑 `make deps` 确认两道哈希都对。

不同版本的 `MPV_RENDER_PARAM_*` 枚举与选项组可能变化；`newNative` 里对调优选项采用了
「设不上就忽略」的策略，正是为此。
