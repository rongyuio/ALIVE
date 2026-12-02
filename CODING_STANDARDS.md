# Coding Standards

这份是 **review 时**读的，不是实现时读的。实现面要读的东西在 `AGENTS.md` 的「先读什么」和它的分支指针里——实现者的上下文最贵，不该背标准。

## 已经由工具保证的，不要写成 review 意见

| 保证的事 | 谁在保证 |
|---|---|
| 格式与 import 形状 | `tools/gofmtcheck`（`make fmt-check`） |
| 构建值逃逸（`ui.Element` / `ui.Context` / `*Parts` 进结构体、包变量、goroutine） | `go tool mygo vet .` |
| 颜色字面量、反向依赖、`import "C"`、darwin/linux 分支、落盘路径、测试里的 `time.Sleep`、密钥形态、仓库自有代码里不再有 PowerShell、取具体引擎只许 `playbackEngineOf` 一处、界面不给元素挂 `Match`、那台「等第二拍」的换路由机器不许回来、切分区页签必须经 `OnClick` 推迟 | `make rules-check` |
| 规矩文档的路径与出处、`make help` 与目标集一致 | `make agents-check` |
| `.agents/skills` 与钉住的 MyGo CLI 写出来的一致，且 `.claude/skills` 指针由它生成、逐字节一致 | `make skills-check` |
| 能成包：资源齐全（含 libmpv 的运行库）、安装器与 `install.ps1` / `SHA256SUMS` 出得来 | `make build`（`make check` 的最后一项） |
| lint 规则 | `make lint` |

工具已经红的，review 不重复报。工具管不到、而人眼能看出违反的，才算**硬违规**。

## 判断题（写进报告时标注为判断题）

- 命名是否说得清它在做什么；说不清，多半是设计含糊。测试文件同样算在内：按**被测对象**命名（`state_test.go`、`category_bar_test.go`），不按批次、审计轮次或工单编号命名
- 一个改动是否横跨了本该分开的几件事
- 注释密度：只有代码说不清的地方才配得上注释
- 是否只测外部行为，而不是测实现细节
- 是否与周边风格一致——不一致要看是遗留还是走偏
- 平台细节、协议细节有没有漏进不该在的层
- 换掉一个已经在工作的实现之前，先用一条命令证明替代方案能承载真实输入：尺寸、格式、权限、平台。文档看不出机制的上限，跑一次能——本轮把 libmpv 改成「声明式原生库」时，那个机制只吃单个文件的 URL，而 mpv 只发整个 `.7z`；等跑冷构建才发现，已经晚了一个往返

## 本仓库的硬违规（工具之外）

- 协议代码进了 `internal/ui`：实现协议本身（请求、解析、签名、重试），而不是消费类型
- `internal/playback` 里出现 headers / 尺寸 / alpha 之外的逻辑
- 用户可见的失败只写进日志，界面拿不到状态
- 新增依赖没有在 issue 里显式批准

## 细则在哪

UI、测试、产物与落盘、边界、提交与交付、发版 → `docs/conventions/` 下那几份文档。MyGo 框架的 UI 规则 → 官方技能 `.agents/skills/mygo-maintenance/SKILL.md`，本仓库不复制。
