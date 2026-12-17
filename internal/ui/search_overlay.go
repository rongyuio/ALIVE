package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 顶栏搜索浮层。
//
// 浮层挂在搜索按钮下方（top: 100% + 10, right: 0，宽 380, padding 8, 圆角 12）。
// 原生这边用 MyGo 的 PopoverBase：位置由锚点算，
// 点外部 / Esc 关闭也交给它，不用自己写全局监听。
const (
	searchPanelW  float32 = 380
	searchFieldH  float32 = 38
	searchListMax float32 = 300
)

// searchPlaceholder / searchHint 的文案按平台分：
// 四个平台里只有抖音不收关键词，文案也不同。
func searchPlaceholder(platform string) string {
	if platform == "douyin" {
		return "输入抖音直播间号"
	}
	return "搜索关键词或直播间号"
}

func searchHint(platform string) string {
	if platform == "douyin" {
		return "抖音仅支持直播间号，输入后按 Enter 进入"
	}
	return "支持关键词与直播间号，↑↓ 选择，Enter 打开"
}

// searchHit 是一条搜索结果：命中项在哪个池子里的下标，以及它本身。
type searchHit struct {
	Remote bool // true 表示来自 a.getRemote()（接口回来的真实直播间）
	Index  int
	S      Streamer
}

// searchAvailable 报告当前顶栏搜索键是否该出现。
//
// 这颗搜索只搜「当前平台的在播房间」——它按 a.Platform 走接口。而
// 「关注」页聚合的是好几家的主播（关注主播 + 订阅分区），在那上面
// 没有「当前平台」可言，点了只能搜出上一家平台的结果，所以不摆。
//
// 注意：这不等于这两个页面不该有搜索。「在这份列表里找某个主播」
// 照样成立，它们各自带一个页内搜索框（followsBar / subscribeSearch），
// 过滤的是屏幕上这份列表，不发接口。两者的区别是范围，不是有无。
func (a *App) searchAvailable() bool {
	return a.activeTab() != "follows"
}

// searchButton 是顶栏右侧那颗搜索图标按钮，同时是浮层的锚点。
//
// 顶栏不常驻输入框——常驻输入框会把宽度撑开、顶到中间的灵动岛。
func (a *App) searchButton() {
	// 开着压过悬停、悬停压过常态：三档各一层，指针状态交给样式层。
	open := a.searchFlag().Signal()
	btn := ui.Box().
		Style(style.Width(chromeH), style.Height(chromeH), style.Radius(theme.RadiusFull),
			style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
		Style(style.Dynamic(func() style.Attr {
			return style.Of(
				style.Background(style.Transparent),
				style.Hover(style.Background(colorNow(theme.FillTertiary))),
				style.When(open.Get, style.Background(colorNow(theme.FillSecondary))),
				inkFade(),
			)
		})).
		Label("搜索")
	btn.OnClick(func() { a.searchFlag().Toggle() })

	btn.Group()
	btn.Children(func() {
		// 打开压过悬停：打开时图标是强调色，不随指针变。
		ui.Icon(iconSearch).
			Style(style.FontSize(18)).
			Style(style.Dynamic(func() style.Attr {
				if open.Get() {
					return style.TextColor(colorNow(theme.AccentInk))
				}
				return hoverInk(colorNow(theme.TextSecondary), colorNow(theme.TextPrimary))
			}))
	})

	ui.PopoverBase(btn, open, func(panel ui.Element) {
		panel.Style(
			style.Width(func() style.Length { return style.Px(a.searchPanelWidth()) }), style.Padding(8), style.Gap(6),
			style.Radius(theme.RadiusMD), style.Background(theme.BgElevated),
			style.BorderWidth(1), style.BorderColor(theme.Border),
			style.Shadow(func() []style.BoxShadow {
				return []style.BoxShadow{
					{Y: 22, Blur: 56, Spread: -22, Color: colorNow(theme.ShadowPanel)},
					{Y: 4, Blur: 12, Color: colorNow(theme.ShadowContact)},
				}
			}))
		a.searchPopover()
	}, ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 10})
	// 点外部关掉浮层时把词也清掉：下一次打开是干净的。
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if !isOpen {
			a.setSearchQuery("")
		}
	})
}

