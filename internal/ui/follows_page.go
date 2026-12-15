package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/images"
	"alive/internal/theme"
)

// FollowsPage 是「关注」页。
//
// 顶栏只剩一颗星星（关注）之后，关注主播和订阅分区就在这里合并成同一页的
// 两个一级分区：上面一行切「关注主播 / 订阅分区」，下面一行是各自的分级。
// 关注主播下面是平台（全部 / B站 / 斗鱼……），订阅分区下面是已订阅的分区。
// 版式和首页分区栏一致——同一块面板、同一套滑块、同一套换向语法。
//
// 它原来是灵动岛的展开面板（浮层）。浮层压在页面上、点外面就消失，
// 放到顶栏做成一个 tab 之后它就是普通页面：和首页同一层级、同一套正文
// padding，切过去看、切回来内容还在。
func (a *App) FollowsPage() {
	pad := a.bodyPadX()
	// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Grow(1), style.Padding(0, pad, 0, pad), style.Gap(12)).Children(func() {
		a.followsPanel()
		// 换分区就是换了一份列表，和首页换分区同一个语法：换代换 key，
		// 新旧内容直接交换。分区面板留在原地，它是这一屏的边框。
		//
		// key 里带上当前一级分区：两级分区共用一份代次，序号在各层
		// 各自从 0 起，只按代次换 key 的话，从「关注主播」的平台 0 切到
		// 「订阅分区」的分区 0 会被当成同一块内容，不播进出。
		feed := ui.Column().Key(navKey(followsFeedKind(a.FollowsSection), a.followsSeq)).
			Style(style.Grow(1))
		feed.Children(func() {
			switch a.FollowsSection {
			case followsSectionSubs:
				a.subscribeFeed()
			case followsSectionWatch:
				a.watchWall()
			default:
				a.followsGrid(a.followsList())
			}
		})
	})
}

// 关注页的两个一级分区。
const (
	followsSectionStreamers = iota
	followsSectionSubs
	followsSectionWatch
)

// followsFeedKind 是内容层的身份前缀：各级分区各算各的内容。
func followsFeedKind(section int) string {
	switch section {
	case followsSectionSubs:
		return "follows-subs"
	case followsSectionWatch:
		return "follows-watch"
	}
	return "follows"
}

// followsSectionNames 是一级分区的名字，下标和常量的取值一致。
// 显示顺序不在这里——那由 FollowsSectionOrder 决定，用户拖一次就变。
var followsSectionNames = []string{"关注主播", "订阅分区", "悲鸣观测"}

// 一级分区在顺序表里的身份。
//
// 用字符串而不是常量序号：顺序要落盘，文件里写 ["subs","streamers"]
// 比 [1,0] 更难读错，也不会因为以后加第三个分区而整体错位。
const (
	sectionIDStreamers = "streamers"
	sectionIDSubs      = "subs"
	sectionIDWatch     = "watch"
)

// defaultFollowsSectionOrder 是第一次启动时的分区顺序。
var defaultFollowsSectionOrder = []string{sectionIDStreamers, sectionIDSubs, sectionIDWatch}

// validFollowsSectionID 报告一个顺序表身份是不是认识的分区。
func validFollowsSectionID(id string) bool {
	switch id {
	case sectionIDStreamers, sectionIDSubs, sectionIDWatch:
		return true
	}
	return false
}

// followsSectionOf 把顺序表里的身份换回分区常量；认不出来就退到关注主播。
func followsSectionOf(id string) int {
	switch id {
	case sectionIDSubs:
		return followsSectionSubs
	case sectionIDWatch:
		return followsSectionWatch
	}
	return followsSectionStreamers
}

// followsSectionID 是 followsSectionOf 的反向：把分区常量写成身份串。
// 落盘和顺序表共用同一套身份，以后加分区不会因为序号错位。
func followsSectionID(section int) string {
	switch section {
	case followsSectionSubs:
		return sectionIDSubs
	case followsSectionWatch:
		return sectionIDWatch
	}
	return sectionIDStreamers
}

// followsSectionOrder 是当前一级分区的显示顺序。
//
// 每帧现算而不缓存：顺序表只在拖动和读盘时写入，normalize 的代价是
// 两个元素的切片，不值得为它维护第二份状态。
func (a *App) followsSectionOrder() []string {
	return normalizeFollowsSectionOrder(a.FollowsSectionOrder)
}

