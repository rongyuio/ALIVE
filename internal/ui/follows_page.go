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
	ui.Column().Style(style.Grow(1), style.PaddingX(func() float32 { return a.bodyPadXLive() }), style.Gap(12)).Children(func() {
		a.followsPanel()
		// 换分区就是换了一份列表，和首页换分区同一个语法：内容层整块换代，
		// 新旧内容直接交换。分区面板留在原地，它是这一屏的边框。
		ui.Column().Style(style.Grow(1)).Children(func() {
			a.followsFeed()
		})
	})
}

// followsFeedKey 是关注页内容层的身份：哪一级分区、这一份列表空不空。
type followsFeedKey struct {
	section int
	// empty 是「关注主播」这一份列表为空，要拿空态替掉网格。
	empty bool
	// none 是一条关注都没有：空态文案分「还没关注」和「筛选后没命中」两档。
	none bool
	// chip 是订阅区当前选中项的身份（分区名 + 活动平台 + 分区 id）：切
	// chip / 切平台 / 回填 CategoryID 后才需要重跑 ensureSubFeed。不能拿
	// 列表内容的指纹当代次——翻页、回包一变就重建整块网格，滚动位置会跟着回顶。
	chip string
}

// followsFeedKeyNow 读一遍内容层的身份。
//
// 一级分区住在 followsSec 信号上；空不空要看列表，那由 listVer 代次带进来。
func (a *App) followsFeedKeyNow() followsFeedKey {
	k := followsFeedKey{section: a.getFollowsSection()}
	switch k.section {
	case followsSectionSubs:
		chips := a.subChips()
		i := a.getSubIndex()
		if len(chips) == 0 {
			return k
		}
		if i < 0 || i >= len(chips) {
			i = 0
		}
		sub := a.activeSub(chips[i])
		k.chip = subChipKey(chips[i].Name) + "|" + sub.PlatformID + "|" + sub.CategoryID
		return k
	case followsSectionWatch:
		// 墙自己按尺寸 + 房间表代次换代（见 watchWall）。
		return k
	}
	_ = a.listVerNow()
	if k.empty = len(a.followsList()) == 0; k.empty {
		k.none = len(a.followStreamers()) == 0
	}
	return k
}

// followsFeed 是关注页的内容层，按一级分区换代。
func (a *App) followsFeed() {
	ui.DynamicOn(a.followsFeedKeyNow, func(k followsFeedKey) {
		switch k.section {
		case followsSectionSubs:
			a.subscribeFeed()
		case followsSectionWatch:
			a.watchWall()
		default:
			if k.empty {
				a.followsEmpty(k.none)
				return
			}
			a.followsGrid()
		}
	})
}

// followsEmpty 是关注列表的空态。文案分两档：一个都没关注，和筛选 / 搜索
// 之后没命中——两种情况下用户要做的事正好相反。
func (a *App) followsEmpty(none bool) {
	c := ui.Current()
	text := "没有匹配的主播"
	if none {
		text = "还没有关注的主播"
	}
	// 空态铺正文宽度：宽度交给函数，跟着窗口变。
	ui.Box().Style(style.Width(func() style.Length {
		w := c.Size().Get().Width
		return style.Px(w - 2*bodyPadXFor(w) - theme.ScrollbarW)
	}), style.Padding(64, 20, 64, 20), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Text(text).Style(style.FontSize(theme.TextSM), style.TextColor(theme.TextTertiary))
	})
}

// 关注页的两个一级分区。
const (
	followsSectionStreamers = iota
	followsSectionSubs
	followsSectionWatch
)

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
	return normalizeFollowsSectionOrder(a.getFollowsSectionOrder())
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
	a.setFollowsSectionOrder(order)
	a.markDirty()
}

// followsRowKey 是关注页二级分级那一行的身份：分区 + 顶栏平台顺序 +
// 有关注的平台。删掉某平台最后一条关注后，筛选条要少那枚胶囊，选中值也要
// 跟着收拢，所以平台集合变了这一行必须换代。
type followsRowKey struct {
	section int
	order   string
	plats   string
}

