# 播放页

点卡片进来的那一页。控制条、弹幕、全屏都在这儿。

## Sub-features

- `播放画面（双击全屏）`：视频区域，双击切全屏。
- 控制条：`暂停`、`重新加载`、`静音`、`音量` 滑块（`[slider]`，0–100，`[text] "100%"` 跟着它）、`线路`（显示当前线路名，如「主线」）。
- 弹幕：`关闭弹幕`、`弹幕设置`、`弹幕屏蔽`、`展开弹幕`。
- 播放器形态：`小窗播放`、`窗口全屏`、`全屏`。
- `收起播放页`：回到进来那一页。
- 失败态：画面中央 `平台没有返回可播放的清晰度`／`可以在控制条切换线路后重试` 加一个 `重试` 按钮。

## How to get to it (user POV)

首页任意一张直播间卡片，或关注页列表里的一项。

## Driving it with mygo-automation

```sh
mygo-automation snapshot -i | head -40      # 找 @eN [group] "直播间:<主播名>"
mygo-automation press @e33 --settle --timeout 3s
mygo-automation wait --text "播放画面"
mygo-automation snapshot | head -40         # 弹幕是一条条 [text]，如 @e121 "哈哈哈哈哈"
mygo-automation screenshot .tmp/e2e/player.png
```

判据：`[group] "播放画面（双击全屏）"` 出现，下面挂着控制条那批元素；全树里能看到弹幕文本节点。

## Gotchas

- mock 下不起播放器，画面停在封面，所以会显示「平台没有返回可播放的清晰度」。这是 `ALIVE_MOCK=danmu` 的预期状态，不是回归。
- 真画面要 `make e2e`（不带 mock），那需要真网络和登录态，不可复现，别写成判据。
- 这一页每帧都在变，`--settle` 必然等到超时并打 warning。永远配 `--timeout 3s` 加 `wait --text`。