// normalizeFollowsSectionOrder 把任意顺序整理成「两个分区各一次，缺的补在后面」。
func normalizeFollowsSectionOrder(in []string) []string {
	seen := make(map[string]bool, len(defaultFollowsSectionOrder))
	out := make([]string, 0, len(defaultFollowsSectionOrder))
	for _, id := range in {
		if validFollowsSectionID(id) && !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	for _, id := range defaultFollowsSectionOrder {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

// moveFollowsSection 把拖起来的一级分区放到目标分区的位置。
//
// 和 movePlatform 同一套落位规则：先摘掉拖拽项，再插到目标原来的索引上。
// 左右只有两格时它等价于交换，但公式不为两格特判——以后加第三个分区
// 就不用再改一次。
func (a *App) moveFollowsSection(dragID, targetID string) {
	order := a.followsSectionOrder()
	from, to := -1, -1
	for i, id := range order {
		switch id {
		case dragID:
			from = i
		case targetID:
			to = i
		}
	}
	if from < 0 || to < 0 || from == to {
		return
	}
	order = append(order[:from], order[from+1:]...)
	order = append(order, "")
	copy(order[to+1:], order[to:])
	order[to] = dragID
	a.FollowsSectionOrder = order
	a.markDirty()
}

// followsPanel 是关注页顶部的分区面板：一级分区 + 当前分区的二级分级。
//
// 外壳和首页的 categoryBar 同一块材质（RadiusXL + 受光边、不描边，
// 三行之间 gap 10），这样从平台页切到关注页正文起点不跳。
func (a *App) followsPanel() {
	panel := ui.Column().Style(style.Gap(10), style.Padding(12, 14, 14, 14), style.Radius(theme.RadiusXL), style.Background(theme.BgSecondary))
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	panel.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: theme.TopLight}))

	panel.Children(func() {
		a.followsSectionRow()
		switch a.FollowsSection {
		case followsSectionSubs:
			a.subscribeRow()
		case followsSectionWatch:
			// 墙上不加常驻工具条：正在播谁由灵动岛承担。
		default:
			a.followsPlatformRow()
		}
	})
}

// followsSectionRow 是一级分区行：左边两枚 tab，右边是当前分区自己的工具。
//
// tab 的左右顺序读 FollowsSectionOrder，可以拖动换位；选中项跟着分区身份
// 走，不跟格子序号走——把「订阅分区」拖到前面，正在看的那一屏不会跟着变。
//
// 搜索和刷新只属于「关注主播」：订阅分区那一屏是某个分区自己的房间列表，
// 关注刷新不会改它，摆着只会让人以为按了会变。
func (a *App) followsSectionRow() {
	order := a.followsSectionOrder()
	names := make([]string, len(order))
	selected := 0
	for i, id := range order {
		section := followsSectionOf(id)
		names[i] = followsSectionNames[section]
		if section == a.FollowsSection {
			selected = i
		}
	}
	box := measureRow(names, groupFont, labelWeight, groupTabPadH, groupGap, 0)
	a.followsSectionBox = box

	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Gap(groupGap)).Children(func() {
			slider("follows-section-slide", box, selected,
				groupTabH, theme.RadiusMD, theme.AccentSoft)
			for _, id := range order {
				a.followsSectionTab(id)
			}
		})

		ui.Box().Style(style.Grow(1))

		// 悲鸣观测这一屏右侧不再挂任何开关：停不停由导航决定（进播放页不停、
		// 离开墙才停），不交给用户选（2026-11-25 去掉「暂离时省流量」）。
		if a.FollowsSection == followsSectionStreamers {
			a.followsActions()
		}
	})
}

// followsSectionTab 是一级分区的一枚 tab。选中态的底色由滑块画。
//
// 拖动重排和顶栏平台 tab 同一套语言：拖起来的那枚降到 0.35，
// 指针经过的目标描一圈 accent 内阴影；松手时一次落位。
// followDotKey 是关注页上「在线点 + 脉冲环」的元素身份。
//
// 必须带房间号：脉冲环的 Keyframes 绑在元素身份上，身份重合时两个主播共用
// 一份动画状态。原来的键是 平台|昵称|分区，而关注页可以被搜索词过滤——
// 同一平台同昵称不同房间的两条（改名前后、或多房间主播）会撞在一起。
func followDotKey(s Streamer) string {
	return "live-" + s.Platform + "|" + s.RoomID + "|" + s.Name + "|" + s.Category
}

