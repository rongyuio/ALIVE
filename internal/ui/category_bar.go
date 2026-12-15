package ui

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 分区栏的全部尺寸都在这里定，不要改写成整十数。
const (
	groupTabH    float32 = 34
	groupTabPadH float32 = 14
	groupGap     float32 = 4
	groupFont    float32 = 14 // .groupTab font-size: 14px（不在字号阶梯上，就取 14）

	chipH    float32 = 32
	chipPadH float32 = 14
	chipGap  float32 = 8
	chipMaxW float32 = 200

	catSearchH    float32 = 34
	catSearchW    float32 = 176
	catSearchWide float32 = 220
	catPanelW     float32 = 300
	catPanelMaxH  float32 = 320

	morePanelMaxW float32 = 720
	morePanelMaxH float32 = 400
	moreItemMinW  float32 = 108
	moreItemGap   float32 = 8
	moreItemH     float32 = 38
)

// 浮层阴影统一走 theme.ShadowPanel + ShadowContact（随明暗主题切换）。

// categoryHit 是分区搜索的一条结果：命中的二级分区连同它所属的一级分组。
type categoryHit struct {
	GroupIndex    int
	CategoryIndex int
	Group         string
	Category      string
}

// ---------------------------------------------------------------- 选择状态

func (a *App) currentGroup() CategoryGroup {
	if len(a.Groups) == 0 {
		return CategoryGroup{}
	}
	if a.GroupIndex < 0 || a.GroupIndex >= len(a.Groups) {
		return a.Groups[0]
	}
	return a.Groups[a.GroupIndex]
}

func (a *App) currentCategories() []string { return a.currentGroup().Categories }

func (a *App) currentCategory() string {
	cats := a.currentCategories()
	if len(cats) == 0 {
		return ""
	}
	if a.CategoryIndex < 0 || a.CategoryIndex >= len(cats) {
		return cats[0]
	}
	return cats[a.CategoryIndex]
}

func (a *App) selectGroup(i int) {
	if i < 0 || i >= len(a.Groups) {
		return
	}
	// 点的就是当前这一组、而且已经停在它的第一个二级分区上：这是一次
	// 空操作。仍然换代会把内容层整棵子树重建一遍（换 key + 重拉列表）——
	// 表现是「同一个分区点一下，内容重铺/滚动位置跳」，而且刚按下的卡片
	// 会和松手时的不是同一个元素，点击就此丢掉。
	if i == a.GroupIndex && a.CategoryIndex == 0 {
		a.MoreOpen = false
		return
	}
	a.navFlip(&a.navSeq)
	// 切一级分区时自动选中它的第一个二级分区。
	a.GroupIndex = i
	a.CategoryIndex = 0
	a.MoreOpen = false
	a.reloadRooms()
}

func (a *App) selectCategory(i int) {
	// 校验下标。selectGroup 有这条，这里原来没有：越界会把 CategoryIndex
	// 写成一个不存在的值，之后 currentCategory() 兜底返回 cats[0]，可二级
	// 的滑块按 box.at(越界) 拿到 (0,0)——宽 0、透明，整行没有选中态。
	if i < 0 || i >= len(a.currentCategories()) {
		return
	}
	if i == a.CategoryIndex {
		// 同上：点已选中的二级分区是空操作，不能重建内容层。
		a.MoreOpen = false
		a.CategoryQuery = ""
		a.CategorySearchOpen = false
		return
	}
	a.navFlip(&a.navSeq)
	a.CategoryIndex = i
	a.MoreOpen = false
	a.CategoryQuery = ""
	a.CategorySearchOpen = false
	a.reloadRooms()
}

// ---------------------------------------------------------------- 订阅

func platformLabel(id string) string {
	switch id {
	case "douyu":
		return "斗鱼"
	case "huya":
		return "虎牙"
	case "douyin":
		return "抖音"
	case "bilibili":
		return "B站"
	}
	return id
}

// subscribed 报告当前平台 + 一级分区 + 二级分区是否已订阅。
func (a *App) subscribed() bool {
	group, category := a.currentGroup().Name, a.currentCategory()
	for _, s := range a.Subs {
		if s.PlatformID == a.Platform && s.Group == group && s.Name == category {
			return true
		}
	}
	return false
}

