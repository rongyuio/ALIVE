package ui

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 路由路径，一个页面一条。订阅分区不是独立页面：它是关注页的一级分区。
const (
	routeHome    = "/"
	routeFollows = "/follows"
	routePlayer  = "/player"
)

// Subscription 是「订阅分区」那一级上的一枚 chip 的数据。
type Subscription struct {
	PlatformID string `json:"platformId"` // 平台 id（douyu / huya / douyin / bilibili），用于匹配
	Platform   string `json:"platform"`   // 2 字平台名，显示在 chip 左侧的小标签里
	Group      string `json:"group"`      // 一级分区
	Name       string `json:"name"`       // 二级分区
	// CategoryID 是二级分区的接口 id：拉这个分区的房间列表要用它。
	// 这之前存下来的订阅没有这个字段，加载后会按「平台+分组名+分区名」回填。
	CategoryID string `json:"categoryId,omitempty"`
}

// subChip 是订阅分区这一级上的一枚 chip：一个分区，加上订阅了它的平台。
//
// 主体是分区而不是平台：同一个分区被几家同时订阅时仍然只有一枚 chip，
// 平台退成 chip 里的成员标签。这样「鸣潮」不会在条上出现两三次。
type subChip struct {
	Name string
	// Subs 是订阅了这个分区的平台，按顶栏平台顺序排好
	Subs []Subscription
}

// subChipKey 是 chip 的身份：只看分区名。
//
// 不能把一级分组算进去：同一个分区在各平台的分组名并不一致。实测
// 「鸣潮」在 B 站归「手游」、在斗鱼归「手游休闲」，按分组聚合会让它们
// 永远合不到一起，正好把要解决的问题留着。
//
// 代价：同一平台若在两个分组下各有一个同名分区，会被合成一枚（成员
// 去重时只留第一个）。这种情形在真实数据里没出现过，而且用户看到的是
// 同一行直播间，混在一起也不比分开更难理解。
func subChipKey(name string) string { return name }

// subChips 把 a.Subs 聚合成 chip：同名的订阅合并成一枚，chip 里一家平台
// 只算一次（分组名各平台不一致，见 subChipKey）。
//
// 顺序按首次出现的先后，不按名字排——否则订阅 / 取消一次，整条 chip
// 就会重新洗牌，用户找不到刚才点的那枚。
func (a *App) subChips() []subChip {
	out := make([]subChip, 0, len(a.getSubs()))
	index := make(map[string]int, len(a.getSubs()))
	for _, s := range a.getSubs() {
		key := subChipKey(s.Name)
		if i, ok := index[key]; ok {
			// 同一平台的同一分区可能分别订阅在两个分组下（分组名各平台不
			// 一致，见 subChipKey）。chip 上一家只出现一次，先来的那枚留下，
			// 否则条上会有两枚一模一样的平台胶囊。
			if !chipHasPlatform(out[i], s.PlatformID) {
				out[i].Subs = append(out[i].Subs, s)
			}
			continue
		}
		index[key] = len(out)
		out = append(out, subChip{Name: s.Name, Subs: []Subscription{s}})
	}
	for i := range out {
		out[i].sortByPlatformOrder(a.getPlatformOrder())
	}
	return out
}

// chipHasPlatform 报告 chip 里是否已经有这家平台。
func chipHasPlatform(c subChip, platformID string) bool {
	for _, s := range c.Subs {
		if s.PlatformID == platformID {
			return true
		}
	}
	return false
}

// sortByPlatformOrder 把成员按顶栏平台顺序排。
//
// 这条顺序有两层含义：菜单里从上到下的平台，以及默认先显示哪一家。
// 不认识的平台排在最后，保持相对顺序。
func (c *subChip) sortByPlatformOrder(order []string) {
	rank := make(map[string]int, len(order)+1)
	for i, id := range order {
		rank[id] = i
	}
	at := func(id string) int {
		if i, ok := rank[id]; ok {
			return i
		}
		return len(order)
	}
	sort.SliceStable(c.Subs, func(i, j int) bool {
		return at(c.Subs[i].PlatformID) < at(c.Subs[j].PlatformID)
	})
}

