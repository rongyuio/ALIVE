# AGENTS.md

ALIVE 是 Windows 上的直播桌面客户端：界面是 MyGo 的原生 UI（D3D11 自绘，没有 webview），播放是 libmpv 的 DLL 经 purego 加载（没有 cgo）。入口 `main.go`，窗口内容是 `App.Shell`。

这份文件是导航层：每条规矩的正文只在下面指的那一份里写一遍，这里只写触发条件和判据。

## 先读什么

按你手上的事挑一行，挑到了就读那一份，不要凭记忆：

| 你在干什么 | 读哪份 |
|---|---|
|碰 MyGo 的代码，或要判断「框架允不允许」|[third_party/mygo/AGENTS.md](third_party/mygo/AGENTS.md)|
|正在做 1.0 的界面移植|[doc/reference/mygo-1.0-port.md](doc/reference/mygo-1.0-port.md)|
| 查框架的细节：某个控件怎么写、布局、渲染、分发 | [third_party/mygo/docs/README.md](third_party/mygo/docs/README.md) |
| 第一次改代码或写测试 | `.agents/skills/mygo-skills/SKILL.md`，再按它说的取 `go tool mygo skills get maintenance` |
| 改 `internal/ui` | [doc/conventions/ui.md](doc/conventions/ui.md) |
| 写测试、跑 e2e | [doc/conventions/testing.md](doc/conventions/testing.md) |
| 碰路径、打包、写日志、动 `.gitignore` | [doc/conventions/artifacts.md](doc/conventions/artifacts.md) |
| 加依赖、动 `third_party`、碰密钥、判断新代码该放哪个包 | [doc/conventions/boundaries.md](doc/conventions/boundaries.md) |
| 提分支、写提交信息、交活 | [doc/conventions/delivery.md](doc/conventions/delivery.md) |
| 打 tag、写更新说明、发布 release | [doc/conventions/release.md](doc/conventions/release.md) |
| review | [CODING_STANDARDS.md](CODING_STANDARDS.md) |

`third_party/mygo` 是本地分支，不是上游原样：升级它（`0.x` 的 minor bump 也算）之前读 [doc/reference/mygo.md](doc/reference/mygo.md)。技能随 CLI 版本走：`make install-skills` 更新 `.agents/skills`，`make skills-check` 盯着。

某个 API 在钉住的版本（见 `go.mod`）里有没有、签名是什么：读 `third_party/mygo/ui/` 的源码或 `go doc`，别按上游文档写。

## 硬线

1. `ui.Element`、`ui.Context`、控件的 `*Parts` 只当参数或返回值。持久的只有应用自己的数据和 `ui.Signal`、`.Ref(&el)` 存下的元素；逃逸了 `go tool mygo vet .` 会红。
2. 只有 Windows，没有 cgo。平台分支与 cgo 由 `make rules-check` 盯。
3. 交活的判据是 `make check` 绿。不许把判据放宽到它能过。

## 门

`make check` 跑什么写在 Makefile 的 `check` 目标里，`make help` 是菜单。判据只写在这些工具里，别处不再写第二份。