func (a *App) followsSectionTab(id string) {
	section := followsSectionOf(id)
	name := followsSectionNames[section]
	selected := section == a.FollowsSection
	tab := ui.Box().Style(style.Height(groupTabH), style.Padding(0, groupTabPadH, 0, groupTabPadH), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
		Label(name)
	// 选中项的底由滑块画，点下去的那一帧也不铺：这一帧滑块还在上一格，
	// 留着这块底就是两层颜色一起在场（见 hoverSurfaceOn）。
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	tab.Style(style.Background(hoverSurfaceOn(tab, "follows-tab-bg", tab.Hovered() && !tab.Clicked(), !selected, theme.FillQuaternary)))
	// 用 OnClick 推迟：selectFollowsSection 改的是 a.FollowsSection，而这一帧
	// 后面的内容区正是按它建的。内联改会让滑块（上面按旧值算的选中位）和内容
	// 错开一帧：点一下，滑块在新位置、列表还是旧的。
	tab.OnClick(func() { a.selectFollowsSection(section) })
	tab.Drag(id)
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, over := ui.DragOver[string](tab); over {
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		tab.Style(style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1, Color: theme.Accent.Mix(style.Transparent, 0.35), Inset: true}))
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, dropped := ui.Drop[string](tab); dropped && dragged != id {
		a.moveFollowsSection(dragged, id)
	}
	// 拖动中的那一格必须带着自己的底色走。
	//
	// 选中态平时由下面那枚滑块画（AccentSoft），滑块是兄弟节点、不跟着指针
	// 走。文字一旦离开它，AccentInk 就落在面板底上——它是软强调底上的对比色，
	// 夜间那几套是深的，压上去就是黑叠黑。顶栏平台 tab 是同一条（home.go 那段）。
	//
	// 原来这里是把整格降到 0.35，那只会让它更看不见。
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if tab.Dragging() {
		if selected {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			tab.Style(style.Background(theme.AccentSoft))
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			tab.Style(style.Background(theme.FillQuaternary))
		}
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		tab.Style(style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: 0, Color: theme.ShadowPanel})).Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: theme.ShadowContact}))
	}
	tab.Children(func() {
		txt := ui.Text(name).Style(style.FontSize(groupFont))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case selected:
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			txt.Style(style.FontWeight(600)).Style(style.TextColor(txt.AnimateColor("follows-section-ink", theme.AccentInk, theme.Slide())))
		case tab.Hovered():
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(500)).Style(style.TextColor(txt.AnimateColor("follows-section-ink", theme.TextPrimary, theme.Slide())))
		default:
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(500)).Style(style.TextColor(txt.AnimateColor("follows-section-ink", theme.TextSecondary, theme.Slide())))
		}
	})
}

// selectFollowsSection 切一级分区：内容层换代。
func (a *App) selectFollowsSection(i int) {
	if i == a.FollowsSection {
		return
	}
	a.navFlip(&a.followsSeq)
	a.FollowsSection = i
	if i == followsSectionStreamers {
		// 从「订阅分区」或「悲鸣观测」切回关注主播，也是「进来看关注列表」
		// 的一条路：路由没变，Shell 的边沿看不到它，得在这里补一次。
		// 门槛和路由那条一样（30s），连着切来切去不会变成连环请求。
		a.FollowsEntered()
	}
	// 下次打开还停在这一区。只记身份，不记 tab 顺序。
	a.markDirty()
}

// followsPlatformRow 是「关注主播」的二级分级：平台胶囊（全部 / B站 / 斗鱼……）。
//
// 只列「确实有关注主播」的平台，顺序跟顶栏 tab 一致；数字放进悬停提示里，
// 常态这一行只留筛选。
func (a *App) followsPlatformRow() {
	// 某平台的最后一条关注删掉后，这枚 chip 会消失；选中值必须跟着收拢，
	// 否则滑块按「找不到匹配项」落回「全部」，列表却还按那个已经不存在
	// 的平台过滤：一块 accent 滑块压在未选中色的「全部」上，下面是空列表。
	a.clampFollowsPlatform()
	followsIDs := append([]string{""}, a.followsPlatforms()...)
	followsNames := make([]string, len(followsIDs))
	for i, id := range followsIDs {
		followsNames[i] = "全部"
		if id != "" {
			followsNames[i] = platformLabel(id)
		}
	}
	box := measureChips(followsNames, theme.TextSM, labelWeight, 15, 6, 0)
	a.followsBox = box
	followsActive := 0
	for i, id := range followsIDs {
		if id == a.FollowsPlatform {
			followsActive = i
		}
	}

	ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Padding(2)).Scrollbars(false).Children(func() {
		ui.Row().Style(style.Gap(6)).Children(func() {
			slider("follows-slide", box, followsActive, 34, theme.RadiusFull, theme.Accent)
			for i, id := range followsIDs {
				a.followsPlatformChip(i, id, followsNames[i], box.w[i])
			}
		})
	})
}