// followsPanel 是关注页顶部的分区面板：一级分区 + 当前分区的二级分级。
//
// 外壳和首页的 categoryBar 同一块材质（RadiusXL + 受光边、不描边，
// 三行之间 gap 10），这样从平台页切到关注页正文起点不跳。
func (a *App) followsPanel() {
	panel := ui.Column().Style(style.Gap(10), style.Padding(12, 14, 14, 14), style.Radius(theme.RadiusXL), style.Background(theme.BgSecondary))
	panel.Style(style.Shadow(func() style.BoxShadow {
		return style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: colorNow(theme.TopLight)}
	}))

	// 两行都在面板里：构建上下文靠 Children 切换，直接平铺在函数体里的话
	// 它们是外层 Column 的兄弟，面板本身成了一个空盒子——屏幕上就是一条
	// 什么都不装的白带，两行掉在它下面。
	panel.Children(func() {
		a.followsSectionRow()
		// 第二行按一级分区换代：它是内容，切分区就换一套。写死成建视图那一刻
		// 的分区，切过去看见的还是上一区的筛选条。
		// 顺序指纹一起进键：平台筛选条与订阅 chip 的平台胶囊都按顶栏顺序排，
		// 拖完顶栏 tab 这行得当场重排，等不到切走再回来。
		ui.DynamicOn(func() followsRowKey {
			return followsRowKey{
				section: a.getFollowsSection(),
				order:   a.platformOrderKey(),
				plats:   strings.Join(a.followsPlatforms(), ","),
			}
		}, func(k followsRowKey) {
			switch k.section {
			case followsSectionSubs:
				a.subscribeRow()
			case followsSectionWatch:
				// 墙上不加常驻工具条：正在播谁由灵动岛承担。
			default:
				a.followsPlatformRow()
			}
		})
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
	// 顺序可拖拽重排且住在 followsSecOrder 信号上：按顺序指纹换代，拖完当场重排。
	ui.DynamicOn(func() string { return a.sectionOrderKey() }, func(string) {
		a.followsSectionRowBody()
	})
}

// followsSectionRowBody 按当前顺序建一行一级分区 tab。
func (a *App) followsSectionRowBody() {
	// 行按 sectionOrderKey 换代，这里取当下顺序建一次。
	order := ui.Untrack(a.followsSectionOrder)
	names := make([]string, len(order))
	for i, id := range order {
		names[i] = followsSectionNames[followsSectionOf(id)]
	}
	box := measureRow(names, groupFont, labelWeight, groupTabPadH, groupGap, 0)
	a.followsSectionBox = box

	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		// 选中位与右侧工具都读信号：切分区只写字段，滑块和工具条得自己跟。
		picked := func() int {
			cur := a.getFollowsSection()
			for i, id := range order {
				if followsSectionOf(id) == cur {
					return i
				}
			}
			return 0
		}
		ui.Row().Style(style.Gap(groupGap)).Children(func() {
			sliderAt("follows-section-slide", box, picked,
				groupTabH, theme.RadiusMD, theme.AccentSoft)
			for _, id := range order {
				a.followsSectionTab(id, func() bool { return followsSectionOf(id) == a.getFollowsSection() })
			}
		})

		ui.Box().Style(style.Grow(1))

		// 悲鸣观测这一屏右侧不再挂任何开关：停不停由导航决定（进播放页不停、
		// 离开墙才停），不交给用户选（2026-11-25 去掉「暂离时省流量」）。
		ui.Show(func() bool { return a.getFollowsSection() == followsSectionStreamers }, func() {
			a.followsActions()
		})
	})
}

// followDotKey 是关注页上「在线点 + 脉冲环」的元素身份。
//
// 必须带房间号：脉冲环的 Keyframes 绑在元素身份上，身份重合时两个主播共用
// 一份动画状态。原来的键是 平台|昵称|分区，而关注页可以被搜索词过滤——
// 同一平台同昵称不同房间的两条（改名前后、或多房间主播）会撞在一起。
func followDotKey(s Streamer) string {
	return "live-" + s.Platform + "|" + s.RoomID + "|" + s.Name + "|" + s.Category
}