// toggleSubscribe 订阅 / 取消订阅当前分区。
func (a *App) toggleSubscribe() {
	group, category := a.currentGroup().Name, a.currentCategory()
	if category == "" {
		return
	}
	if a.subscribed() {
		// 新分配，不原地压缩：[:0] 会把底层数组左移，而同一帧里还有别人
		// 握着旧切片头的遍历者（订阅行、菜单、导出快照），它们会读到错位
		// 的内容。watchMedia 的墙格删除早就因为这条改成新分配了。
		kept := make([]Subscription, 0, len(a.Subs))
		for _, s := range a.Subs {
			if s.PlatformID == a.Platform && s.Group == group && s.Name == category {
				continue
			}
			kept = append(kept, s)
		}
		a.Subs = kept
		if a.subActive[subChipKey(category)] == a.Platform {
			delete(a.subActive, subChipKey(category))
		}
		a.clampSubIndex()
		a.toastTone("已取消订阅该分区", toastSuccess)
		a.markDirty()
		return
	}
	a.Subs = append(a.Subs, Subscription{
		PlatformID: a.Platform,
		Platform:   platformLabel(a.Platform),
		Group:      group,
		Name:       category,
		CategoryID: a.currentCategoryID(),
	})
	// 刚订阅的这家就是这人想看的：把这枚 chip 的活动平台指过去，
	// 否则它会默认落在顶栏顺序的第一家，看起来像「订了没反应」。
	a.subActive[subChipKey(category)] = a.Platform
	a.toastTone("已订阅该分区", toastSuccess)
	a.markDirty()
}

// ---------------------------------------------------------------- 布局

// categoryBar 是分区栏：一级文字 tab + 二级 chip + 三级 chip（仅斗鱼）。
//
// 一整块面板和卡片同一块材质：radius 16 + 受光边，不描边。
// 三行之间 gap 10，行内一律横滑、永不换行。
func (a *App) categoryBar() {
	if len(a.Groups) == 0 {
		return
	}
	panel := ui.Column().Style(style.Gap(10), style.Padding(12, 14, 14, 14), style.Radius(theme.RadiusXL), style.Background(theme.BgSecondary))
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	panel.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: theme.TopLight}))

	panel.Children(func() {
		a.primaryRow()
		a.secondaryRow()
	})
}

// primaryRow 是一级分区行：左侧可横滑的分组 tab，右侧分区搜索框。
func (a *App) primaryRow() {
	names := make([]string, len(a.Groups))
	for i, g := range a.Groups {
		names[i] = g.Name
	}
	// 滑块要有一个跟着内容走的定位基准，所以横滑容器里再套一层 Row：
	// 绝对定位的元素量的是它父级的边，挂在 ScrollHorizontal 上会在
	// 滚动时和内容错开。
	box := measureRow(names, groupFont, labelWeight, groupTabPadH, groupGap, 0)

	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		// 这一行是 overflow-x:auto + 隐藏滚动条，只是能横滑
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.Padding(2)).Scrollbars(false).Children(func() {
			ui.Row().Style(style.Gap(groupGap)).Children(func() {
				slider("group-slide", box, a.GroupIndex, groupTabH, theme.RadiusMD, theme.AccentSoft)
				for i, g := range a.Groups {
					a.groupTab(i, g.Name, box.w[i])
				}
			})
		})
		a.categorySearch()
	})
}

// labelWeight 是给分区标签量宽度时用的字重：按最宽的那个状态量。
//
// 选中态是 600、其余 500。必须按 600 量——按 500 量的话，一选中字就变宽，
// 单行文字会被自己的容器截成「鸣…」，而滑块还停在正确的格子上，很难对上号。
// 宽度定死之后，选中不再改变格子大小，后面的项也不会跟着挪。
const labelWeight float32 = 600

