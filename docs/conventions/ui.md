# UI 规矩

改 `internal/ui` 之前读这份。它只装**本项目自己定**的东西——MyGo 框架的 UI 规则不在这里，也不在仓库任何角落复制一份：一手来源是 `.agents/skills/mygo-maintenance/SKILL.md` 与 `third_party/mygo/docs/ui/`，入口在 `AGENTS.md` 的「先读什么」。照抄一份进仓库，CLI 升级技能时两份就会打架。

## 视觉令牌只有一个来源

颜色、字号、圆角、间距、动效都来自 `internal/theme`。`internal/ui` 里不写颜色字面量——十六进制值和 `color.RGBA{}` 都算。换主题时应该只改 `internal/theme`，不该去 grep 颜色值。

这条由 `make rules-check` 保证，判据写窄了：跳过测试文件、跳过注释行，`danmu_badge.go` 里的平台配色表是**数据**不是令牌，明确排除。

## 协议代码不进 internal/ui

平台细节改动频繁，界面代码不该跟着改。`internal/ui` 可以消费 `internal/live` 的类型，但不实现协议——请求、解析、签名、重试都不在这里。

## 错误要能分类

`ErrUnsupported`（这一条流解不了）、`ErrBlocked`（风控）、`ErrAuth`（登录态）是三种不同的终态，上层的处理也应当不同。用户可见的失败是**状态**，不是日志：界面能显示的东西，不要只让它出现在日志里。

## internal/playback 是薄壳

这一层只做 headers、尺寸、alpha。真正的播放全在 mpv 里；往这层加逻辑之前，先问它是不是该变成一个 mpv 参数。

## Onevra 组件的三条机制约束

换面只能走 `Material`；按钮的 hover 在构造期定稿；尺寸锚在主题上。这三条都踩过。「明明有对应组件却留着自绘」的清单在 `doc/reference/onevra.md`——动任何 Onevra 控件之前先读它。

## 一间房的元数据只认一个写入口

房间的展示元数据（昵称、标题、封面、背景图、头像、人气）在**三个地方各存一份**，读者不同：`roomSession.room`（播放页读它画黑边底）、观测墙记录（墙格重建时拿它建会话）、关注记录（冷启动和关注页读它）。

三份必须说同一件事，所以只有两档写：

- **补空**：某个入口顺手把手里的记录塞进来时，只填空字段（`foldRoom(..., roomFillEmpty)`）。搜索框按房间号打开时连昵称都是占位，它不许覆盖已有值。
- **覆盖**：只有平台自己回的那一份（`RoomInfo` / 起播的 `Stream`）才配（`applyRoomMeta` / `roomOverwrite`）。

加一个展示字段时，四个地方一起改：`Streamer`、`live.Room` 的搬运、两处落盘记录（`FollowRecord` / `watchRecord`）、以及 `foldRoom` 与 `patchFollowFrom`。漏一处，症状就不是「少一个字段」，而是**同一间房从不同入口进去长得不一样**——从观测墙点开的播放页永远退回封面做黑边底，就是这么来的。

## 出处

| 规矩 | 一手出处 |
|---|---|
| 视觉令牌只有一个来源 | `internal/theme/theme.go:1「Package theme 是全部视觉令牌的唯一来源」` |
| 协议代码不进 internal/ui | `internal/live/README.md:29「协议代码不进 internal/ui。」` |
| 错误要能分类 | `internal/playback/engine.go:33「ErrUnsupported —— 这一条流解不了」` |
| internal/playback 是薄壳 | `internal/playback/README.md:3「这一层是薄壳：真正的播放全在 mpv 里」` |
| 一间房的元数据只认一个写入口 | `internal/ui/watch_media.go:452「applyRoomMeta 把平台刚回的这份房间元数据交给所有还在手上的那一间」` |