// activeSub 是这枚 chip 当前显示哪一家的房间。
//
// 默认取成员里的第一枚（也就是顶栏顺序最靠前的那家）；用户在菜单里切过
// 就记住他的选择。记忆只在本进程内，不落盘。
func (a *App) activeSub(chip subChip) Subscription {
	if id := a.activeSubPlatform(chip); id != "" {
		for _, s := range chip.Subs {
			if s.PlatformID == id {
				return s
			}
		}
	}
	return chip.Subs[0]
}

// subActiveVersion 是 subActive 的版本信号：这一行、每枚 chip 的实底胶囊
// 与「取消订阅」都读它。map 是普通字段，不通知任何订阅者；版本信号让
// 读的地方（样式闭包、DynamicOn 键）跟着换代。
func (a *App) subActiveVersion() *ui.Signal[int] {
	if a.subActiveVer == nil {
		a.subActiveVer = ui.NewSignal(0)
	}
	return a.subActiveVer
}

// setSubActive 是 subActive 的唯一写口：改完 map 再升版本。
func (a *App) setSubActive(key, platformID string) {
	a.subActive[key] = platformID
	a.subActiveVersion().Update(func(v int) int { return v + 1 })
}

// removeSubActive 删一家；只有真的删掉了才升版本。
func (a *App) removeSubActive(key, platformID string) {
	if a.subActive[key] != platformID {
		return
	}
	delete(a.subActive, key)
	a.subActiveVersion().Update(func(v int) int { return v + 1 })
}

// activeSubPlatform 是这枚 chip 当前活动平台的 id：读版本信号，在样式闭包
// 或键函数里调用才会订阅，map 一变就重算。
func (a *App) activeSubPlatform(chip subChip) string {
	a.subActiveVersion().Get()
	return a.subActive[subChipKey(chip.Name)]
}

// subIndex 返回一条订阅在 a.Subs 里的下标，找不到返回 -1。
//
// 按「平台 + 分区名」认人，不比 Group：同一个分区在各平台的分组名
// 本来就不一致（B 站「手游」/ 斗鱼「手游休闲」），带上 Group 反而
// 会让同一条订阅匹配不上自己。
func (a *App) subIndex(s Subscription) int {
	for i, cur := range a.getSubs() {
		if cur.PlatformID == s.PlatformID && cur.Name == s.Name {
			return i
		}
	}
	return -1
}

// subscribeRow 是「订阅分区」的二级分级：每个分区一枚 chip。
//
// chip 里是「分区名 + 订阅了它的平台」。胶囊本身就是切换平台的按钮：
// hover 时按 macOS Dock 的手感放大（Scale 会一起放大命中区域，所以放大
// 之后更好点，不会点歪），点击即切到那一家的房间。
//
// 取消订阅放在这一行最右侧，和首页分区栏的「＋订阅分区」同一个位置、
// 同一套按钮语言。
func (a *App) subscribeRow() {
	// 订阅集合住在 subs 信号上（订阅、取消、导入都走 setSubs）：按订阅
	// 指纹换代，chip 条和右侧「取消订阅」才不会停在旧的一份上。
	ui.DynamicOn(func() uint64 { return subsSig(a.getSubs()) }, func(uint64) {
		a.subscribeRowBody()
	})
}