func (a *App) groupTab(i int, name string, w float32) {
	selected := i == a.GroupIndex
	// 自绘 Box 不进无障碍树，没有 Label 时自动化只能按坐标点。
	tab := ui.Box().Style(style.Height(groupTabH), style.Padding(0, groupTabPadH, 0, groupTabPadH), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("分区:" + name)
	// 选中态的底色由下面的滑块画：同一块材质移过去，而不是旧的白一下、
	// 新的亮一下。这里只留 hover 的反应，而且选中项不叠 hover 底，
	// 否则会把滑块盖掉半块——点下去的那一帧也不叠，这一帧滑块还在上一格，
	// 而选中态已经交出去了（见 hoverSurfaceOn）。
	tab.OnClick(func() {
		a.selectGroup(i)
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	hovering := tab.Hovered() && !tab.Clicked()
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	tab.Style(style.Background(hoverSurfaceOn(tab, "group-bg", hovering, !selected, theme.FillQuaternary)))
	tab.Children(func() {
		txt := ui.Text(name).Style(style.FontSize(groupFont))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case selected:
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			txt.Style(style.FontWeight(600)).Style(style.TextColor(txt.AnimateColor("group-ink", theme.AccentInk, theme.Slide())))
		case tab.Hovered():
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(500)).Style(style.TextColor(txt.AnimateColor("group-ink", theme.TextPrimary, theme.Slide())))
		default:
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(500)).Style(style.TextColor(txt.AnimateColor("group-ink", theme.TextSecondary, theme.Slide())))
		}
	})
}

// categorySearch 是分区搜索：胶囊输入框 + 结果浮层。
//
// 搜索框常态宽 176，聚焦或有输入时 240ms 过渡到 220；边框在聚焦时变 accent-ink。
func (a *App) categorySearch() {
	field := ui.Row().Style(style.Height(catSearchH), style.Padding(0, 8, 0, 12), style.Gap(7), style.Radius(theme.RadiusFull), style.Background(theme.FillQuaternary), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorText)).Label("分区搜索框")

	// 输入框拿到焦点、或者用户又改了词，就要展开到 220 并给出结果面板。
	//
	// 两个条件缺一不可：
	//
	//   - 焦点进来这个**边沿**：不能每帧按 FocusWithin 无条件写，写在渲染
	//     路径里等于每次 build 都重开，Esc / Enter 关掉的下一帧就被翻回来。
	//   - 查询词变了：Esc 收起面板、选中一条结果之后焦点**还在框里**
	//     （Handle.CancelFocus 只清「待处理的聚焦请求」，放不掉已经生效的
	//     焦点，third_party/mygo/ui/ref.go），边沿永远不会再来。只认边沿的话
	//     「Esc 关掉后再打字」和「点了一条结果后接着改词」这两种最常见的连击
	//     都不出面板——输入框收窄、一个字不显示结果。
	//
	// 只在词非空时按"变了"重开：Esc 会把词清成空串，那一步不能算用户又想搜。
	focused := field.FocusWithin()
	if focused && (!a.catSearchFocused || (a.CategoryQuery != "" && a.CategoryQuery != a.catSearchQuery)) {
		a.CategorySearchOpen = true
	}
	a.catSearchFocused = focused
	a.catSearchQuery = a.CategoryQuery
	width := catSearchW
	if a.CategorySearchOpen || a.CategoryQuery != "" {
		width = catSearchWide
	}

	// 静态不描边：填充和卡片差 8.8 个 L*，形状自己就站得住；描边只留给聚焦。
	// .catSearch { transition: width 240ms var(--ease-out) }
	// .catField:focus-within { border-color: accent-ink }，190ms
	border := style.Transparent
	if field.FocusWithin() {
		border = theme.AccentInk
	}
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	field.Style(style.BorderWidth(1), style.BorderColor(field.AnimateColor("cat-search-border", border,
		theme.Chrome())))
	// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	field.Style(style.Width(field.AnimateTo("cat-search-w", width,
		theme.Reveal())))

	field.Children(func() {
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.CategoryQuery in a *ui.Signal and pass it
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		ui.TextInputBase(&a.CategoryQuery).
			Placeholder("搜索分区").
			OnTextKey(func(k ui.TextKey) bool { return a.categorySearchKey(k) }).Bind(&a.CategorySearchHandle).
			Style(style.FontSize(theme.TextXS), style.Grow(1), style.PlaceholderColor(theme.TextTertiary)).
			Label("搜索分区")

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.CategoryQuery != "" {
			clear := ui.Box().Style(style.Width(18), style.Height(18), style.Radius(9), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("清空分区搜索")
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			clear.Style(style.Background(hoverSurface(clear, "cat-clear-bg", clear.Hovered(), theme.FillTertiary)))
			// TODO(mygo 1.0): this handler changes a.CategoryQuery, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			clear.OnClick(func() {
				// 清空后焦点还给输入框，保持展开
				a.CategoryQuery = ""
				a.CategorySearchHandle.Focus()
			})
			clear.Children(func() {
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				col := hoverInk(clear, "cat-clear-ink", clear.Hovered(), theme.TextTertiary, theme.TextPrimary)
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconX).Style(style.FontSize(12), style.TextColor(col))
			})
		}

		ui.Icon(iconSearch).Style(style.FontSize(14), style.TextColor(theme.TextTertiary))
	})

	// 浮层始终跟着输入框的展开状态走：空查询时渲染成 0×0 的不可见占位，
	// 这样点外部仍会通过 PopoverBase 关闭并把焦点放掉，输入框才会收回去。
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.CategorySearchOpen in a *ui.Signal and pass it
	pop := ui.PopoverBase(field, &a.CategorySearchOpen, func(panel ui.Element) {
		if strings.TrimSpace(a.CategoryQuery) == "" {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			panel.Style(style.Width(0)).Style(style.Height(0)).Style(style.Padding(0))
			return
		}
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(catPanelW)).Style(style.Padding(6)).Style(style.Radius(theme.RadiusMD)).Style(style.Background(theme.BgElevated)).Style(style.BorderWidth(1), style.BorderColor(theme.Border)).Style(style.Shadow(style.BoxShadow{X: 0, Y: 22, Blur: 56, Spread: -22, Color: theme.ShadowPanel})).Style(style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: theme.ShadowContact})).Style(style.Margin(8, 0, 0, 0)).
			AttachTo(field, style.AnchorBottomRight, style.AnchorTopRight)
		a.categorySearchPanel()
	})
	if pop.Dismissed() {
		// 点外部关掉浮层：清空查询，并且把焦点一起放掉，
		// 否则下一帧「聚焦就展开」的逻辑会把面板又打开。
		a.CategoryQuery = ""
		a.CategorySearchOpen = false
		a.CategorySearchHandle.CancelFocus()
	}
}

