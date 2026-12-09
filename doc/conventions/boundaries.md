# 边界

不确定该不该做的时候读这份。这里的每一条都是「别」，因为每一条都对应一次踩过的坑。

## 新代码进对应的域

对应的域：入口与生命周期在根包；四平台协议在 `internal/live`；mpv 薄壳在 `internal/playback`；界面在 `internal/ui`；视觉令牌在 `internal/theme`；图片加载与缓存在 `internal/images`；落盘根目录在 `internal/appdir`；构建信息在 `internal/buildinfo`；观测逻辑在 `internal/watch`；诊断事件语言在 `internal/diag`；日志、指标、脱敏导出、卡死观察在 `internal/applog`、`internal/metrics`、`internal/support`、`internal/hang`。**「悲鸣观测」这种专有名词的边界，读那个包的 README，不要凭包名猜。**

说不清该放哪，说明这个域还没有名字——先去问，别硬塞。

## 依赖只朝一个方向

`main.go` → `internal/ui` → 其余的 `internal/*` 与 `mygo/*`。反过来一个都不许。

这条由 `make rules-check` 保证：`internal/*` 里出现 `alive/internal/ui` 就会红。

## 别改 third_party/mygo 的补丁而不知道自己在改什么

先读 `doc/reference/mygo.md`——它逐组列了本地改了什么、为什么、升级时怎么办。「改了哪些文件」那个数字只在那份文档里，这儿不抄一份。升级 MyGo（`0.x` 的 minor bump 也算）时按它逐组核对，并读 `third_party/mygo/docs/ui/migration.md`。

`go tool mygo migrate-ui .` 在 `third_party` 里列出的上游文件是上游的账，别顺手修——清单与数字在 `doc/reference/mygo.md` 的「上游自己的债」一节。

## 别引依赖来解决框架已有的问题

先看 `third_party/mygo/ui/` 有没有现成控件。新增依赖要在 issue 里显式批准，不在 review 里补。

## 别把现有写法当范本

照着抄之前先看它合不合这些规矩。仓库里带着历史遗留，改到哪改对哪。

## 密钥不进日志、截图、诊断包

cookie、token、签名都不进。诊断包只打包已经脱敏的产物——它绝不读取 `state.json` 或登录态文件。密钥形态（`sk-`、`ghp_`、私钥块、`Bearer …`）由 `make rules-check` 扫。

## 只有 Windows 是目标平台

别为 macOS/Linux 写分支，也别引 cgo。平台分支由 `make rules-check` 保证：构建约束、`runtime.GOOS` 的比较、`switch` 里的字符串分支，三种形态都算。

挡住 `import "C"` 的不是它，是编译器：没有 C 工具链，`make vet` / `make build` 直接编不过。所以 cgo 不需要一条判据，它不需要人去记得。

## 构建动作写在 Go 里，不写 PowerShell

仓库自有代码里不再有 PowerShell：构建动作在 `tools/buildkit` 的子命令里，Makefile 只做一行薄封装。`third_party/` 是上游、`build/` 与 `.tmp/` 是产物，都不归这条管。注释里讲历史不算违规——那是教材。

这条由 `make rules-check` 保证：`.ps1` 脚本出现即红，Makefile 的 recipe 行里出现 PowerShell 语法也会红。

## 出处

| 规矩 | 一手出处 |
|---|---|
| 诊断包只打包已经脱敏的产物 | `internal/support/bundle.go:3「它只打包已经脱敏的产物，绝不读取 state.json 或登录态文件」` |
| 构建动作写在 Go 里 | `tools/rulescheck/rules.go:330「checkNoPowerShell：仓库自有代码里不再有 PowerShell 实现」` |