// followsSectionTab 是一级分区的一枚 tab。选中态的底色由滑块画。
//
// 拖动重排和顶栏平台 tab 同一套语言：拖起来的那枚带着自己的底色走，
// 指针经过的目标描一圈 accent 内阴影，松手时一次落位。三种状态都是
// 1.0 的元素状态——悬停交给 s.Hover，拖动与拖入由回调写进两枚信号。
func (a *App) followsSectionTab(id string, selected func() bool) {
	section := followsSectionOf(id)
	name := followsSectionNames[section]
	dragging := ui.NewSignal(false)
	over := ui.NewSignal(false)

	tab := ui.Box().
		Style(style.Height(groupTabH), style.Padding(0, groupTabPadH, 0, groupTabPadH), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
		// 选中项的底由滑块画，指针经过才铺一层：hoverFillWhenNot 在选中期间
		// 整层悬停样式不挂，免得上一次悬停的颜色淡出一块灰。
		Style(hoverFillWhenNot(selected, theme.FillQuaternary)).
		Group().
		// 拖动中的那一格必须带着自己的底色走：选中态平时由兄弟节点上的滑块
		// 画，文字一旦离开它，AccentInk 就落在面板底上，夜间那几套会黑叠黑。
		Style(style.Dynamic(func() style.Attr {
			if !dragging.Get() {
				return style.Attr{}
			}
			return style.Of(
				style.Shadow(
					style.BoxShadow{Y: 6, Blur: 16, Color: colorNow(theme.ShadowPanel)},
					style.BoxShadow{Y: 2, Blur: 6, Color: colorNow(theme.ShadowContact)},
				),
				style.Background(colorNow(theme.FillQuaternary)),
			)
		})).
		// selected 是建视图期的常量，所以两条一起写在条件里：s.When 里再套
		// s.When 会 panic（内层的属性表是常量）。
		Style(style.Dynamic(func() style.Attr {
			if dragging.Get() && selected() {
				return style.Background(colorNow(theme.AccentSoft))
			}
			return style.Attr{}
		})).
		// 拖到谁身上谁描一圈内边，落位前就看得见目标。
		Style(style.Dynamic(func() style.Attr {
			if over.Get() {
				return style.Shadow(style.BoxShadow{Spread: 1, Color: colorNow(theme.Accent).Mix(style.Transparent, .35), Inset: true})
			}
			return style.Attr{}
		})).
		Label(name)
	// 用 OnClick 推迟：selectFollowsSection 改的是分区，而这一帧后面的内容区
	// 正是按它建的。内联改会让滑块（按旧值算的选中位）和内容错开一帧。
	tab.OnClick(func() { a.selectFollowsSection(section) })
	tab.Drag(id)
	tab.OnDragging(func(on bool) { dragging.Set(on) })
	tab.OnDragOver(func(_ string, in bool) { over.Set(in) })
	tab.OnDrop(func(v string, _ ui.Point) {
		if v != "" && v != id {
			a.moveFollowsSection(v, id)
		}
	})
	tab.Children(func() {
		// 选中压过悬停：选中项常态与经过都取强调色（见 pickInk），其余常态
		// 次级、指针经过提亮一档。
		ui.Text(name).Style(style.FontSize(groupFont)).
			Style(pickInk(selected, theme.TextSecondary, theme.TextPrimary, theme.AccentInk)).
			Style(pickWeight(selected))
	})
}

// selectFollowsSection 切一级分区：内容层换代。
func (a *App) selectFollowsSection(i int) {
	if i == a.getFollowsSection() {
		return
	}
	a.navFlip(a.ensureFollowsSeq())
	a.setFollowsSection(i)
	switch i {
	case followsSectionStreamers:
		// 从「订阅分区」或「悲鸣观测」切回关注主播，也是「进来看关注列表」
		// 的一条路：路由没变，Shell 的边沿看不到它，得在这里补一次。
		// 门槛和路由那条一样（30s），连着切来切去不会变成连环请求。
		a.FollowsEntered()
	case followsSectionSubs:
		// 进入订阅分区时按 TTL 复核，过期就刷新首屏。
		a.ensureSubFeed()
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
	// 收拢不在视图体里写（1.0 里视图体写信号是错），由删关注的写口做。
	// 这一行按 followsRowKey（分区 + 平台顺序 + 关注平台集）换代，这里取当下值建一次。
	followsIDs := append([]string{""}, ui.Untrack(a.followsPlatforms)...)
	followsNames := make([]string, len(followsIDs))
	for i, id := range followsIDs {
		followsNames[i] = "全部"
		if id != "" {
			followsNames[i] = platformLabel(id)
		}
	}
	box := measureChips(followsNames, theme.TextSM, labelWeight, 15, 6, 0)
	a.followsBox = box

	ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Padding(2)).Scrollbars(false).Children(func() {
		ui.Row().Style(style.Gap(6)).Children(func() {
			// 选中位读信号：换平台筛选只写字段，滑块得自己滑过去。
			picked := func() int {
				cur := a.getFollowsPlatform()
				for i, id := range followsIDs {
					if id == cur {
						return i
					}
				}
				return 0
			}
			sliderAt("follows-slide", box, picked, 34, theme.RadiusFull, theme.Accent)
			for i := range followsIDs {
				a.followsPlatformChip(followsIDs[i], followsNames[i], box.w[i])
			}
		})
	})
}

// followsActions 是「关注主播」上的页内搜索与刷新。
//
// 1.0 里搜索框的宽度、边框、清空键全都绑在信号上：输入框本身只吃
// *ui.Signal[string]，展开开关与搜索词各一枚，宽度与边框在样式闭包里读它们。
func (a *App) followsActions() {
	q := a.ensureFollowsQuery()
	openSig := a.ensureFollowsSearchOpen()
	ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
		// 搜索框：34 高、图标在左，真输入框。动效跟分区搜索同一套：常态 176，
		// 聚焦或有输入时 240ms 展开到 220。静态不描边，聚焦才画。
		search := ui.Row().
			Style(style.Height(34), style.Padding(0, 8, 0, 11), style.Gap(7), style.Radius(theme.RadiusFull), style.Background(theme.FillQuaternary), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorText)).
			Style(style.Width(func() float32 {
				if openSig.Get() || q.Get() != "" {
					return catSearchWide
				}
				return catSearchW
			})).
			// 宽度走 Reveal 240ms；描边颜色是另一条 Chrome 190ms 的过渡，
			// 单槽的 ui.Animate 只能挂一类，所以描边画在下面那层子元素上。
			Style(ui.Animate(&ui.Transition{Animation: theme.Reveal(), Width: true}))
		search.Children(func() {
			// 描边层：铺满、不吃输入，颜色闭包里读自己有没有焦点。
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Radius(theme.RadiusFull), style.BorderWidth(1)).PassThrough(true).
				Style(style.BorderColor(func() style.Color {
					if search.FocusWithin() {
						return colorNow(theme.AccentInk)
					}
					return style.Transparent
				})).
				Style(ui.Animate(&ui.Transition{Animation: theme.Chrome(), Colors: true}))
			ui.Icon(iconSearch).Style(style.FontSize(14), style.TextColor(theme.TextTertiary))
			input := ui.TextInputBase(q).
				Placeholder("搜索主播").
				OnTextKey(func(k ui.TextKey) bool {
					// 和顶栏搜索、分区搜索一致：一次 Esc 清空并把搜索框收回去。
					// 不能靠 CancelFocus——它只清待处理请求，放不掉已生效焦点。
					if k.Key != ui.KeyEscape {
						return false
					}
					a.setFollowsQuery("")
					a.setFollowsSearchOpen(false)
					return true
				}).Style(style.FontSize(theme.TextXS), style.Grow(1), style.PlaceholderColor(theme.TextTertiary)).Ref(&a.FollowsSearch).
				Label("搜索已关注的主播")
			// 焦点落在输入框上，不在外面这层 Row 上；OnFocus 挂在 Row 上
			// 一次也不会来。展开走聚焦边沿一次，Esc 之后不再翻回来；失焦
			// 把开关关掉——关注页没有浮层可以借 Dismissed。
			input.OnFocus(func(in bool) { a.setFollowsSearchOpen(in) })
			input.OnFocusLeave(func() { a.setFollowsSearchOpen(false) })

			// 有词才有清空键：Show 在 1.0 里会跟着信号开关，关掉时那一格
			// 整块离场，而不是被建一次就再也不动。
			ui.Show(func() bool { return q.Get() != "" }, func() {
				ui.Box().
					Style(style.Width(18), style.Height(18), style.Radius(9), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Opacity(func() float32 {
						return boolF(q.Get() != "")
					})).
					Style(hoverFill(theme.FillTertiary)).
					OnClick(func() { a.setFollowsQuery("") }).
					Label("清空关注搜索").
					Children(func() {
						ui.Icon(iconX).Style(style.FontSize(12), style.TextColor(theme.TextTertiary))
					})
			}, func() { ui.Box() })
		})

		// 刷新：28×28 的一枚圆按钮，busy 时带进度环。
		// 外面不再套胶囊——面板本身就是容器，叠第二层底会在同色上留一道边。
		a.followsAction(iconSync, a.refreshFollowsManual)
	})
}