// categorySearchKey 处理输入框里的方向键 / Enter / Esc。
// 返回值 true 表示这次按键被输入框吃掉，不再传给窗口。
func (a *App) categorySearchKey(k ui.TextKey) bool {
	hits := a.categoryHits()
	switch k.Key {
	case ui.KeyEscape:
		a.CategoryQuery = ""
		a.CategorySearchOpen = false
		// 焦点要一起放掉，否则下一帧 FocusWithin 又把它展开
		a.CategorySearchHandle.CancelFocus()
		return true
	case ui.KeyDown:
		if len(hits) == 0 {
			return false
		}
		a.CategoryHit = (a.CategoryHit + 1) % len(hits)
		return true
	case ui.KeyUp:
		if len(hits) == 0 {
			return false
		}
		a.CategoryHit = (a.CategoryHit - 1 + len(hits)) % len(hits)
		return true
	case ui.KeyEnter:
		if len(hits) == 0 || a.CategoryHit < 0 || a.CategoryHit >= len(hits) {
			return false
		}
		a.pickCategoryHit(hits[a.CategoryHit])
		return true
	}
	return false
}

// categoryHits 把全部一级分组下的二级分区摊平，按这套规则匹配并排序：
// 分区名命中排在前面，其次是分组名命中带出来的那些，最多 40 条。
func (a *App) categoryHits() []categoryHit {
	q := strings.TrimSpace(a.CategoryQuery)
	if q == "" {
		if a.catHitQuery != "" {
			a.catHitQuery, a.CategoryHit = "", 0
		}
		return nil
	}
	if a.catHitQuery != q {
		a.catHitQuery, a.CategoryHit = q, 0
	}

	var hits []categoryHit
	for gi, g := range a.Groups {
		for ci, name := range g.Categories {
			if strings.Contains(name, q) || strings.Contains(g.Name, q) {
				hits = append(hits, categoryHit{
					GroupIndex: gi, CategoryIndex: ci,
					Group: g.Name, Category: name,
				})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		return strings.Contains(hits[i].Category, q) && !strings.Contains(hits[j].Category, q)
	})
	if len(hits) > 40 {
		hits = hits[:40]
	}
	if a.CategoryHit >= len(hits) {
		a.CategoryHit = 0
	}
	return hits
}

func (a *App) pickCategoryHit(h categoryHit) {
	if h.GroupIndex == a.GroupIndex && h.CategoryIndex == a.CategoryIndex {
		// 搜到的就是当前这一档：只收掉搜索，不换代。
		a.MoreOpen = false
		a.CategoryQuery = ""
		a.CategorySearchOpen = false
		return
	}
	a.navFlip(&a.navSeq)
	a.GroupIndex = h.GroupIndex
	a.CategoryIndex = h.CategoryIndex
	a.MoreOpen = false
	a.CategoryQuery = ""
	a.CategorySearchOpen = false
	a.reloadRooms()
}

func (a *App) categorySearchPanel() {
	hits := a.categoryHits()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(hits) == 0 {
		ui.Text("没有匹配的分区").Style(style.FontSize(theme.TextXS), style.TextColor(theme.TextTertiary), style.Padding(18, 12, 18, 12))
		return
	}
	ui.ScrollView().Style(style.MaxHeight(catPanelMaxH)).Children(func() {
		for i, h := range hits {
			a.categorySearchItem(i, h)
		}
	})
}

func (a *App) categorySearchItem(i int, h categoryHit) {
	active := i == a.CategoryHit
	row := ui.Row().Style(style.Padding(8, 10, 8, 10), style.Gap(10), style.Radius(theme.RadiusXS), style.Align(style.Center), style.Cursor(style.CursorPointer)).
		Label("分区结果:" + h.Category)
	// 选中与悬停共用一处赋值：先 Background(选中色) 再被 hoverSurfaceOn
	// 覆盖，键盘 ↑↓ 选中的那一条就没有底色。常态色当场传进去。
	rest := style.Transparent
	if active {
		rest = theme.FillQuaternary
	}
	// 指针只影响绘制，不写模型：指针停在列表上时每帧写 CategoryHit 会把
	// 键盘 ↑↓ 刚改好的选中项覆盖掉。
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	row.Style(style.Background(hoverSurfaceRestOn(row, "cat-hit-bg", row.Hovered(), !active, rest, theme.FillSecondary)))
	// TODO(mygo 1.0): this handler changes a.CategoryHit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		a.CategoryHit = i
		a.pickCategoryHit(h)
	})
	row.Children(func() {
		ui.Text(h.Category).Style(style.FontSize(theme.TextSM), style.SingleLine(true), style.TextColor(theme.TextPrimary), style.Grow(1))
		ui.Text(h.Group).Style(style.FontSize(theme.Text2XS), style.TextColor(theme.TextTertiary), style.SingleLine(true))
	})
}

