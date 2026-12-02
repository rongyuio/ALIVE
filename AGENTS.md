# AGENTS.md

ALIVE 是 Windows 上的直播桌面客户端：界面是 MyGo 的原生 UI（D3D11 自绘，没有 webview），播放是 libmpv 的 DLL 经 purego 加载（没有 cgo）。入口 `main.go`，窗口内容是 `App.Shell`。产品怎么用看 [README.md](README.md)。

这份文件是导航层：每条规矩的正文只在下面指的那一份里写一遍，这里只写触发条件和判据。

## 先读什么

按你手上的事挑一行，挑到了就读那一份，不要凭记忆：

| 你在干什么 | 读哪份 |
|---|---|
| 碰 MyGo 的代码，或要判断「框架允不允许」 | [third_party/mygo/AGENTS.md](third_party/mygo/AGENTS.md) |
| 查框架的细节：某个控件怎么写、布局、渲染、分发 | [third_party/mygo/docs/README.md](third_party/mygo/docs/README.md) |
| 第一次改代码或写测试 | `.agents/skills/mygo-maintenance/SKILL.md` |
| 改 `internal/ui` | [docs/conventions/ui.md](docs/conventions/ui.md) |
| 写测试、跑 e2e | [docs/conventions/testing.md](docs/conventions/testing.md) |
| 碰路径、打包、写日志、动 `.gitignore` | [docs/conventions/artifacts.md](docs/conventions/artifacts.md) |
| 加依赖、动 `third_party`、碰密钥、判断新代码该放哪个包 | [docs/conventions/boundaries.md](docs/conventions/boundaries.md) |
| 提分支、写提交信息、交活 | [docs/conventions/delivery.md](docs/conventions/delivery.md) |
| 打 tag、写更新说明、发布 release | [docs/conventions/release.md](docs/conventions/release.md) |
| review | [CODING_STANDARDS.md](CODING_STANDARDS.md) |
| 开、读、关一个 issue | [docs/agents/issue-tracker.md](docs/agents/issue-tracker.md) |
| 动 triage 标签 | [docs/agents/triage-labels.md](docs/agents/triage-labels.md) |
| 起一个领域词、或要推翻一条既有决定 | [docs/agents/domain.md](docs/agents/domain.md)（`GLOSSARY.md` 按需创建） |

`third_party/mygo` 是本地分支，不是上游原样：升级它（`0.x` 的 minor bump 也算）之前读 [doc/reference/mygo.md](doc/reference/mygo.md)。技能随 CLI 版本走，`make install-skills` 更新 `.agents/skills` 并按它生成 `.claude/skills` 副本——升级时漏了这一步，构建不会红，只有 agent 会读到过期的规矩，所以这件事由 `make skills-check` 盯着。

某个 API 在钉住的版本（见 `go.mod`）里有没有、签名是什么：读 `third_party/mygo/ui/` 的源码或 `go doc`，别按上游文档写。

## 硬线

每次编辑都绑。三条各自有一条命令会红，所以要担心的不是「会不会忘」，是「红了没看见」。

1. **构建值是临时的。** `ui.Element`、`ui.Context`、控件的 `*Parts` 只当参数或返回值：不许进结构体字段、包变量、goroutine。持久的只有三样——应用自己的数据、`ui.Handle`、`ui.Services`。红了的是 `go tool mygo vet .`。
2. **只有 Windows，没有 cgo。** 不为 macOS/Linux 写分支，不 `import "C"`，跨平台调用走 purego。平台分支红了的是 `make rules-check`；cgo 根本编不过，挡住它的是 `make vet`。
3. **交活的判据是 `make check` 绿。** 红了不算干完，也不许把判据放宽到它能过。

## 门

`make check` 挨个跑：`fmt-check`、`vet`、`lint`、`agents-check`、`skills-check`、`rules-check`、`commit-msg`、`test`、`race`、`build`——最后一项是能成包，打包坏了不该等到打 tag 才发现。它和 [.github/workflows/check.yml](.github/workflows/check.yml) 逐 step 对应，改一边就同步另一边。

判据只写在这些工具里，别处不再写第二份：分叉的症状是「本地过了，CI 红」。哪条工具管哪件事，review 时看 [CODING_STANDARDS.md](CODING_STANDARDS.md) 那张表。

命令不用背，`make help` 是菜单。

## 出处

这张表和上面每条规矩是一对：改一条规矩 = 改它所在的那段正文 + 改这里对应的一行。走散 `make agents-check` 就跑红。

| 正文里的规矩 | 一手出处 |
|---|---|
| 构建值是临时的 | `third_party/mygo/docs/ui/views.md:12「Each ui.Element value belongs to one build pass.」` |
| 不许进结构体字段、包变量、goroutine | `third_party/mygo/docs/ui/views.md:18「Keep build values out of app state and background work.」` |
| 持久的只有三样 | `third_party/mygo/docs/ui/migration.md:99「Store ui.Handle instead of an element」` |
| 只有 Windows | `tools/rulescheck/rules.go:100「只有 Windows 是目标平台：我们的代码里不留别的平台的分支」` |
| 没有 cgo | `README.md:10「无 cgo，无 webview」` |
| 交活的判据是 `make check` 绿 | `Makefile:155「check: fmt-check vet lint agents-check skills-check rules-check commit-msg test race build」` |
| 判据只写在这些工具里 | `Makefile:15-16「判据不在这里发明：gofmt 的检查域在 tools/gofmtcheck」` |
| 技能随 CLI 版本走 | `tools/skillscheck/main.go:3「技能跟着 CLI 版本走」` |
| 命令不用背，`make help` 是菜单 | `Makefile:1「所有门都在这里，make help 是菜单」` |