// ensureFollowsQuery 是搜索词的唯一状态：筛选逻辑、输入框与清空键都读它。
func (a *App) ensureFollowsQuery() *ui.Signal[string] {
	if a.followsQuerySig == nil {
		a.followsQuerySig = ui.NewSignal("")
	}
	return a.followsQuerySig
}

// setFollowsQuery 是搜索词的唯一写入口。
func (a *App) setFollowsQuery(q string) {
	a.ensureFollowsQuery().Set(q)
}

// ensureFollowsSearchOpen 是搜索框展开开关的唯一状态。
func (a *App) ensureFollowsSearchOpen() *ui.Signal[bool] {
	if a.followsSearchOpenSig == nil {
		a.followsSearchOpenSig = ui.NewSignal(false)
	}
	return a.followsSearchOpenSig
}

// setFollowsSearchOpen 是搜索框展开开关的唯一写入口。
func (a *App) setFollowsSearchOpen(open bool) {
	a.ensureFollowsSearchOpen().Set(open)
}

// subscribeFeed 是「订阅分区」的内容层：当前选中订阅项的房间列表。
func (a *App) subscribeFeed() {
	// followsFeed 的键（followsFeedKeyNow）带着分区、选中 chip 与活动平台，
	// 这里取当下值建一次。
	chips := ui.Untrack(func() []subChip { return a.subChips() })
	if len(chips) == 0 {
		a.subscribeEmpty()
		return
	}
	idx := ui.Untrack(a.getSubIndex)
	if idx < 0 || idx >= len(chips) {
		idx = 0
	}
	if a.LiveMode {
		a.ensureSubFeed()
		// 失败提示跟着这一层的列表状态走：错误是后台回包写的信号。
		ui.DynamicOn(func() string { return a.getSubErr() }, func(err string) {
			if err != "" {
				a.errorBar(err, a.retrySubFeed)
			}
		})
		a.grid(func() []Streamer { return a.getSubRooms() }, a.loadMoreSubRooms, gridView{
			source: gridSubs,
			retry:  a.retrySubFeed,
		})
		return
	}
	a.grid(func() []Streamer { return a.feedFor(a.activeSub(chips[idx])) }, nil)
}