// secondaryRow 是二级分区行：chip 横滑 + 「全部」浮层入口 + 订阅按钮。
func (a *App) secondaryRow() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, _ := c.Size()
	// 这一行真实能给 chips 的宽度：从第一枚 chip 的左沿，到订阅按钮左沿，再让开行间距。
	//   bodyPadX          正文左右内边距（1240 以下 10，常态 14）——c.Size() 是**窗口**
	//                     宽度，不是面板的，所以这一份得自己扣
	// + 面板左右内边距 14 / 14
	// + ScrollView 的左内边距 2（右边不扣：chips 是被 Scroll 盒子的右沿裁掉的，
	//   实测裁剪点正好在订阅按钮左沿往左 12）
	// + 行 gap 12
	// 少扣这一份，判成"装得下"而最后一枚 chip 其实被裁：用户看见半枚 chip，
	// 却没有「更多分区」入口。1052–1068 DIP 这一段原来就是这样（少扣 18）。
	avail := winW - 2*a.bodyPadX() - a.subscribeWidth() - 2*14 - 2 - 12

	cats := a.currentCategories()
	// 二级分区是这一套里最"重"的一层：滑块是实心的 accent，
	// 一级和三级都是柔底。层的轻重按它在信息结构里的分量来，不都画成一样。
	box := measureChips(cats, theme.TextSM, labelWeight, chipPadH, chipGap, chipMaxW)
	a.navBox = box
	// 是否溢出直接问同一份格子：另写一遍量法，改一处忘另一处就会错。
	overflow := box.last() > avail

	row := ui.Row().Style(style.Gap(12), style.Align(style.Center))
	row.Children(func() {
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.Padding(2)).Scrollbars(false).Children(func() {
			ui.Row().Style(style.Gap(chipGap)).Children(func() {
				slider("chip-slide", box, a.CategoryIndex, chipH, theme.RadiusMD, theme.Accent)
				for i, name := range cats {
					a.categoryChip(i, name, box.w[i])
				}
			})
		})
		if overflow {
			a.moreButton(row)
		} else {
			// 「全部」入口不在了，它开着的浮层就得跟着关。PopoverBase 自己
			// 只在点外面 / Esc 时置 false；按钮整个不被构建时没人收尾，值留在
			// 那里，窗口一窄回来浮层会自己弹开。
			a.MoreOpen = false
		}
		a.subscribeButton()
	})
}

