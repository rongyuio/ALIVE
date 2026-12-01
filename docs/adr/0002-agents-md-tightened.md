# AGENTS.md 收紧到可验证的层级

ADR-0001 把 `AGENTS.md` 从 255 行的规则全集降到指针层，但承诺只兑了一半。

它继续留着 5 条重复指针（`doc/reference/onevra.md`、`third_party/mygo/docs/ui/views.md`、
`third_party/mygo/docs/ui/migration.md`、`third_party/mygo/docs/ui/testing.md`、
`third_party/mygo/docs/plugins/automation.md` 五者，各自在 `docs/conventions/` 或技能里还有一条指向同一目标的指针），
一个住在两处的数字（`AGENTS.md` 写「5 个文件改、20 个文件新增」，`docs/conventions/boundaries.md` 写「那 25 个文件」），
一条只在改规矩时才用得上的「硬线」，一张只覆盖 4 条常驻规矩里 1 条的出处表，
和一句关于谁在保证什么的假话：`import "C"` 被写成由 `make rules-check` 保证，
而 `tools/rulescheck` 的 11 条规则里没有它——挡住它的是编译器，`make vet` / `make build` 编不过。

它还抄了 4 条 `third_party/mygo/docs/` 下具体文件的名字，却没给通向那 126 篇的入口。
而 `docs/conventions/ui.md` 已经把「去哪找 MyGo 文档」外包给了它：「入口在 `AGENTS.md` 的「先读什么」」。

现在常驻层是四段：一张按「你在干什么」触发的表（13 行）、3 条硬线、
`## 门`（`make check` 是全集、判据只写一处、`make help` 是菜单）、一张覆盖每条常驻规矩的出处表。
5 条重复指针删掉；4 条具体文件指针换成 1 条 `third_party/mygo/docs/README.md` 目录入口——
覆盖面从 4 篇涨到 126 篇，常驻成本反而降。

**考虑过的另一个选项**：只修不重构——补入口、改假声称、补出处表。被否，因为重复指针和
两处数字不是笔误，是「一个意思有两个家」；这类东西每轮只会再多一条，补丁修不动它。

**后果**：常驻层第一次有了自己的验收判据——每行 `## 硬线` 都能在 `## 出处` 里找到自己那一行。
`agents-check` 只验反方向（表里的左栏得还在正文里），正方向仍然靠人。
`import "C"` 那句改成了「编译器挡」；如果以后给 `rules-check` 加 `checkCgo`，那句话要一起改回「判据挡」，
否则又是一句没人验的声称。