// followsGrid 是主播行列表。
//
// 用 ui.GridView：列数按最小列宽 248 随可用宽度增减，行高固定 60（40 头像 + 上下
// 各 10 的 padding），只建可见的那些行。以前是 s.Scroll 里铺一整张 ui.Grid，
// 关注多少就每帧建多少行。
//
// 行交出去的是 Memo 而不是当场算好的切片：GridView 收到 []T 时只 set 一次，
// 关注状态刷新回来、搜索词变了，它都不会再看第二眼。空态与网格之间的切换
// 由 followsFeed 的键负责。
func (a *App) followsGrid() {
	const (
		minW = float32(248)
		rowH = float32(60)
	)
	// 行的身份跟主播走，不跟位置走。这份 list 会被搜索词过滤：用下标当 key 时
	// 中间少一条，后面每一行的身份都左移一格，底色动画和右键菜单就会落到另一
	// 行上。同名同房间的重复项（Mock / 老记录）用出现序号区分。
	//
	// 身份随条目一起交出去，不另存一份平行数组：1.0 的 GridView 按 key 认行，
	// 列表换了内容它自己按身份对齐，滚动位置和已建的行都跟着走。
	rows := ui.NewMemoFunc(func() []followRow {
		_ = a.listVerNow()
		list := a.followsList()
		seen := make(map[string]int, len(list))
		out := make([]followRow, len(list))
		for i, s := range list {
			id := followRowID(s)
			out[i] = followRow{key: followRowKey(id, seen[id]), streamer: s}
			seen[id]++
		}
		return out
	}, sameFollowRows)
	// 复刻升级前旧 GridView 的格子几何：
	//   · 行间距 8、首行上方 4（旧 GridView 内部 gap = t.Space(2)，行带
	//     PaddingY(gap/2)）；
	//   · 每格 2px 透明描边（旧 cell Border(2, transparent)），所以行内容
	//     四边各内缩 2；旧网格表头多了 8 的右侧余量（行宽与位置逐列对齐
	//     升级前：x 16/297.87/579.73/861.6，宽 269.87）。
	// 1.0 的 GridView 默认带 8 网格内边距与 6 单元格内边距，且没有描边；
	// 这里用网格自身的 padding 和行上的绝对定位把旧几何补回来。
	// 1.0 的网格行高 = CellSize 高 + Gap（旧网格是 60 内容 + 4 上下
	// 行内边距 + 2 描边，行距 72），列间距 8。格子外框给 64 高、内容仍
	// 60（升级前 listItem 是 60），往上多出的 4 由行内 2 下探补回。
	ui.GridView(rows, func(r followRow) string { return r.key }, func(r followRow, lr ui.ListRow) {
		// 1.0 的格子默认 Overflow Clip，升级前那一行底色会下探 2px 到
		// 格子外面，Clip 会把它切掉；升级前没有裁切，这里放开。
		// 单元格内距用 2（横向共 4）：旧网格格子是 2px 透明描边，同样在
		// 行里占 4px 基准；最后一个空位没有这 4px，列宽才会比满行宽 0.8。
		lr.Element().Style(style.Overflow(style.Visible), style.Height(rowH), style.Padding(2))
		a.followsRow(r.key, r.streamer)
	}).CellSize(minW, rowH+4).Style(style.Grow(1), style.Gap(8), style.Padding(4, 0, 0, 0))
}