func (a *App) categoryChip(i int, name string, w float32) {
	selected := i == a.CategoryIndex
	chip := ui.Box().Style(style.Height(chipH), style.Padding(0, chipPadH, 0, chipPadH), style.MaxWidth(chipMaxW), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.BorderWidth(1), style.BorderColor(style.Transparent)).Label("分类:" + name)
	// 底部那层淡色底不画：滑块就在这一层下面滑过去，chip 一旦有自己的底色，
	// 就会把正在经过的滑块整块盖住——切换时看起来像被吃掉。
	// 高亮只由滑块这一块材质承担，未选中就什么都不画；点下去的那一帧同样
	// 不画（这一帧滑块还在上一格），见 hoverSurfaceOn。
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := chip.Hovered()
	chip.OnClick(func() {
		a.selectCategory(i)
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	hovering := hovered && !chip.Clicked()
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	chip.Style(style.Background(hoverSurfaceOn(chip, "chip-bg", hovering, !selected, theme.FillTertiary)))
	chip.Children(func() {
		txt := ui.Text(name).Style(style.FontSize(theme.TextSM), style.SingleLine(true))
		switch {
		case selected:
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			txt.Style(style.FontWeight(600)).Style(style.TextColor(txt.AnimateColor("chip-ink", theme.AccentText, theme.Slide())))
		case hovered:
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(500)).Style(style.TextColor(txt.AnimateColor("chip-ink", theme.TextPrimary, theme.Slide())))
		default:
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(500)).Style(style.TextColor(txt.AnimateColor("chip-ink", theme.TextSecondary, theme.Slide())))
		}
	})
}

// subscribeWidth 量出订阅按钮的宽度，用于判断二级分区是否溢出。
// 宽度 = 左右 padding 26 + 边框 2 + 图标 13 + gap 6 + 文字。
func (a *App) subscribeWidth() float32 {
	label := "订阅分区"
	if a.subscribed() {
		label = "已订阅"
	}
	return 26 + 2 + 13 + 6 + textWidth(label, theme.TextSM, 600)
}

// moreButton 是二级分区放不下时出现的「全部」入口，展开该分组的全部分区。
func (a *App) moreButton(row ui.Element) {
	btn := ui.Row().Style(style.Height(chipH), style.Padding(0, 13, 0, 13), style.Gap(4), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("更多分区")
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	btn.Style(style.Background(hoverSurface(btn, "more-bg", btn.Hovered(), theme.FillTertiary)))
	if a.MoreOpen {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(style.Background(theme.AccentSoft))
	}
	// TODO(mygo 1.0): this handler changes a.MoreOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	btn.OnClick(func() {
		a.MoreOpen = !a.MoreOpen
	})

	rest, on := theme.TextSecondary, theme.TextPrimary
	if a.MoreOpen {
		rest, on = theme.AccentInk, theme.AccentInk
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	col := hoverInk(btn, "more-ink", btn.Hovered(), rest, on)
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	angle := btn.AnimateTo("more-caret", caretAngle(a.MoreOpen), theme.Chrome())

	btn.Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("全部").Style(style.FontSize(theme.TextSM), style.FontWeight(500), style.TextColor(col))
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Icon(iconChevron).Style(style.FontSize(12), style.TextColor(col)).Rotate(angle)
	})

	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.MoreOpen in a *ui.Signal and pass it
	ui.PopoverBase(row, &a.MoreOpen, func(panel ui.Element) {
		w := a.morePanelWidth()
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(w)).Style(style.Padding(16)).Style(style.Radius(theme.RadiusXL)).Style(style.Background(theme.BgElevated)).Style(style.BorderWidth(1), style.BorderColor(theme.Border)).Style(style.Shadow(style.BoxShadow{X: 0, Y: 22, Blur: 56, Spread: -22, Color: theme.ShadowPanel})).Style(style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: theme.ShadowContact})).Style(style.Margin(12, 0, 0, 0)).
			AttachTo(row, style.AnchorBottomRight, style.AnchorTopRight)
		a.morePanel(w)
	})
}

