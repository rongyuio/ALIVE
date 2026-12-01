# third_party/mpv

libmpv 的 Windows 运行库与头文件，供 `github.com/egoist/mygo/plugins/video` 在运行时
`LoadLibrary` 绑定。

## 运行库从哪来

`libmpv-2.dll` **不在仓库里**（121MB），也不是某条 `make` 目标取回来的：它是
「`internal/playback` 这个包要的原生库」，声明在
[`internal/playback/mygo-plugin.json`](../../internal/playback/mygo-plugin.json)。

- `mygo build` / `mygo dev` 读那份声明，按 sha256 取进
  `%LOCALAPPDATA%\mygo\natives\<sha256>\`，校验后装进应用资源顶层（和 exe 并排），
  Windows 上跟着应用一起签名。
- 运行时 `ffi` 按同一份声明找文件，顺序是 `MYGO_NATIVE_MPV` → 应用资源 →
  exe 旁边 → 开发态 `.mygo/native` → 用户缓存。
- 机制的一手说明：`third_party/mygo/docs/distribution.md` 的
  「Native libraries of packages」。

发布位置是 ALIVE 仓库的一个 release：

```
https://github.com/rongyuio/ALIVE/releases/download/libmpv-20261111/libmpv-2.dll
```

**那个 release 必须是 prerelease。** 客户端的更新源是
`releases/latest/download/update-windows-amd64.json`；一个普通 release 一旦晚于
`v*` 发布，就会变成仓库的 latest，已装的客户端即刻 404。prerelease 不进 latest，
文件照样能按 tag 直接下载。

## 这一份是什么

- 来源：`shinchiro/mpv-winbuild-cmake` 的 `mpv-dev-x86_64-20261111-git-bcde6b93cc.7z`
  - 地址：https://github.com/shinchiro/mpv-winbuild-cmake/releases/download/20261111/mpv-dev-x86_64-20261111-git-bcde6b93cc.7z
  - 包 sha256：`273c079b11ea5575822f972756f4c9a71149a5c10130353abeb8586738938452`
  - 包 30MB，解出来只有 `libmpv-2.dll` 是运行时要的（121MB，
    sha256 `88504ee5560942a955405e99dfb5971368e4cf851321f36565bf2a667271db1b`）
- `include/mpv/render_d3d11.h`：**2026-11-23 从上游 master 补的**，D3D11 渲染
  后端（`MPV_RENDER_API_TYPE_D3D11`）的参数结构体只在这个头里。原包里没有它，
  靠记忆猜字段顺序写出过一版实现——结构体只有一个字段，猜错不影响偏移，但
  猜本身不该发生。
- `include/mpv/*.h`：只作参考。绑定走 purego 的 `RegisterFunc`，不需要编译期头文件，
  但这些头文件是 `MPV_RENDER_PARAM_*` 那些常量与类型定义唯一的权威来源，读文档比猜参数快
- 客户端 API v2（mpv 0.35+），`engine.go` 里会校验 `mpv_client_api_version()>>16 == 2`

先前的办法是把 DLL 取到 `third_party/mpv/bin/`（旧版 `make deps` + 自写取件工具）。那份副本已经删掉：源码树里不该有可再生成的二进制，而且它让 `go run` / `go test` / CI 各靠一条路径去猜。现在只有一条路：manifest → 用户缓存 → 应用资源。

下载上限归 mygo 的 `internal/download` 管（2 GiB）。盯住的 v0.10.0 原本是 64 MiB，会把这份 121MB 的库截断、然后报一句 sha256 不符——那一版的修已经拿进 fork，记在 `doc/reference/mygo.md` 的 E 组。

## 为什么是运行时加载而不是 cgo 链接

链接期依赖意味着 DLL 缺失时进程起不来，一行 Go 代码都跑不到。运行时加载则可以
让它失败在这一路：上层看到 `ErrUnsupported`，回退 relay，应用照常启动。

副作用是播放层不需要 CGO，`CGO_ENABLED=0` 能编译、能交叉编译，构建机也不需要 gcc。

## 升级 libmpv

换版本要同时换三样，缺一样就会「本机能跑、别人装不上」：

1. 把新的 `libmpv-2.dll` 传到一个**新的 prerelease**，tag 形如 `libmpv-<构建日期>`；
2. 改 `internal/playback/mygo-plugin.json` 的 `url` 与 `sha256`（`release` 一起改）；
3. 换 `include/`，并在本机跑一遍 `doc/reference/measurements.md` 的首帧对照。

不同版本的 `MPV_RENDER_PARAM_*` 枚举与选项组可能变化；`newNative` 里对调优选项采用了
「设不上就忽略」的策略，正是为此。