// followsActions 是「关注主播」上的页内搜索与刷新。
func (a *App) followsActions() {
	ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
		// 搜索框：34 高、图标在左，真输入框。动效跟分区搜索同一套：常态 176，聚焦或有输入时 240ms 展开到 220。
		// 搜索框在 focus-within 时边框变 accent-ink，190ms。
		search := ui.Row().Style(style.Height(34), style.Padding(0, 8, 0, 11), style.Gap(7), style.Radius(theme.RadiusFull), style.Background(theme.FillQuaternary), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorText))
		// 和分区搜索一样：静态不描边，聚焦才画
		border := style.Transparent
		if search.FocusWithin() {
			border = theme.AccentInk
		}
		// 展开由聚焦边沿触发一次，Esc 之后不再按 FocusWithin 每帧翻回来。
		// CancelFocus 只清待处理请求，放不掉已生效焦点，所以不能靠它收起。
		//
		// 收起同样走边沿：焦点离开的那一帧把开关关掉。分区搜索那边是点外部时
		// 由浮层的 Dismissed 顺手收的（category_bar.go:353），这里没有浮层，
		// 不自己按失焦边沿做，开关就再也不会变回 false——焦点走了、词也空了，
		// 框还杵在 220。
		sfocused := search.FocusWithin()
		switch {
		case sfocused && !a.followsSearchFocused:
			a.followsSearchOpen = true
		case !sfocused && a.followsSearchFocused:
			a.followsSearchOpen = false
		}
		a.followsSearchFocused = sfocused
		width := catSearchW
		if a.followsSearchOpen || a.FollowsQuery != "" {
			width = catSearchWide
		}
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		search.Style(style.Width(search.AnimateTo("follows-search-w", width,
			theme.Reveal())))
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		search.Style(style.BorderWidth(1), style.BorderColor(search.AnimateColor("follows-search-border", border,
			theme.Chrome())))
		search.Children(func() {
			ui.Icon(iconSearch).Style(style.FontSize(14), style.TextColor(theme.TextTertiary))
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.FollowsQuery in a *ui.Signal and pass it
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			ui.TextInputBase(&a.FollowsQuery).
				Placeholder("搜索主播").
				OnTextKey(func(k ui.TextKey) bool {
					// 和顶栏搜索、分区搜索一致：一次 Esc 清空并把搜索框收回去。
					// 不能靠 CancelFocus——它只清待处理请求，放不掉已生效焦点。
					if k.Key != ui.KeyEscape {
						return false
					}
					a.FollowsQuery = ""
					a.followsSearchOpen = false
					return true
				}).Style(style.FontSize(theme.TextXS), style.Grow(1), style.PlaceholderColor(theme.TextTertiary)).Bind(&a.FollowsSearch).
				Label("搜索已关注的主播")

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.FollowsQuery != "" {
				clear := ui.Box().Style(style.Width(18), style.Height(18), style.Radius(9), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("清空关注搜索")
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				clear.Style(style.Background(hoverSurface(clear, "follows-clear-bg", clear.Hovered(), theme.FillTertiary)))
				// TODO(mygo 1.0): this handler changes a.FollowsQuery, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				clear.OnClick(func() {
					a.FollowsQuery = ""
				})
				clear.Children(func() {
					ui.Icon(iconX).Style(style.FontSize(12), style.TextColor(theme.TextTertiary))
				})
			}
		})

		// 刷新：28×28 的一枚圆按钮，busy 时带进度环。
		// 外面不再套胶囊——面板本身就是容器，叠第二层底会在同色上留一道边。
		a.followsAction(iconSync, a.followRefreshLabel(),
			a.followsBusy, a.followRingProgress(), a.refreshFollowsManual)
	})
}

