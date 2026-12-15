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
	Remote bool // true 表示来自 a.Remote（接口回来的真实直播间）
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

// authAvailable 报告当前顶栏该不该出现账号入口。
//
// 和 searchAvailable 同一个口径：账号是按平台的，而关注页跨好几家。
// 留在上面就会画出「上一家」的头像，而页面本身不属于那一家。
func (a *App) authAvailable() bool {
	return a.activeTab() != "follows"
}

// searchButton 是顶栏右侧那颗搜索图标按钮，同时是浮层的锚点。
//
// 顶栏不常驻输入框——常驻输入框会把宽度撑开、顶到中间的灵动岛。
func (a *App) searchButton() {
	btn := ui.Box().Style(style.Width(chromeH), style.Height(chromeH), style.Radius(theme.RadiusFull), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("搜索")
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := btn.Hovered()

	switch {
	case a.SearchOpen:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(style.Background(theme.FillSecondary))
	case hovered:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(style.Background(theme.FillTertiary))
	}

	// TODO(mygo 1.0): this handler changes a.SearchOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	btn.OnClick(func() {
		a.SearchOpen = !a.SearchOpen
	})

	btn.Children(func() {
		col := theme.TextSecondary
		switch {
		case a.SearchOpen:
			col = theme.AccentInk
		case hovered:
			col = theme.TextPrimary
		}
		ui.Icon(iconSearch).Style(style.FontSize(18), style.TextColor(col))
	})

	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.SearchOpen in a *ui.Signal and pass it
	pop := ui.PopoverBase(btn, &a.SearchOpen, func(panel ui.Element) {
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(a.searchPanelWidth())).Style(style.Padding(8)).Style(style.Gap(6)).Style(style.Radius(theme.RadiusMD)).Style(style.Background(theme.BgElevated)).Style(style.BorderWidth(1), style.BorderColor(theme.Border)).Style(style.Shadow(style.BoxShadow{X: 0, Y: 22, Blur: 56, Spread: -22, Color: theme.ShadowPanel})).Style(style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: theme.ShadowContact})).Style(style.Margin(10, 0, 0, 0)).
			AttachTo(btn, style.AnchorBottomRight, style.AnchorTopRight)
		a.searchPopover()
	})
	if pop.Dismissed() {
		a.SearchQuery = ""
	}
}

func (a *App) searchPanelWidth() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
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
	field := ui.Row().Style(style.Height(searchFieldH), style.Padding(0, 10, 0, 10), style.Gap(8), style.Radius(theme.RadiusXS), style.Background(theme.FillQuaternary), style.Align(style.Center), style.Justify(style.Center))
	border := style.Transparent
	if field.FocusWithin() {
		border = theme.AccentInk
	}
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	field.Style(style.BorderWidth(1), style.BorderColor(border))

	field.Children(func() {
		ui.Icon(iconSearch).Style(style.FontSize(15), style.TextColor(theme.TextTertiary))
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.SearchQuery in a *ui.Signal and pass it
		ui.TextInputBase(&a.SearchQuery).
			Placeholder(searchPlaceholder(a.viewPlatform())).
			OnTextKey(a.searchKey).Style(style.FontSize(theme.TextSM), style.Grow(1), style.PlaceholderColor(theme.TextTertiary)).
			Label("搜索直播间").
			AutoFocus()

		// 加载中转圈；不在加载且有关键词时才给清空按钮
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case a.SearchLoading:
			spinner(14)
		case a.SearchQuery != "":
			clear := ui.Box().Style(style.Width(22), style.Height(22), style.Radius(11), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("清空搜索")
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			clear.Style(style.Background(hoverSurface(clear, "search-clear-bg", clear.Hovered(), theme.FillTertiary)))
			// TODO(mygo 1.0): this handler changes a.SearchQuery, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			clear.OnClick(func() {
				a.SearchQuery = ""
			})
			clear.Children(func() {
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				col := hoverInk(clear, "search-clear-ink", clear.Hovered(), theme.TextTertiary, theme.TextPrimary)
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconX).Style(style.FontSize(12), style.TextColor(col))
			})
		}
	})

	// 面板只看「有没有输入」：没结果也要露出来，才能给出空态文案
	if strings.TrimSpace(a.SearchQuery) != "" {
		a.searchResults()
	}

	// ---- 底部提示是「平台名 · 平台文案」
	ui.Textf("%s · %s", platformLabel(a.viewPlatform()), searchHint(a.viewPlatform())).
		Style(style.FontSize(theme.Text2XS), style.LetterSpacing(0.02), style.TextColor(theme.TextTertiary), style.Padding(0, 8, 2, 8), style.SingleLine(true))
}