// subscribeRowBody 按当前订阅集合建一行 chip。
func (a *App) subscribeRowBody() {
	// 空订阅不画任何东西：这一行是二级分级，没有分级就没有行。说明由
	// 内容区的空态承担（subscribeEmpty）——两处各说一遍同一句话，用户读到
	// 的第一条还是个只占一行、下面立刻重复的横条。
	//
	// 这一行按订阅指纹换代（subscribeRow 的 DynamicOn），这里取当下值建一次。
	subs := ui.Untrack(a.getSubs)
	if len(subs) == 0 {
		return
	}
	chips := ui.Untrack(func() []subChip { return a.subChips() })
	// 选中位越界（导入 / 删订阅之后）由下面 picked() 与 subscribeFeed 的
	// 读侧夹到合法范围，不在构建体里回写信号。

	// chip 的宽度从里面量出来：左右内边距、分区名、每个平台胶囊，
	// 外加这两段 gap。量法和真实布局必须一致，否则滑块会停在半个 chip 上。
	box := subscribeBox(chips)
	a.subsBox = box

	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		// 选中位和右侧「取消订阅」都读信号：点 chip 只写 SubIndex，滑块和
		// 按钮得自己跟过去（按钮取消的是当前这一枚的当前平台）。
		picked := func() int {
			i := a.getSubIndex()
			if i < 0 || i >= len(chips) {
				return 0
			}
			return i
		}
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.Padding(2)).Scrollbars(false).Children(func() {
			ui.Row().Style(style.Gap(6)).Children(func() {
				sliderAt("subs-slide", box, picked, 34, theme.RadiusFull, theme.Accent)
				for i := range chips {
					a.subscribeChip(i, chips[i])
				}
			})
		})
		// 「取消订阅」删的是当前 chip 当前活动平台的那一家：活动平台变了要
		// 重画，按钮上的动作也要跟着换，不能停在建按钮那一刻。
		type subPick struct {
			idx    int
			active string
		}
		ui.DynamicOn(func() subPick {
			i := picked()
			return subPick{idx: i, active: a.activeSub(chips[i]).PlatformID}
		}, func(p subPick) { a.unsubscribeButton(chips[p.idx]) })
	})
}

// unsubscribeButton 是这一行右侧的「取消订阅」。
//
// 取消的是「当前 chip 的当前平台」：用户看到的就是这一屏，胶囊上实底的
// 那家就是它。所以按钮不需要再解释取消谁。
func (a *App) unsubscribeButton(chip subChip) {
	btn := ui.Row().Style(style.Height(chipH), style.Padding(0, 13, 0, 13), style.Gap(6), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.BorderWidth(1)).Label("取消订阅")
	btn.Style(hoverFill(theme.AccentSoft))
	btn.Style(hoverBorder(theme.Border, theme.AccentInk))
	btn.OnClick(func() {
		// 点击时再读一次当前活动平台，防止键还没来得及换代。
		a.removeSubPlatform(chip, a.activeSub(chip).PlatformID)
	})
	btn.Children(func() {
		col := theme.AccentInk
		ui.Icon(iconMinus).Style(style.FontSize(13), style.TextColor(col))
		ui.Text("取消订阅").Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.TextColor(col))
	})
}

// subscribeChip 是订阅条上的一枚 chip：分区名在前，平台胶囊在后。
func (a *App) subscribeChip(idx int, chip subChip) ui.Element {
	// 选中与否读信号：滑块滑过来之后字色、字重也得跟着走。
	picked := func() bool { return a.getSubIndex() == idx }

	el := ui.Row().Style(style.Height(34), style.Padding(0, 14, 0, 10), style.Gap(6), style.Radius(theme.RadiusFull), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label("订阅分区:" + chip.Name).
		// 平台集合是这枚 chip 的关键信息，读屏也要拿到
		Description("订阅了 " + chipPlatforms(chip))
	// 选中态由滑块画。未选中不画底，否则会把经过的滑块盖住；
	// 点下去的那一帧也不画（这一帧滑块还在上一格），见 hoverFillWhenNot。
	el.Style(hoverFillWhenNot(picked, theme.FillTertiary))
	el.OnClick(func() {
		if idx != a.getSubIndex() {
			// 换 chip 后列表回到顶部：换一套行就是换 key，列表按身份自己对齐。
			a.navFlip(a.ensureFollowsSeq())
		}
		a.setSubIndex(idx)
	})

	el.Children(func() {
		// 分区名是主体，比平台大一档
		ui.Text(chip.Name).
			Style(style.FontSize(theme.TextSM), style.SingleLine(true)).
			Style(style.Dynamic(func() style.Attr {
				if picked() {
					return style.TextColor(theme.AccentText)
				}
				return style.TextColor(theme.TextPrimary)
			})).
			Style(pickWeight(picked))

		// 平台胶囊：当前看的那家实底，其余只留字
		ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			for _, sub := range chip.Subs {
				current := func() bool { return a.activeSub(chip).PlatformID == sub.PlatformID }
				a.subPlatformTag(idx, chip, sub, picked, current)
			}
		})
	})
	return el
}