func (a *App) searchPanelWidth() float32 {
	// Peek：面板宽度按当下窗口算，跟着窗口走的活值由绑定的函数承担。
	w := ui.Current().Size().Get().Width
	if w-24 < searchPanelW {
		return w - 24
	}
	return searchPanelW
}

// searchPopover 是浮层内容：输入框 + 结果列表 + 底部提示。
func (a *App) searchPopover() {
	// 查询词或平台变了就在这里起一次防抖请求；没变则什么都不做
	a.syncSearch()

	// ---- 输入框：38 高、圆角 8、fill-quaternary 底，描边只在聚焦时出现
	query := a.ensureSearchQuery()
	// 浮层只在打开那一刻构建一次：键入后由这条 Watch 触发一次防抖搜索。
	ui.Watch(query.Get, func(_, _ string) {
		a.syncSearch()
	})
	field := ui.Row().
		Style(style.Height(searchFieldH), style.Padding(0, 10, 0, 10), style.Gap(8),
			style.Radius(theme.RadiusXS), style.Background(theme.FillQuaternary),
			style.Align(style.Center), style.Justify(style.Center),
			style.BorderWidth(1), style.BorderColor(style.Transparent),
			style.Dynamic(func() style.Attr {
				return style.FocusWithin(style.BorderColor(colorNow(theme.AccentInk)))
			}),
			ui.Animate(&ui.Transition{Animation: theme.Chrome(), Colors: true}))

	field.Children(func() {
		ui.Icon(iconSearch).Style(style.FontSize(15), style.TextColor(theme.TextTertiary))
		ui.TextInputBase(query).
			Placeholder(searchPlaceholder(a.viewPlatform())).
			OnTextKey(a.searchKey).Style(style.FontSize(theme.TextSM), style.Grow(1), style.PlaceholderColor(theme.TextTertiary)).
			Label("搜索直播间").
			AutoFocus()

		// 加载中转圈；不在加载且有关键词时才给清空按钮。
		// SearchLoading 是信号（syncSearch 与回包写它），这里读同一个信号
		// 的那份摘要——直接读字段的话视图建一次就冻在 false 上。
		ui.Show(func() bool { return a.getSearchLoading() }, func() { spinner(14) })
		ui.Show(func() bool { return !a.getSearchLoading() && query.Get() != "" }, func() {
			clear := ui.Box().
				Style(style.Width(22), style.Height(22), style.Radius(11), style.Align(style.Center),
					style.Justify(style.Center), style.Cursor(style.CursorPointer)).
				Style(hoverFill(theme.FillTertiary)).
				Label("清空搜索")
			clear.Group()
			clear.OnClick(func() { a.setSearchQuery("") })
			clear.Children(func() {
				ui.Icon(iconX).Style(style.FontSize(12), hoverInk(theme.TextTertiary, theme.TextPrimary))
			})
		})
	})

	// 面板只看「有没有输入」：没结果也要露出来，才能给出空态文案。
	ui.Show(func() bool { return strings.TrimSpace(query.Get()) != "" }, a.searchResults)

	// ---- 底部提示是「平台名 · 平台文案」
	ui.Textf("%s · %s", platformLabel(a.viewPlatform()), searchHint(a.viewPlatform())).
		Style(style.FontSize(theme.Text2XS), style.LetterSpacing(0.02), style.TextColor(theme.TextTertiary), style.Padding(0, 8, 2, 8), style.SingleLine(true))
}