// sameFollowRows 报告两行关注是不是同一份内容。
func sameFollowRows(x, y []followRow) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// followRow 是关注网格的一格：身份和它画的主播。
type followRow struct {
	key      string
	streamer Streamer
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
		Style(style.Position(style.Absolute), style.Left(2), style.Top(2), style.Right(2), style.Height(60), style.Gap(12), style.Padding(10, 12, 10, 12), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer)).
		Label("关注的主播 " + s.Name)
	// 行底色的过渡是 background-color 190ms ease-out，
	// 鼠标扫过列表是整片渐亮，不是一格一格地闪。
	row.Style(hoverFill(theme.FillQuaternary))
	// 昵称在整行悬停时染成强调色（不只是指针压在那行字上）：和行底色同一族
	// 动效，所以单独记一份行的悬停态给文字绑定。
	hovered := ui.NewSignal(false)
	row.OnHover(func(in bool) { hovered.Set(in) })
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
				ui.Image(images.At(src)).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(theme.RadiusFull))
			} else {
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
					Style(style.Position(style.Absolute), style.Right(-1), style.Bottom(-1), style.Width(15), style.Height(15), style.Radius(theme.RadiusFull), style.BorderWidth(2), style.BorderColor(theme.StatusOnline), style.Origin(.5, .5))
				if ui.Untrack(c.Preferences).ReduceMotion {
					// reduced motion 下关掉脉冲，只留静态绿点
					ring.Style(style.Opacity(0))
				} else {
					// 相位仍由 Loop 推进，但值在样式绑定里取：1.0 的变换是属性，
					// 每帧的 scale/alpha 走闭包，元素自己跟上。
					pulse := ui.Loop(2*time.Second, ui.Linear)
					ring.Style(style.ScaleX(func() float32 { sc, _ := livePulse(pulse.Get()); return sc })).
						Style(style.ScaleY(func() float32 { sc, _ := livePulse(pulse.Get()); return sc })).
						Style(style.Opacity(func() float32 { _, a := livePulse(pulse.Get()); return a }))
				}
			}

			dot := ui.Box().Key(dotKey+"-dot").
				Style(style.Position(style.Absolute), style.Right(0), style.Bottom(0), style.Width(13), style.Height(13), style.Radius(theme.RadiusFull), style.BorderWidth(2), style.BorderColor(theme.BgSecondary))
			if s.Live {
				dot.Style(style.Background(theme.StatusOnline))
			} else {
				dot.Style(style.Background(theme.StatusOffline))
			}
		})

		ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
			// 名字同样是 190ms 过渡：hover 时才慢慢染成强调色
			ui.Text(s.Name).
				Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.SingleLine(true)).
				Style(style.TextColor(func() style.Color {
					if hovered.Get() {
						return colorNow(theme.AccentInk)
					}
					return colorNow(theme.TextPrimary)
				}), ui.Animate(&ui.Transition{Animation: theme.Chrome(), Colors: true}))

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
func (a *App) followsAction(ico *ui.SVG, on func()) {
	now := func() followRefresh { return a.followRefreshNow() }
	// 在不在刷、刷到第几条都挂在字段的版本信号上：点了刷新当场降透明度、圆环当场走。
	busy := func() bool { return now().busy }

	// 按钮有 aria-label / title，读屏和自动化都靠它认按钮
	btn := ui.Box().
		Style(style.Width(28), style.Height(28), style.Radius(theme.RadiusFull), style.Align(style.Center), style.Justify(style.Center)).
		Label(func() string { return now().label() })
	// 禁用态走样式层：降透明度、光标变回箭头、不再有悬停反馈。
	btn.Style(style.Opacity(func() float32 {
		if busy() {
			return .72
		}
		return 1
	}))
	btn.Style(style.Cursor(func() style.CursorShape {
		if busy() {
			return style.CursorDefault
		}
		return style.CursorPointer
	}))
	btn.Style(hoverFillWhenNot(busy, theme.FillTertiary))
	btn.OnClick(func() {
		if !a.getfollowsBusy() {
			on()
		}
	})

	// 进度环：值走 AnimateTo（stroke-dashoffset 220ms），不刷时拉回 0，
	// 否则下一轮会从上一次的满格倒着缩回来。
	ring := ui.AnimateTo(func() float32 { return now().progress() }, theme.EaseOut(followsRingDur))
	// Draw 读的是 Peek：它不是绑定，读一个动画值不会自己重画。空闲时不画，
	// 圆环的底轨也就不会常驻在这颗按钮上。
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		if !now().busy {
			return
		}
		refreshRing(p, r, ring.Peek())
	})
	// 画的内容读的是动画值，值变了得让引擎重画这一块。
	ui.Watch(ring.Get, func(_, _ float32) { btn.Repaint() })

	// 角度常驻在同一颗图标上：busy↔idle 不重建元素，停转时才能从当前角度
	// 收尾。旋转走 LivePose（画时值），不和图标 hover 的颜色过渡抢单槽。
	angle := ui.NewAnimated(0, followsSpinStop)
	spinFrames := []ui.Keyframe{
		{At: 0, Value: 0},
		{At: theme.SpinPeriod, Value: 360, Ease: ui.Linear},
	}
	ui.Watch(busy, func(on, _ bool) {
		if on {
			// 刷新中：0.8s 匀速转一圈，兼作进度提示；RepeatForever 只在
			// busy 时跑，空闲时没有帧循环。
			angle.Play(spinFrames, ui.KeyframeOptions{Repeat: ui.RepeatForever})
			return
		}
		// 从停前那一格接着按 500ms 过渡滑回正位，不是啪地跳回 0。
		angle.Jump(angle.Peek())
		angle.Animate(0, followsSpinStop)
	})
	btn.Group()
	btn.Children(func() {
		ui.Icon(ico).
			Style(style.FontSize(16), hoverInk(theme.TextSecondary, theme.TextPrimary)).
			Style(ui.LivePose(ui.AnimatedPose{Rotate: angle}))
	})
}