// subscribeFeed 是「订阅分区」的内容层：当前选中订阅项的房间列表。
func (a *App) subscribeFeed() {
	chips := a.subChips()
	if len(chips) == 0 {
		a.subscribeEmpty()
		return
	}
	if a.SubIndex < 0 || a.SubIndex >= len(chips) {
		a.SubIndex = 0
	}
	if a.LiveMode {
		a.ensureSubFeed()
		sub := a.activeSub(chips[a.SubIndex])
		if a.SubErr != "" {
			a.errorBar(a.SubErr, a.retrySubFeed)
		}
		a.grid(a.SubRooms, &a.SubList, a.loadMoreSubRooms, gridView{
			loading:     a.SubLoading,
			loadingMore: a.SubLoadingMore,
			hasMore:     a.SubHasMore,
			platform:    sub.PlatformID,
			retry:       a.retrySubFeed,
		})
		return
	}
	a.grid(a.feedFor(a.activeSub(chips[a.SubIndex])), &a.SubList, nil)
}

// followsGrid 是主播行列表。
//
// 用 ui.GridView：列数按最小列宽 248 随可用宽度增减，行高固定 60（40 头像 + 上下
// 各 10 的 padding），只建可见的那些行。以前是 ui.Scroll 里铺一整张 ui.Grid，
// 关注多少就每帧建多少行。
func (a *App) followsGrid(list []Streamer) {
	c := ui.Current()
	const (
		minW = float32(248)
		rowH = float32(60)
		gap  = float32(4)
	)
	if len(list) == 0 {
		// 空态分两种：一个都没关注，和筛选/搜索之后没命中
		empty := "没有匹配的主播"
		if len(a.followStreamers()) == 0 {
			empty = "还没有关注的主播"
		}
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		w, _ := c.Size()
		// TODO(mygo 1.0): .Width(w - 2*a.bodyPadX() - theme.ScrollbarW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(w-2*a.bodyPadX()-theme.ScrollbarW), style.Padding(64, 20, 64, 20), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text(empty).Style(style.FontSize(theme.TextSM), style.TextColor(theme.TextTertiary))
		})
		return
	}
	// 行的身份跟主播走，不跟位置走。这份 list 会被搜索词过滤：用下标当 key 时
	// 中间少一条，后面每一行的身份都左移一格，底色动画和右键菜单就会落到另一
	// 行上。同名同房间的重复项（Mock / 老记录）用出现序号区分。
	seen := make(map[string]int, len(list))
	keys := make([]string, len(list))
	for i, s := range list {
		id := followRowID(s)
		keys[i] = followRowKey(id, seen[id])
		seen[id]++
	}
	a.FollowsGrid.Key = func(i int) any { return keys[i] }
	// TODO(mygo 1.0): ui.GridView takes the items and a key in 1.0, not a *GridState: ui.GridView(items, key, func(it T, r ui.ListRow) { … }).CellSize(minWidth, height)
	ui.GridView(&a.FollowsGrid, len(list), minW, rowH, func(i int) {
		a.followsRow(keys[i], list[i])
	}).Style(style.Grow(1), style.Gap(gap))
}

// followRowID 是关注行的稳定身份：平台 + 房间 + 昵称。
func followRowID(s Streamer) string { return s.Platform + "|" + s.RoomID + "|" + s.Name }

// followRowKey 给重复项编号：同一身份的第一次用原 key，之后依次加 #1、#2。
// 这样既不会撞键，也不会像下标那样一过滤就整体错位。
func followRowKey(id string, n int) string {
	if n == 0 {
		return id
	}
	return fmt.Sprintf("%s#%d", id, n)
}