func caretAngle(open bool) float32 {
	if open {
		return 180 // 展开时箭头旋转 180°
	}
	return 0
}

// morePanelWidth 是「全部」浮层的宽度：min(720px, 二级分区行的宽度)。
func (a *App) morePanelWidth() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, _ := c.Size()
	w := winW - 2*14 // 分区栏面板的左右 padding
	if w > morePanelMaxW {
		w = morePanelMaxW
	}
	return w
}

func (a *App) morePanel(w float32) {
	cats := a.currentCategories()

	ui.Row().Style(style.Padding(0, 4, 10, 4), style.Gap(10), style.Align(style.Baseline)).Children(func() {
		ui.Text(a.currentGroup().Name).Style(style.FontSize(theme.TextMD), style.FontWeight(600), style.TextColor(theme.TextPrimary), style.Grow(1))
		ui.Textf("%d 个分区", len(cats)).Style(style.FontSize(theme.Text2XS), style.TextColor(theme.TextTertiary))
	})

	inner := w - 2*16 // 浮层自身的 padding
	cols := int((inner + moreItemGap) / (moreItemMinW + moreItemGap))
	if cols < 1 {
		cols = 1
	}
	ui.ScrollView().Style(style.MaxHeight(morePanelMaxH)).Children(func() {
		// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(moreItemGap)).Children(func() {
			for i, name := range cats {
				a.morePanelItem(i, name)
			}
		})
	})
}

func (a *App) morePanelItem(i int, name string) {
	active := i == a.CategoryIndex
	item := ui.Box().Style(style.Height(moreItemH), style.Padding(0, 10, 0, 10), style.Radius(theme.RadiusXS), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
		Label("分类:" + name)
	if active {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		item.Style(style.Background(theme.Accent))
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		item.Style(style.Background(hoverSurface(item, "more-item-bg", item.Hovered(), theme.FillQuaternary)))
	}
	item.OnClick(func() {
		a.selectCategory(i)
	})
	item.Children(func() {
		txt := ui.Text(name).Style(style.FontSize(theme.TextSM), style.SingleLine(true))
		rest, on := theme.TextSecondary, theme.TextPrimary
		if active {
			rest, on = theme.AccentText, theme.AccentText
		}
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		txt.Style(style.FontWeight(500)).Style(style.TextColor(hoverInk(item, "more-item-ink", item.Hovered(), rest, on)))
		if active {
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(600))
		}
	})
}

// subscribeButton 是二级分区行右侧的订阅入口。
// 未订阅：1px 描边 + accent-ink 字；已订阅：accent 实底 + accent-text 字。
func (a *App) subscribeButton() {
	subscribed := a.subscribed()
	btn := ui.Row().Style(style.Height(chipH), style.Padding(0, 13, 0, 13), style.Gap(6), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("订阅分区")
	if subscribed {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(style.Background(theme.Accent)).Style(style.BorderWidth(1), style.BorderColor(style.Transparent))
	} else {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		btn.Style(style.Background(hoverSurface(btn, "subscribe-bg", btn.Hovered(), theme.AccentSoft))).Style(style.BorderWidth(1), style.BorderColor(hoverInk(btn, "subscribe-border", btn.Hovered(), theme.BorderFunctional, theme.AccentInk)))
	}
	btn.OnClick(func() {
		a.toggleSubscribe()
	})

	col := theme.AccentInk
	if subscribed {
		col = theme.AccentText
	}
	ico, label := iconPlus, "订阅分区"
	if subscribed {
		ico, label = iconCheck, "已订阅"
	}
	btn.Children(func() {
		ui.Icon(ico).Style(style.FontSize(13), style.TextColor(col))
		ui.Text(label).Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.TextColor(col))
	})
}

// textWidth 量一段文字在给定字号 / 字重下的宽度，用于复刻 DOM 的溢出判断。
func textWidth(s string, size, weight float32) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	w, _ := c.MeasureText(0, ui.Span{Text: s, Style: style.Of(style.FontSize(size), style.FontWeight(style.Weight(int(weight))))})
	return w
}