// searchResults 是结果区：11px 标题 + 计数胶囊 + 最多 300 高的列表。
//
// 三种内容态：错误原样给出、无结果给空态文案、
// 加载中且还没有结果时只留头部（此时列表是空的）。
//
// 整块按结果集的摘要换代：浮层是打开那一刻建的一次性内容，而结果是晚到的，
// 不换代的话输入完屏幕上永远停在「0 条 / 未找到结果」。
func (a *App) searchResults() {
	ui.DynamicOn(func() searchViewKey { return a.searchViewKeyNow() }, func(searchViewKey) {
		a.searchResultsBody()
	})
}

// searchResultsBody 按这一代的结果画结果区。
func (a *App) searchResultsBody() {
	hits := a.searchHits()

	count := fmt.Sprintf("%d 条", len(hits))
	if a.getSearchLoading() {
		count = "搜索中"
	}
	ui.Row().Style(style.Padding(4, 8, 6, 8), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Text("搜索结果").Style(style.FontSize(theme.Text2XS), style.FontWeight(600), style.LetterSpacing(0.04), style.TextColor(theme.TextTertiary), style.Grow(1))
		badge := ui.Row().Style(style.Height(18), style.Padding(0, 7, 0, 7), style.Radius(theme.RadiusFull), style.Background(theme.FillQuaternary), style.Align(style.Center), style.Justify(style.Center))
		badge.Children(func() {
			ui.Text(count).Style(style.FontSize(10), style.FontWeight(600), style.TextColor(theme.TextTertiary), style.FontFeatures("tnum"))
		})
	})

	switch {
	case a.getSearchErr() != "":
		ui.Text(a.getSearchErr()).Style(style.FontSize(theme.TextSM), style.TextColor(theme.TextSecondary), style.TextAlign(style.Center), style.Padding(20, 12, 20, 12), style.Grow(1))
		return
	case len(hits) == 0:
		if a.getSearchLoading() {
			return
		}
		text := "未找到结果，试试直接输入房间号"
		if a.viewPlatform() == "douyin" {
			text = "未找到该直播间，请检查直播间号"
		}
		ui.Text(text).Style(style.FontSize(theme.TextSM), style.TextColor(theme.TextSecondary), style.TextAlign(style.Center), style.Padding(20, 12, 20, 12), style.Grow(1))
		return
	}

	ui.ScrollView().Style(style.MaxHeight(searchListMax)).Children(func() {
		ui.Column().Style(style.Gap(2)).Children(func() {
			for i, hit := range hits {
				a.searchItem(i, hit)
			}
		})
	})
}

// searchItem 一条结果。高亮跟着 SearchHit 信号走：行元素不重建，键盘
// ↑↓ 只让各行的底色绑定重算，结果列表的滚动位置与行身份都留着。
func (a *App) searchItem(i int, hit searchHit) {
	active := func() bool { return a.getSearchHit() == i }
	row := ui.Row().Style(style.Padding(8, 10, 8, 10), style.Gap(11), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Cursor(style.CursorPointer)).
		Label("搜索结果:" + hit.S.Name)
	// 选中与悬停共用一处赋值：Background 是赋值不是叠加，先写选中色再被
	// 悬停底覆盖的话，键盘 ↑↓ 选中的那一行会没有底色——用户回车
	// 会跳到一条看不见的项上。常态色（选中色 / 透明）当场传进去。
	// 指针只影响绘制，不写模型。指针停在结果上时每帧写 SearchHit，会把键盘
	// ↑↓ 刚选中的项覆盖掉——用户看到的是「按 ↑↓ 没反应，挪开鼠标又好了」。
	row.Style(style.Dynamic(func() style.Attr {
		rest := style.Color(style.Transparent)
		if active() {
			rest = colorNow(theme.FillQuaternary)
		}
		return hoverFillRestOn(!active(), rest, theme.FillSecondary)
	}))
	row.OnClick(func() {
		a.setSearchHit(i)
		a.openSearchHit(hit)
	})

	row.Children(func() {
		avatarCircle(hit.S, 34)
		ui.Column().Style(style.Grow(1), style.Gap(2), style.Overflow(style.Clip)).Children(func() {
			ui.Text(hit.S.Name).Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.SingleLine(true), style.TextColor(theme.TextPrimary))
			ui.Text(hit.S.Title).Style(style.FontSize(theme.TextXS), style.SingleLine(true), style.TextColor(theme.TextTertiary))
		})
		// 开播状态点：7×7，在播是绿点 + 2px 18% 绿环
		dot := ui.Box().Style(style.Width(7), style.Height(7), style.Radius(3.5), style.Background(theme.StatusOffline))
		if hit.S.Live {
			dot.Style(style.Background(theme.StatusOnline))
			dot.Style(style.Shadow(func() style.BoxShadow {
				return style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: colorNow(theme.StatusOnline).Mix(style.Transparent, 0.82)}
			}))
		}
	})
}

