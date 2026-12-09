# 功能地图

每个用户能碰到的功能一份，四段固定：Sub-features、How to get to it (user POV)、Driving it with mygo-automation、Gotchas。

一个功能一份的目的：后来的人（或 agent）不用从零摸元素树，也不必把整棵树塞进上下文。

| 功能 | 入口 | 文件 |
|---|---|---|
| 首页推荐流 | 启动即到 | [home.md](home.md) |
| 播放页 | 首页任意直播间卡片 | [player.md](player.md) |
| 关注页 | 顶栏最左「关注」 | [follows.md](follows.md) |
| 搜索浮层 | 首页顶栏「搜索」 | [search.md](search.md) |

要跑这些驱动命令，先读 `../SKILL.md` 的 Launch 与 Doctor：没有那个 socket，所有命令都报 `cannot reach the app`。

`make e2e` 不带 mock，是真网络；本目录所有判据都假定 `-tags e2e,mock` 加 `ALIVE_MOCK=danmu` 起的那份。
