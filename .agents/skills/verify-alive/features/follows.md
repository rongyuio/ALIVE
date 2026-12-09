# 关注页

顶栏最左那个「关注」。

## Sub-features

- `关注主播`：关注着的主播，`[list]` 里一项一个。
- `订阅分区`：订阅的分区。
- `搜索已关注的主播`：在已关注范围里筛。
- `刷新关注状态`：拉一次最新开播状态。
- 关注筛选：`关注筛选:全部`、`关注筛选:B站`、`关注筛选:斗鱼`、`关注筛选:抖音`、`关注筛选:虎牙`。

## How to get to it (user POV)

顶栏最左的「关注」。

## Driving it with mygo-automation

```sh
mygo-automation snapshot -i | head -10      # @e1 [group] "关注"
mygo-automation press @e1 --settle --timeout 3s
mygo-automation wait --text "关注主播"
```

判据：出现 `关注主播`、`订阅分区`、`搜索已关注的主播`，以及五个 `关注筛选:*`。

## Gotchas

- 这一页**没有**顶栏「搜索」：那个位置换成了「刷新关注状态」。所以顶栏前半段的 refs 整体左移一格，别把首页的号直接拿来按。
- 列表在新数据目录加 mock 下可能为空。空列表不等于坏了，看 `[list]` 在不在。