// searchKey 处理输入框里的方向键 / Enter / Esc。
func (a *App) searchKey(k ui.TextKey) bool {
	hits := a.searchHits()
	switch k.Key {
	case ui.KeyEscape:
		a.setSearchQuery("")
		a.searchFlag().Set(false)
		return true
	case ui.KeyDown:
		if len(hits) == 0 {
			return false
		}
		a.setSearchHit((a.getSearchHit() + 1) % len(hits))
		return true
	case ui.KeyUp:
		if len(hits) == 0 {
			return false
		}
		a.setSearchHit((a.getSearchHit() - 1 + len(hits)) % len(hits))
		return true
	case ui.KeyEnter:
		if len(hits) > 0 && a.getSearchHit() >= 0 && a.getSearchHit() < len(hits) {
			a.openSearchHit(hits[a.getSearchHit()])
			return true
		}
		// 没有高亮项时，纯数字直接当房间号进
		if q := strings.TrimSpace(a.ensureSearchQuery().Peek()); q != "" && isRoomNumber(q) {
			a.openRoomNumber(q)
			return true
		}
		return false
	}
	return false
}

// isRoomNumber 报告关键词是不是一串纯数字（按 /^\d+$/ 判定）。
func isRoomNumber(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// searchHits 是浮层里显示的结果。
//
// 真实数据模式下完全用接口返回的结果；视图测试没有网络，
// 才退回「在当前平台的假数据池里按名字/标题/分区过滤」这套。
func (a *App) searchHits() []searchHit {
	if a.LiveMode {
		hits := make([]searchHit, 0, len(a.getSearchResults()))
		for i, s := range a.getSearchResults() {
			hits = append(hits, searchHit{Remote: true, Index: i, S: s})
		}
		return hits
	}

	q := strings.TrimSpace(a.ensureSearchQuery().Peek())
	if q == "" {
		if a.searchHitQuery != "" {
			a.searchHitQuery = ""
			a.setSearchHit(0)
		}
		return nil
	}
	if a.searchHitQuery != q {
		a.searchHitQuery = q
		a.setSearchHit(0)
	}

	var hits []searchHit
	platform := a.viewPlatform()
	collect := func(remote bool, list []Streamer) {
		for i, s := range list {
			if s.Platform != platform {
				continue
			}
			if strings.Contains(s.Name, q) || strings.Contains(s.Title, q) ||
				strings.Contains(s.Category, q) {
				hits = append(hits, searchHit{Remote: remote, Index: i, S: s})
				if len(hits) == 8 {
					return
				}
			}
		}
	}
	collect(false, a.getStreamers())
	collect(true, a.getRemote())
	return hits
}

func (a *App) openSearchHit(hit searchHit) {
	a.searchFlag().Set(false)
	a.setSearchQuery("")
	a.openRoom(hit.S)
}

// openRoomNumber 用房间号直接进播放页：没有高亮项、而关键词是纯数字时就按号码
// 直达，不等搜索接口。
func (a *App) openRoomNumber(id string) {
	room := Streamer{Platform: a.viewPlatform(), RoomID: id, Name: "直播间 " + id}
	a.searchFlag().Set(false)
	a.setSearchQuery("")
	a.openRoom(room)
}