// followsRow 是一行：40px 圆头像（右下角在线点）+ 昵称 / 直播间标题。
func (a *App) followsRow(key string, s Streamer) {
	c := ui.Current()
	row := ui.Row().Key(key).
		Style(style.Width(style.Fill), style.Gap(12), style.Padding(10, 12, 10, 12), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer)).
		Label("关注的主播 " + s.Name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := row.Hovered()

	// 行底色的过渡是 background-color 190ms ease-out，
	// 鼠标扫过列表是整片渐亮，不是一格一格地闪。
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	row.Style(style.Background(hoverSurface(row, "follows-row-bg-"+key, hovered, theme.FillQuaternary)))
	row.OnClick(func() {
		a.openRoom(s)
	})
	// 右键菜单只在“全部关注”里提供取消关注：这里列出的都是已关注的主播，
	// 菜单只做减法，不能反过来把记录加回去。
	row.ContextMenu(func(m *ui.Menu) {
		m.Item("悲鸣观测").OnClick(func() {
			a.watchAdd(s)
		})
		m.Item("取消关注").OnClick(func() {
			a.removeFollow(s)
		})
	})

	row.Children(func() {
		wrap := ui.Box().Style(style.Width(40), style.Height(40))
		wrap.Children(func() {
			if src := images.Avatar(s.AvatarURL); src != nil {
				ui.Image(src).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(theme.RadiusFull))
			} else {
				// TODO(mygo 1.0): .Background(style.Oklch(0.42, 0.10, s.Hue+180)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(theme.RadiusFull), style.Background(style.Oklch(0.42, 0.10, s.Hue+180)), style.Align(style.Center), style.Justify(style.Center)).
					Children(func() {
						ui.Text(initial(s.Name)).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(theme.MediaTextDim))
					})
			}
			// 在线点：13×13，2px 的地面色描边把它从头像上「抠」出来
			//
			// 脉冲环与点同级、先画（压在点下面），并带稳定 Key：
			// Keyframes 的状态绑在元素身份上，身份一抖动画就每帧重置，
			// 环会永远停在 scale 0.75、缩在点内部看不见。
			dotKey := followDotKey(s)
			if s.Live {
				// 脉冲环：2px 绿环从 scale 0.75 扩到 1.85、
				// 透明度 0.9 → 0，2s ease-out 循环，70%–100% 停在扩满的无形状态。
				//
				// 相位用 Loop 驱动：这版 MyGo 的 Keyframes + RepeatForever
				// 播完一次就停在末值（环会扩满后透明，看起来只剩绿点）。
				ring := ui.Box().Key(dotKey+"-ring").
					Style(style.Position(style.Absolute), style.Right(-1), style.Bottom(-1), style.Width(15), style.Height(15), style.Radius(theme.RadiusFull), style.BorderWidth(2), style.BorderColor(theme.StatusOnline))
				if c.Preferences().ReduceMotion {
					// reduced motion 下关掉脉冲，只留静态绿点
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					ring.Style(ui.LiveOpacity(0))
				} else {
					// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
					p := ring.Loop("live-pulse", 2*time.Second, ui.Linear)
					scale, alpha := livePulse(p)
					// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
					ring.Style(style.Scale(scale, scale))
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					ring.Style(ui.LiveOpacity(alpha))
				}
			}

			dot := ui.Box().Key(dotKey+"-dot").
				Style(style.Position(style.Absolute), style.Right(0), style.Bottom(0), style.Width(13), style.Height(13), style.Radius(theme.RadiusFull), style.BorderWidth(2), style.BorderColor(theme.BgSecondary))
			if s.Live {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				dot.Style(style.Background(theme.StatusOnline))
			} else {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				dot.Style(style.Background(theme.StatusOffline))
			}
		})

		ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
			nameCol := theme.TextPrimary
			if hovered {
				nameCol = theme.AccentInk
			}
			// 名字同样是 190ms 过渡：hover 时才慢慢染成强调色
			name := ui.Text(s.Name).Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.SingleLine(true))
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			name.Style(style.TextColor(name.AnimateColor("follows-row-name-"+key, nameCol,
				theme.EaseOut(followsDur2))))

			title := s.Title
			if title == "" {
				title = "暂无直播标题"
			}
			ui.Text(title).Style(style.FontSize(theme.TextXS), style.SingleLine(true), style.TextColor(theme.TextTertiary))
		})
	})
}