// subTagHoverScale 是平台胶囊在指针下的放大倍数。
//
// 20 高的胶囊放大到 1.3 倍是 26：纵向还在 34 高的 chip 里，横向每侧
// 多出 3px，正好吃掉胶囊之间 4 的 gap——和 Dock 里相邻图标靠拢是一个
// 观感。再大会吞掉整枚相邻胶囊，难以判断点的是哪一家。
const subTagHoverScale float32 = 1.3

// subTagGrow 是胶囊放大的动画。
//
// 用 Duration 而不是 theme.Slide()：Slide 是刚度 460、阻尼 42 的弹簧，
// 位移类动效用它收尾干净，但 1 → 1.3 这种小跨度上尾段会拖好几帧，
// 鼠标扫过去像是「慢慢地胖起来」。Dock 的放大本来就该跟手：180ms 的
// ease-out，指针到哪儿它就到哪儿，离开时同样快。
func subTagGrow() ui.Animation {
	return theme.Micro()
}

// subPlatformTag 是 chip 里的一枚平台胶囊，也是切换平台的按钮。
//
// 指针移上来时按 Dock 的手感放大。放大走 Scale（transform），不参与
// 布局：chip 宽度和滑块位置全程不动，否则 hover 一下整行就会抖。
// MyGo 的命中测试走反变换后的世界矩阵，所以放大后的区域连点击范围
// 一起变大——这也是放大有意义的地方。
func (a *App) subPlatformTag(idx int, chip subChip, sub Subscription, selected func() bool, current func() bool) {
	tag := ui.Box().Style(style.Height(20)).Label("平台:" + sub.Platform + " " + chip.Name)

	// 放大走 Pose 过渡：原点在中心，指针进来才变大。颜色是另一条过渡
	// （inkFade 走 HoverInk 弹簧），1.0 的 ui.Animate 是单槽，两条必须分挂
	// 内外两层，否则后者会把前者整份替换。
	tag.Style(style.Origin(0.5, 0.5),
		style.Hover(style.ScaleX(subTagHoverScale), style.ScaleY(subTagHoverScale)),
		ui.Animate(&ui.Transition{Animation: subTagGrow(), Pose: true}))

	tag.OnClick(func() {
		a.activateSubChipPlatform(idx, chip, sub.PlatformID)
	})

	tag.Children(func() {
		ink := ui.Box().Style(style.Height(20), style.Padding(0, 6, 0, 6), style.Radius(theme.RadiusFull), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
		// 常态与「指针下 / 当前平台」两档各给一层，由样式层切换；选中态压在最上。
		// 指针下的胶囊取当前平台那套实底：放大只有字变大时，看起来像字号
		// 变了而不是「这里是个按钮」；底色一起亮起来，放大才有块的分量。
		ink.Style(style.Dynamic(func() style.Attr {
			switch {
			case current():
				// 当前这一家：实底。选中 chip 里用强调字 + 强调底，
				// 其余用次级底 + 主文字。
				if selected() {
					return style.Of(style.Background(colorNow(theme.AccentText)), style.TextColor(colorNow(theme.Accent)), inkFade())
				}
				return style.Of(style.Background(colorNow(theme.FillSecondary)), style.TextColor(colorNow(theme.TextPrimary)), inkFade())
			case selected():
				// 选中 chip 里的胶囊：常态就是强调字，指针经过反过来用强调底。
				return style.Of(style.Background(style.Transparent), style.TextColor(colorNow(theme.AccentText)),
					style.Hover(style.Background(colorNow(theme.AccentText)), style.TextColor(colorNow(theme.Accent))),
					inkFade())
			}
			return style.Of(style.Background(style.Transparent), style.TextColor(colorNow(theme.TextTertiary)),
				style.Hover(style.Background(colorNow(theme.FillSecondary)), style.TextColor(colorNow(theme.TextPrimary))),
				inkFade())
		}))
		ink.Children(func() {
			ui.Text(sub.Platform).Style(style.FontSize(10), style.LetterSpacing(0.02), style.FontWeight(func() style.Weight {
				if current() {
					return 600
				}
				return 500
			}))
		})
	})
}

// activateSubChipPlatform 把某枚 chip 切到指定平台，并把它选为当前 chip。
//
// 点胶囊时两件事可能同时发生：换平台、换 chip。代次只加一次。
func (a *App) activateSubChipPlatform(idx int, chip subChip, platformID string) {
	key := subChipKey(chip.Name)
	if idx == a.getSubIndex() && a.subActive[key] == platformID {
		return
	}
	a.setSubActive(key, platformID)
	a.setSubIndex(idx)
	a.ensureFollowsSeq().Update(func(v int) int { return v + 1 })
}

// removeSubPlatform 取消一枚 chip 上某个平台的订阅。
//
// 取消的正是当前看的平台时，activeSub 会自动回落到成员里的第一枚——
// 也就是顶栏顺序里的下一家。一枚 chip 的成员全被取消后，chip 自己
// 会从 subChips 里消失，选中项跟着收拢。
func (a *App) removeSubPlatform(chip subChip, platformID string) {
	// 删掉这家在**所有分组**下的同名订阅，不只第一条：chip 上这家只出现
	// 一次（见 subChips），留下另一条就等于「取消了，胶囊还在」。
	kept := make([]Subscription, 0, len(a.getSubs()))
	for _, s := range a.getSubs() {
		if s.PlatformID == platformID && s.Name == chip.Name {
			continue
		}
		kept = append(kept, s)
	}
	if len(kept) == len(a.getSubs()) {
		return
	}
	a.setSubs(kept)

	key := subChipKey(chip.Name)
	a.removeSubActive(key, platformID)
	a.clampSubIndex()
	a.markDirty()
	a.toastTone("已取消订阅"+chip.Name, toastSuccess)
}

// clampSubIndex 把选中项收回 chip 数量的范围内。
func (a *App) clampSubIndex() {
	n := len(a.subChips())
	if a.getSubIndex() >= n {
		a.setSubIndex(max(0, n-1))
	}
}

// chipPlatforms 是 chip 成员平台名的串联，给读屏用。
func chipPlatforms(chip subChip) string {
	var out strings.Builder
	for i, s := range chip.Subs {
		if i > 0 {
			out.WriteString("、")
		}
		out.WriteString(s.Platform)
	}
	return out.String()
}

// subscribeEmpty 是还没有任何订阅时的空态。
func (a *App) subscribeEmpty() {
	ui.Box().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Column().Style(style.Gap(9), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			box := ui.Box().Style(style.Width(64), style.Height(64), style.Radius(theme.RadiusXL), style.Background(theme.AccentSofter), style.BorderWidth(1), style.BorderColor(theme.AccentSoft), style.Align(style.Center), style.Justify(style.Center))
			box.Children(func() {
				ui.Icon(iconBookmark).Style(style.FontSize(26), style.TextColor(theme.AccentInk))
			})
			ui.Text("还没有订阅任何分区").Style(style.FontSize(theme.TextLG), style.FontWeight(600), style.TextColor(theme.TextPrimary), style.Padding(0, 0, 6, 0))
			ui.Text("进入任意主播列表，在分区栏点击「订阅分区」即可加到这里。").
				Style(style.FontSize(theme.TextSM), style.TextColor(theme.TextTertiary))
		})
	})
}

// subscribeBox 量订阅条上每个 chip 的格子。
//
// chip 是 14/10 的内边距、分区名（13px）、一段 6 的 gap、每个平台胶囊
// （6+6 内边距、10px 字）、胶囊之间 4 的 gap。量法和真实布局必须一致，
// 否则滑块会停在半个 chip 上。
func subscribeBox(chips []subChip) rowBox {
	box := rowBox{x: make([]float32, len(chips)), w: make([]float32, len(chips))}
	var x float32
	for i, chip := range chips {
		w := 14 + textWidth(chip.Name, theme.TextSM, labelWeight) + 6 + 10
		for j, sub := range chip.Subs {
			if j > 0 {
				w += 4
			}
			w += 12 + textWidth(sub.Platform, 10, 600)
		}
		box.x[i], box.w[i] = x, w
		x += w + 6 // bar 的 gap
	}
	return box
}
