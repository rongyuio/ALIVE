# 边界

不确定该不该做的时候读这份。这里的每一条都是「别」，因为每一条都对应一次踩过的坑。

## 新代码进对应的域

对应的域：入口与生命周期在根包；四平台协议在 `internal/live`；mpv 薄壳在 `internal/playback`；界面在 `internal/ui`；视觉令牌在 `internal/theme`；图片加载与缓存在 `internal/images`；落盘根目录在 `internal/appdir`；构建信息在 `internal/buildinfo`；观测逻辑在 `internal/watch`；诊断事件语言在 `internal/diag`；日志、指标、脱敏导出、卡死观察在 `internal/applog`、`internal/metrics`、`internal/support`、`internal/hang`。**「悲鸣观测」这种专有名词的边界，读那个包的 README，不要凭包名猜。**

说不清该放哪，说明这个域还没有名字——先去问，别硬塞。

## 依赖只朝一个方向

`main.go` → `internal/ui` → 其余的 `internal/*` 与 `mygo/*`。

## 别改 third_party/mygo 的补丁而不知道自己在改什么

先读 `doc/reference/mygo.md`——它逐组列了本地改了什么、为什么、升级时怎么办。改到哪几个文件、差了多少行，跑 `make fork-diff` 现算，文档里不抄数字。升级 MyGo（`0.x` 的 minor bump 也算）时按它逐组核对，并读 `third_party/mygo/docs/ui/migration.md`。

`go tool mygo migrate-ui .` 在 `third_party` 里列出的上游文件是上游的账，别顺手修。

## 别引依赖来解决框架已有的问题

先看 `third_party/mygo/ui/` 有没有现成控件。新增依赖要在 issue 里显式批准，不在 review 里补。

## 别把现有写法当范本

照着抄之前先看它合不合这些规矩。仓库里带着历史遗留，改到哪改对哪。

## 密钥不进日志、截图、诊断包

cookie、token、签名都不进。诊断包只打包已经脱敏的产物——它绝不读取 `state.json`（登录态也在里面）。