// followsAction 是页头里的刷新按钮（28×28 圆形）。
//
// 按钮常态只吃 hover 底色；busy 时按 :disabled
// 处理——降透明度、光标变回箭头、不再有悬停反馈也不再响应点击。
// progress ≥ 0 且 busy 时，图标外再套一圈进度环。
func (a *App) followsAction(ico *ui.SVG, label string, busy bool, progress float32, on func()) {
	// 按钮有 aria-label / title，读屏和自动化都靠它认按钮
	btn := ui.Box().Style(style.Width(28), style.Height(28), style.Radius(theme.RadiusFull), style.Align(style.Center), style.Justify(style.Center)).Label(label)
	if busy {
		// 禁用态：cursor: default; opacity: .72
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		btn.Style(ui.LiveOpacity(0.72)).Style(style.Cursor(style.CursorDefault))
	} else {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		btn.Style(style.Cursor(style.CursorPointer))
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := !busy && btn.Hovered()
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	btn.Style(style.Background(hoverSurfaceOn(btn, "follows-act-bg", btn.Hovered(), !busy, theme.FillTertiary)))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if btn.Clicked() && !busy {
		on()
	}

	// 进度环：值走 AnimateTo，220ms 的 stroke-dashoffset 过渡；不显示时也要把
	// 动画值拉回 0，否则下一轮会从上一次的满格倒着缩回来。
	ringTarget := float32(0)
	if busy && progress >= 0 {
		ringTarget = progress
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	ring := btn.AnimateTo("action-ring", ringTarget, theme.EaseOut(followsRingDur))
	if busy && progress >= 0 {
		btn.Draw(func(p *ui.Painter, r ui.Rect) { refreshRing(p, r, ring) })
	}

	btn.Children(func() {
		col := theme.TextSecondary
		if hovered {
			col = theme.TextPrimary
		}
		icon := ui.Icon(ico).Style(style.FontSize(16), style.TextColor(col))
		if busy {
			// 刷新中：0.9s 匀速转一圈，兼作进度提示
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
			phase := btn.Loop("action-spin", theme.SpinPeriod, ui.Linear) * 360
			// 停下的那一帧要从当前角度接着往回转，先把角度写进收尾动画
			// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
			btn.Jump("action-spin-stop", phase)
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			icon.Style(style.Rotate(phase))
		} else {
			// 图标的 transform 有 500ms 过渡，
			// 转圈停下时图标滑回正位，而不是啪地跳回去。
			icon.Style(style.Rotate(btn.AnimateTo("action-spin-stop", 0, followsSpinStop)))
		}
	})
}

// followsAction 的进度环与收尾动画度量。
const (
	// RingProgress size=26 / stroke=2
	followsRingSize   float32 = 26
	followsRingStroke float32 = 2
	// .indicator 的 transition: stroke-dashoffset 220ms var(--ease-out)
	followsRingDur = theme.MotionToggle
	// --dur-2：.panelCard / .panelName / .panelFilter 的 hover 与选中态过渡
	followsDur2 = theme.MotionChrome
)

// followsSpinStop 是 .actionBtn svg 的 transition：
// transform 500ms cubic-bezier(0.16, 1, 0.3, 1)。和 --ease-out 不是同一条曲线。
var followsSpinStop = ui.Animation{
	Duration: theme.MotionSurface * 2,
	Ease:     ui.CubicBezier(0.16, 1, 0.3, 1),
}

// refreshRing 画关注刷新按钮上的圆环进度：
// 0% 在 12 点方向顺时针，轨道是 text-secondary 26%，指示色 accent-ink。
func refreshRing(p *ui.Painter, r ui.Rect, v float32) {
	v = min(max(v, 0), 1)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rad := followsRingSize/2 - followsRingStroke/2

	track := arcPath(cx, cy, rad, 0, 1)
	p.StrokePath(&track, followsRingStroke, theme.TextSecondary.Alpha(0.26))
	if v > 0 {
		arc := arcPath(cx, cy, rad, 0, v)
		p.StrokePath(&arc, followsRingStroke, theme.AccentInk)
	}
}

// arcPath 是圆心 (cx,cy)、半径 rad、从 12 点顺时针扫过 from→to 圈的圆弧。
// Path 没有弧线原语，按每圈 48 段折线逼近——和 spinner 的做法一致。
func arcPath(cx, cy, rad, from, to float32) ui.Path {
	const perTurn = 48
	steps := max(int(math.Ceil(float64((to-from)*perTurn))), 1)
	var path ui.Path
	for i := 0; i <= steps; i++ {
		turn := from + (to-from)*float32(i)/float32(steps)
		// 减 90° 把 0% 摆到 12 点方向
		ang := float64(turn*2*math.Pi) - math.Pi/2
		x := cx + rad*float32(math.Cos(ang))
		y := cy + rad*float32(math.Sin(ang))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path
}

// followsPlatformChip 是筛选条上的一枚平台 chip。id 为空表示「全部」。
func (a *App) followsPlatformChip(idx int, id, label string, w float32) {
	active := id == a.FollowsPlatform
	// 高度 34 和订阅页的 chip 一致：同一条胶囊条里的东西要同一个身高
	chip := ui.Box().Style(style.Height(34), style.Padding(0, 15, 0, 15), style.Radius(theme.RadiusFull), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.BorderWidth(1), style.BorderColor(style.Transparent)).Label("关注筛选:" + label).
		// 数据规模不常驻：指针停在这枚胶囊上才出「N 位主播 · N 正在直播」
		Tooltip(a.followsChipTip(id))

	// 选中态由滑块画：同一块材质滑过去，而不是旧的白一下、新的亮一下。
	// 未选中不画底——底下一有颜色，就会把正在经过的滑块整块盖住。
	// 点下去的那一帧同样不画（这一帧滑块还在上一格），见 hoverSurfaceOn。
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	chip.Style(style.Background(hoverSurfaceOn(chip, "follows-chip-bg", chip.Hovered() && !chip.Clicked(), !active, theme.FillTertiary)))
	// TODO(mygo 1.0): this handler changes a.FollowsPlatform, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	chip.OnClick(func() {
		a.navFlip(&a.followsSeq)
		a.FollowsPlatform = id
		a.markDirty()
	})
	chip.Children(func() {
		rest, on := theme.TextSecondary, theme.TextPrimary
		if active {
			rest, on = theme.AccentText, theme.AccentText
		}
		txt := ui.Text(label).Style(style.FontSize(theme.TextSM))
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		txt.Style(style.TextColor(hoverInk(chip, "chip-fg-"+id, chip.Hovered(), rest, on)))
		if active {
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(600))
		} else {
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(500))
		}
	})
}

