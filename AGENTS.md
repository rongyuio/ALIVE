# AGENTS.md

ALIVE 是 Windows 上的直播桌面客户端：界面是 MyGo 的原生 UI（D3D11 自绘，没有 webview），播放是 libmpv 的 DLL 经 purego 加载（没有 cgo）。入口 `main.go`，窗口内容是 `App.Shell`。产品怎么用看 [README.md](README.md)；这份文件只管「把活干对」——**它是导航层，不是规矩全集**，正文在下面指的地方。

## 先读什么

动手前按需读，不要凭记忆：

- [third_party/mygo/AGENTS.md](third_party/mygo/AGENTS.md) —— 框架的硬规则：无 cgo、线程模型、purego 回调、只为用到的功能付费。动任何 UI 代码前先读它。
- `.agents/skills/mygo-maintenance/SKILL.md` —— MyGo 官方给应用维护者的技能（生命周期、身份、线程、测试、验证）。**改代码或写测试前先读它。** 技能随 CLI 版本走，`go tool mygo install-skills .` 更新。
- [doc/reference/onevra.md](doc/reference/onevra.md) —— 组件库换过来了什么、哪些地方明明有对应组件却留着自绘，以及三条踩过的机制约束。**动 `internal/ui` 里任何 Onevra 控件之前先读它。**
- `third_party/mygo/docs/ui/views.md` —— 构建生命周期、事件、Key、跨 goroutine。
- `third_party/mygo/docs/ui/migration.md` —— 只在升级 MyGo 时读，`0.x` 的 minor bump 也算升级。
- `third_party/mygo/docs/ui/testing.md` —— Tester。真窗口 e2e 看 `third_party/mygo/docs/plugins/automation.md`。
- 某个 API 在钉住的版本（见 `go.mod`）里存不存在、签名是什么：读 `third_party/mygo/ui/` 源码或 `go doc`。

**`third_party/mygo` 不是上游原样。** 它被改过：5 个文件改、20 个文件新增。逐文件的原因和升级办法在 [doc/reference/mygo.md](doc/reference/mygo.md)。

## 硬线

这四条每次编辑都要绑，并且各自已经有东西在保证它——不要把「会不会忘」当成风险，把「哪条命令会红」当成判据。

1. **无 cgo，只有 Windows 是目标平台。** 别为 macOS/Linux 写分支。（`make rules-check` 保证）
2. **构建值是临时的。** `ui.Element`、`ui.Context`、各控件的 `*Parts` 只能当参数或返回值——不许进结构体字段、包变量、goroutine；持久的只有三样：应用自己的数据、`ui.Handle`、`ui.Services`。（`go tool mygo vet .` 保证）
3. **判据只写一处。** gofmt 在 `tools/gofmtcheck`；可机械化的规矩在 `tools/rulescheck`；路径、出处与 `make help` 在 `tools/agentscheck`。别在别处另写一份——分叉的表现是「本地过了，CI 红」。
4. **提交前跑 `make check`。** 它和 [.github/workflows/check.yml](.github/workflows/check.yml) 逐 step 对应，改一边就同步另一边。

## 去哪读

按你正在做的事挑一条。读到那份文档，那一类的全部细则就在里面：

- 改 `internal/ui` → `docs/conventions/ui.md`（视觉令牌、协议层、错误分类、播放薄壳、Onevra 的三条机制约束）
- 写测试、跑 e2e → `docs/conventions/testing.md`
- 打包、碰路径、写日志、动 `.gitignore` → `docs/conventions/artifacts.md`
- 动 `third_party`、加依赖、碰密钥、判断新代码该放哪个包 → `docs/conventions/boundaries.md`
- 提分支、写提交信息、交活 → `docs/conventions/delivery.md`
- 打 tag、写更新说明、发布 release → `docs/conventions/release.md`（说明只有一份，就在 `CHANGELOG.md`；发布是人看一眼之后的动作）
- 做 review → `CODING_STANDARDS.md`（哪些算硬违规、哪些是判断题、哪些已经被工具保证）

**元规矩：改一条规矩 = 改它所在的那份文件 + 它旁边那张出处表。** 表和正文走散，`make agents-check` 就跑红。

## Agent skills

### Issue tracker

GitHub issues, via `gh`. Read before filing, reading, blocking, or closing a ticket. See `docs/agents/issue-tracker.md`.

### Triage labels

Five roles, one label each, all already on the repo — apply, never create. Read before touching a triage label. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root glossary, root ADR directory. Read before naming a domain concept or overriding a decision. See `docs/agents/domain.md`.

## 出处

这份文件自己那几条的一手来源。其余规矩的出处跟着它们各自的家走，`make agents-check` 对整个集合逐行验。

| 正文里的规矩 | 一手出处 |
|---|---|
| 构建值是临时的 | `third_party/mygo/docs/ui/views.md:12「Each ui.Element value belongs to one build pass.」` |
| 不许进结构体字段、包变量、goroutine | `third_party/mygo/docs/ui/views.md:18「Keep build values out of app state and background work.」` |
| 持久的只有三样 | `third_party/mygo/docs/ui/migration.md:99「Store ui.Handle instead of an element」` |