// followsAction 的进度环与收尾动画度量。
const (
	// RingProgress size=26 / stroke=2
	followsRingSize   float32 = 26
	followsRingStroke float32 = 2
	// .indicator 的 transition: stroke-dashoffset 220ms var(--ease-out)
	followsRingDur = theme.MotionToggle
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
	p.StrokePath(&track, followsRingStroke, colorNow(theme.TextSecondary).Alpha(0.26))
	if v > 0 {
		arc := arcPath(cx, cy, rad, 0, v)
		p.StrokePath(&arc, followsRingStroke, colorNow(theme.AccentInk))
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
func (a *App) followsPlatformChip(id, label string, w float32) {
	// 选中与否读信号：1.0 的视图只建一次，写死成建视图那一刻的布尔，
	// 换筛选后字色、字重、悬停底全停在旧的那一档。
	picked := func() bool { return a.getFollowsPlatform() == id }
	// 高度 34 和订阅页的 chip 一致：同一条胶囊条里的东西要同一个身高
	chip := ui.Box().Style(style.Height(34), style.Padding(0, 15, 0, 15), style.Radius(theme.RadiusFull), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.BorderWidth(1), style.BorderColor(style.Transparent)).Label("关注筛选:" + label).
		Group().
		// 数据规模不常驻：指针停在这枚胶囊上才出「N 位主播 · N 正在直播」。
		// 必须传取词的函数：输入搜索词、刷新关注状态之后，悬停提示要跟着变；
		// 传建视图那一刻算好的字符串，提示就永远报旧数字。
		Tooltip(func() string { return a.followsChipTip(id) })

	// 选中态由滑块画：同一块材质滑过去，而不是旧的白一下、新的亮一下。
	// 未选中不画底——底下一有颜色，就会把正在经过的滑块整块盖住。
	// 点下去的那一帧同样不画（这一帧滑块还在上一格），见 hoverFillWhenNot。
	chip.Style(hoverFillWhenNot(picked, theme.FillTertiary))
	chip.OnClick(func() {
		a.navFlip(a.ensureFollowsSeq())
		a.setFollowsPlatform(id)
		a.markDirty()
	})
	chip.Children(func() {
		ui.Text(label).Style(style.FontSize(theme.TextSM)).
			Style(pickInk(picked, theme.TextSecondary, theme.TextPrimary, theme.AccentText)).
			Style(pickWeight(picked))
	})
}

// followsChipTip 是一枚筛选项的悬停提示：这组筛选下有多少主播、多少在播。
// id 为空表示「全部」。搜索词生效时只报匹配数，和列表口径一致——
// 提示说的数字必须是屏幕上这份列表的数字，不然就成了两套统计。
func (a *App) followsChipTip(id string) string {
	base := a.getStreamers()
	if a.LiveMode {
		base = a.followStreamers()
	}
	keyword := strings.ToLower(strings.TrimSpace(a.getFollowsQuery()))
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
	for _, r := range a.getFollows() {
		present[r.Platform] = true
	}
	out := make([]string, 0, len(present))
	for _, id := range a.getPlatformOrder() {
		if present[id] {
			out = append(out, id)
		}
	}
	return out
}

// clampFollowsPlatform 把平台筛选收拢到「当前确实有关注的平台」里，
// 和 clampSubIndex 一个思路：筛选项消失时，选中值不能留在已删除的平台上。
func (a *App) clampFollowsPlatform() {
	if a.getFollowsPlatform() == "" {
		return
	}
	for _, id := range a.followsPlatforms() {
		if id == a.getFollowsPlatform() {
			return
		}
	}
	a.setFollowsPlatform("")
}

// followsList 是关注页在当前平台筛选和搜索词下显示的主播。
//
// 真实数据模式下数据源是关注记录本身（关注了什么就显示什么），
// 视图测试没有关注记录时退回示例池。关键字按昵称包含匹配。
func (a *App) followsList() []Streamer {
	base := a.getStreamers()
	if a.LiveMode {
		base = a.followStreamers()
	}
	if a.getFollowsPlatform() != "" {
		id := a.getFollowsPlatform()
		filtered := make([]Streamer, 0, 16)
		for _, s := range base {
			if s.Platform == id {
				filtered = append(filtered, s)
			}
		}
		base = filtered
	}

	keyword := strings.ToLower(strings.TrimSpace(a.getFollowsQuery()))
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