// followsChipTip 是一枚筛选项的悬停提示：这组筛选下有多少主播、多少在播。
// id 为空表示「全部」。搜索词生效时只报匹配数，和列表口径一致——
// 提示说的数字必须是屏幕上这份列表的数字，不然就成了两套统计。
func (a *App) followsChipTip(id string) string {
	base := a.Streamers
	if a.LiveMode {
		base = a.followStreamers()
	}
	keyword := strings.ToLower(strings.TrimSpace(a.FollowsQuery))
	total, live := 0, 0
	for _, s := range base {
		if id != "" && s.Platform != id {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(s.Name), keyword) {
			continue
		}
		total++
		if s.Live {
			live++
		}
	}
	if keyword != "" {
		return fmt.Sprintf("%d 位匹配", total)
	}
	return fmt.Sprintf("%d 位主播 · %d 正在直播", total, live)
}

// followsPlatforms 是筛选条要列出的平台：按顶栏顺序，只保留有关注的平台。
func (a *App) followsPlatforms() []string {
	present := make(map[string]bool, 4)
	for _, r := range a.Follows {
		present[r.Platform] = true
	}
	out := make([]string, 0, len(present))
	for _, id := range a.PlatformOrder {
		if present[id] {
			out = append(out, id)
		}
	}
	return out
}

// clampFollowsPlatform 把平台筛选收拢到「当前确实有关注的平台」里，
// 和 clampSubIndex 一个思路：筛选项消失时，选中值不能留在已删除的平台上。
func (a *App) clampFollowsPlatform() {
	if a.FollowsPlatform == "" {
		return
	}
	for _, id := range a.followsPlatforms() {
		if id == a.FollowsPlatform {
			return
		}
	}
	a.FollowsPlatform = ""
}

// followsList 是关注页在当前平台筛选和搜索词下显示的主播。
//
// 真实数据模式下数据源是关注记录本身（关注了什么就显示什么），
// 视图测试没有关注记录时退回示例池。关键字按昵称包含匹配。
func (a *App) followsList() []Streamer {
	base := a.Streamers
	if a.LiveMode {
		base = a.followStreamers()
	}
	if a.FollowsPlatform != "" {
		id := a.FollowsPlatform
		filtered := make([]Streamer, 0, 16)
		for _, s := range base {
			if s.Platform == id {
				filtered = append(filtered, s)
			}
		}
		base = filtered
	}

	keyword := strings.ToLower(strings.TrimSpace(a.FollowsQuery))
	if keyword == "" {
		return base
	}
	out := make([]Streamer, 0, len(base))
	for _, s := range base {
		if strings.Contains(strings.ToLower(s.Name), keyword) {
			out = append(out, s)
		}
	}
	return out
}
