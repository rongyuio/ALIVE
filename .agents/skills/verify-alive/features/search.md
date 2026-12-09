# 搜索浮层

首页顶栏「搜索」弹出来的浮层，搜直播间。

## Sub-features

- 一个 `[popup]`，里面是 `[textField] "搜索直播间"`。
- 平台提示行：`B站 · 支持关键词与直播间号，↑↓ 选择，Enter 打开`，跟着当前平台 tab 变。
- 结果列表：输入后出现，↑↓ 选、Enter 打开。

## How to get to it (user POV)

首页顶栏的「搜索」。关注页上没有这个按钮。

## Driving it with mygo-automation

```sh
mygo-automation snapshot -i | head -12      # @e10 [group] "搜索"
mygo-automation press @e10 --settle --timeout 3s
mygo-automation snapshot -i | grep textField   # 拿到「搜索直播间」的 ref
mygo-automation fill @e517 "夜行"
mygo-automation key Enter --settle --timeout 3s
```

判据：`[popup]` 出现，内含 `[textField] "搜索直播间"` 和那行平台提示文本。

## Gotchas

- 关注页上没有「搜索」按钮；ref 对不上就先 snapshot，别硬按。
- Escape 关掉浮层：`key Escape`。
- **结果列表这一段没人走过**：mock 数据层下搜什么、回什么还没人验。第一次跑的人把它的判据补到这里。