// searchResults 是结果区：11px 标题 + 计数胶囊 + 最多 300 高的列表。
//
// 三种内容态：错误原样给出、无结果给空态文案、
// 加载中且还没有结果时只留头部（此时列表是空的）。
func (a *App) searchResults() {
	hits := a.searchHits()

	count := fmt.Sprintf("%d 条", len(hits))
	if a.SearchLoading {
		count = "搜索中"
	}
	ui.Row().Style(style.Padding(4, 8, 6, 8), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Text("搜索结果").Style(style.FontSize(theme.Text2XS), style.FontWeight(600), style.LetterSpacing(0.04), style.TextColor(theme.TextTertiary), style.Grow(1))
		badge := ui.Row().Style(style.Height(18), style.Padding(0, 7, 0, 7), style.Radius(theme.RadiusFull), style.Background(theme.FillQuaternary), style.Align(style.Center), style.Justify(style.Center))
		badge.Children(func() {
			ui.Text(count).Style(style.FontSize(10), style.FontWeight(600), style.TextColor(theme.TextTertiary), style.FontFeatures("tnum"))
		})
	})

	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case a.SearchErr != "":
		ui.Text(a.SearchErr).Style(style.FontSize(theme.TextSM), style.TextColor(theme.TextSecondary), style.TextAlign(style.Center), style.Padding(20, 12, 20, 12), style.Grow(1))
		return
	case len(hits) == 0:
		if a.SearchLoading {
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

func (a *App) searchItem(i int, hit searchHit) {
	active := i == a.SearchHit
	row := ui.Row().Style(style.Padding(8, 10, 8, 10), style.Gap(11), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Cursor(style.CursorPointer)).
		Label("搜索结果:" + hit.S.Name)
	// 选中与悬停共用一处赋值：Background 是赋值不是叠加，先写选中色再被
	// hoverSurfaceOn 覆盖的话，键盘 ↑↓ 选中的那一行会没有底色——用户回车
	// 会跳到一条看不见的项上。常态色（选中色 / 透明）当场传进去。
	rest := style.Transparent
	if active {
		rest = theme.FillQuaternary
	}
	// 指针只影响绘制，不写模型。指针停在结果上时每帧写 SearchHit，会把键盘
	// ↑↓ 刚选中的项覆盖掉——用户看到的是「按 ↑↓ 没反应，挪开鼠标又好了」。
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	row.Style(style.Background(hoverSurfaceRestOn(row, "search-row-bg", row.Hovered(), !active, rest, theme.FillSecondary)))
	// TODO(mygo 1.0): this handler changes a.SearchHit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		a.SearchHit = i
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
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			dot.Style(style.Background(theme.StatusOnline))
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			dot.Style(style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: theme.StatusOnline.Mix(style.Transparent, 0.82)}))
		}
	})
}

// searchKey 处理输入框里的方向键 / Enter / Esc。
func (a *App) searchKey(k ui.TextKey) bool {
	hits := a.searchHits()
	switch k.Key {
	case ui.KeyEscape:
		a.SearchQuery = ""
		a.SearchOpen = false
		return true
	case ui.KeyDown:
		if len(hits) == 0 {
			return false
		}
		a.SearchHit = (a.SearchHit + 1) % len(hits)
		return true
	case ui.KeyUp:
		if len(hits) == 0 {
			return false
		}
		a.SearchHit = (a.SearchHit - 1 + len(hits)) % len(hits)
		return true
	case ui.KeyEnter:
		if len(hits) > 0 && a.SearchHit >= 0 && a.SearchHit < len(hits) {
			a.openSearchHit(hits[a.SearchHit])
			return true
		}
		// 没有高亮项时，纯数字直接当房间号进
		if q := strings.TrimSpace(a.SearchQuery); q != "" && isRoomNumber(q) {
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
		hits := make([]searchHit, 0, len(a.SearchResults))
		for i, s := range a.SearchResults {
			hits = append(hits, searchHit{Remote: true, Index: i, S: s})
		}
		if a.SearchHit >= len(hits) {
			a.SearchHit = 0
		}
		return hits
	}

	q := strings.TrimSpace(a.SearchQuery)
	if q == "" {
		if a.searchHitQuery != "" {
			a.searchHitQuery, a.SearchHit = "", 0
		}
		return nil
	}
	if a.searchHitQuery != q {
		a.searchHitQuery, a.SearchHit = q, 0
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
	collect(false, a.Streamers)
	collect(true, a.Remote)
	if a.SearchHit >= len(hits) {
		a.SearchHit = 0
	}
	return hits
}

func (a *App) openSearchHit(hit searchHit) {
	a.SearchOpen = false
	a.SearchQuery = ""
	a.openRoom(hit.S)
}

// openRoomNumber 用房间号直接进播放页：没有高亮项、而关键词是纯数字时就按号码
// 直达，不等搜索接口。
func (a *App) openRoomNumber(id string) {
	room := Streamer{Platform: a.viewPlatform(), RoomID: id, Name: "直播间 " + id}
	a.SearchOpen = false
	a.SearchQuery = ""
	a.openRoom(room)
}
