# UI 规矩

改 `internal/ui` 之前读这份。它只装**本项目自己定**的东西——MyGo 框架的 UI 规则不在这里，也不在仓库任何角落复制一份：一手来源是 `go tool mygo skills get maintenance`（`.agents/skills/mygo-skills/` 只是入口）与 `third_party/mygo/docs/ui/`，入口在 `AGENTS.md` 的「先读什么」。照抄一份进仓库，CLI 升级技能时两份就会打架。

## 视觉令牌只有一个来源

颜色、字号、圆角、间距、动效都来自 `internal/theme`。换主题只改 `internal/theme`，不该去 grep 颜色值。

## 错误要能分类

`ErrUnsupported`（这一条流解不了）、`ErrBlocked`（风控）、`ErrAuth`（登录态）是三种不同的终态，上层的处理也应当不同。用户可见的失败是**状态**，不是日志：界面能显示的东西，不要只让它出现在日志里。

## internal/playback 是薄壳

这一层只做 headers、尺寸、alpha。真正的播放全在 mpv 里；往这层加逻辑之前，先问它是不是该变成一个 mpv 参数。

## 浮层的「指针唤醒」绑 surface，「是否在窗口」绑窗口根

MyGo 的 `OnHover` / `OnPointerMove` 都是**元素（子树）作用域**：事件沿命中链的祖先分发，没有「窗口级指针位置」这种原语（engine 内部的 `pointerIn` 不外露）。所以「范围」不是写出来的，是**你把 handler 挂在哪**隐式决定的——挂错节点，范围就错，调用点还看不出来。

播放页浮层要两件事，范围不同，必须分开挂：

- **唤醒**（指针动了 → 把藏起来的控件叫回来）绑在承载它的 surface 上，播放页就是画面 `stage` 的 `OnPointerMove`（`internal/ui/player.go` 的 `stage.OnPointerMove` 是唯一唤醒入口）。
- **在场**（指针离开整扇窗口 → 立刻让位）只有窗口根 `root.OnHover` 能做：灵动岛、顶栏是播放页的**兄弟根**，页面级的 hover 会把「挪到岛 / 顶栏」误判成离开窗口。

不要在窗口根上挂 `OnPointerMove` 去驱动某个 surface 的显隐：根覆盖整窗，指针掠过顶栏、灵动岛也会命中，藏好的控件自己冒出来。

症状：看直播时鼠标扫过顶部标题栏（平台 tab / 窗口按钮那块），画面里已经淡出的控件重新浮现。`internal/ui/player_chrome_test.go` 的 `TestPlayerChromeIgnoresPointerOverShellBar` 与 `TestPlayerChromeIgnoresReenterOverShellBar` 盯着这条，把 handler 挪回根上会当场红。

## 一间房的元数据只认一个写入口

房间的展示元数据（昵称、标题、封面、背景图、头像、人气）在**三个地方各存一份**，读者不同：`roomSession.room`（播放页读它画黑边底）、观测墙记录（墙格重建时拿它建会话）、关注记录（冷启动和关注页读它）。

三份必须说同一件事，所以只有两档写：

- **补空**：某个入口顺手把手里的记录塞进来时，只填空字段（`foldRoom(..., roomFillEmpty)`）。搜索框按房间号打开时连昵称都是占位，它不许覆盖已有值。
- **覆盖**：只有平台自己回的那一份（`RoomInfo` / 起播的 `Stream`）才配（`applyRoomMeta` / `roomOverwrite`）。

漏一处展示字段，症状不是「少一个字段」，而是**同一间房从不同入口进去长得不一样**——从观测墙点开的播放页永远退回封面做黑边底，就是这么来的。`internal/ui/metadata_pipeline_test.go` 的 `displayFields` 会把漏的那条路点名。

