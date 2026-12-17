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
	if len(a.getGroups()) == 0 {
		return CategoryGroup{}
	}
	if a.getGroupIndex() < 0 || a.getGroupIndex() >= len(a.getGroups()) {
		return a.getGroups()[0]
	}
	return a.getGroups()[a.getGroupIndex()]
}

func (a *App) currentCategories() []string { return a.currentGroup().Categories }

func (a *App) currentCategory() string {
	cats := a.currentCategories()
	if len(cats) == 0 {
		return ""
	}
	if a.getCategoryIndex() < 0 || a.getCategoryIndex() >= len(cats) {
		return cats[0]
	}
	return cats[a.getCategoryIndex()]
}

func (a *App) selectGroup(i int) {
	if i < 0 || i >= len(a.getGroups()) {
		return
	}
	// 点的就是当前这一组、而且已经停在它的第一个二级分区上：这是一次
	// 空操作。仍然换代会把内容层整棵子树重建一遍（换 key + 重拉列表）——
	// 表现是「同一个分区点一下，内容重铺/滚动位置跳」，而且刚按下的卡片
	// 会和松手时的不是同一个元素，点击就此丢掉。
	if i == a.getGroupIndex() && a.getCategoryIndex() == 0 {
		a.moreFlag().Set(false)
		return
	}
	a.navFlip(a.ensureNavSeq())
	// 切一级分区时自动选中它的第一个二级分区。
	a.setGroupIndex(i)
	a.setCategoryIndex(0)
	a.moreFlag().Set(false)
	a.reloadRooms()
}

func (a *App) selectCategory(i int) {
	// 校验下标。selectGroup 有这条，这里原来没有：越界会把 CategoryIndex
	// 写成一个不存在的值，之后 currentCategory() 兜底返回 cats[0]，可二级
	// 的滑块按 box.at(越界) 拿到 (0,0)——宽 0、透明，整行没有选中态。
	if i < 0 || i >= len(a.currentCategories()) {
		return
	}
	if i == a.getCategoryIndex() {
		// 同上：点已选中的二级分区是空操作，不能重建内容层。
		a.moreFlag().Set(false)
		a.setCategoryQuery("")
		a.categorySearchFlag().Set(false)
		return
	}
	a.navFlip(a.ensureNavSeq())
	a.setCategoryIndex(i)
	a.moreFlag().Set(false)
	a.setCategoryQuery("")
	a.categorySearchFlag().Set(false)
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
	for _, s := range a.getSubs() {
		if s.PlatformID == a.getPlatform() && s.Group == group && s.Name == category {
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
		kept := make([]Subscription, 0, len(a.getSubs()))
		for _, s := range a.getSubs() {
			if s.PlatformID == a.getPlatform() && s.Group == group && s.Name == category {
				continue
			}
			kept = append(kept, s)
		}
		a.setSubs(kept)
		a.removeSubActive(subChipKey(category), a.getPlatform())
		a.clampSubIndex()
		a.toastTone("已取消订阅该分区", toastSuccess)
		a.markDirty()
		return
	}
	a.setSubs(append(a.getSubs(), Subscription{
		PlatformID: a.getPlatform(),
		Platform:   platformLabel(a.getPlatform()),
		Group:      group,
		Name:       category,
		CategoryID: a.currentCategoryID(),
	}))
	// 刚订阅的这家就是这人想看的：把这枚 chip 的活动平台指过去，
	// 否则它会默认落在顶栏顺序的第一家，看起来像「订了没反应」。
	a.setSubActive(subChipKey(category), a.getPlatform())
	a.toastTone("已订阅该分区", toastSuccess)
	a.markDirty()
}

// ---------------------------------------------------------------- 布局

// categoryBar 是分区栏：一级文字 tab + 二级 chip + 三级 chip（仅斗鱼）。
//
// 一整块面板和卡片同一块材质：radius 16 + 受光边，不描边。
// 三行之间 gap 10，行内一律横滑、永不换行。
// catBarKey 是分区栏的身份：换平台、或者换了一棵分区树，就是另一块面板。
//
// 分区树是信号（后台回包填、切平台换、导入写），而 1.0 的视图只建一次：
// 换一棵树就得换一整代，否则新平台的分区永远画不出来。
type catBarKey struct {
	platform string
	ver      int64
}

// catRowKey 是二级分区行的身份：一级分区换了，chip 是另一套。
type catRowKey struct {
	platform string
	group    int
	ver      int64
}

// catSearchKey 是分区搜索结果的换代：词或分区树变了就重排。
type catSearchKey struct {
	q   string
	ver int64
}

func (a *App) categoryBar() {
	if len(a.ensureGroups().Peek()) == 0 {
		// 树还没到：Home 那边画的是占位，这里什么都不建。
		// 占位与面板之间的切换由 Home 的 ui.Show 负责（它读同一枚代次）。
		return
	}
	ui.DynamicOn(func() catBarKey {
		return catBarKey{platform: a.getPlatform(), ver: a.catTreeVer()}
	}, func(catBarKey) {
		panel := ui.Column().Style(style.Gap(10), style.Padding(12, 14, 14, 14), style.Radius(theme.RadiusXL), style.Background(theme.BgSecondary))
		// 面板是浮在内容上的一层：一层受光边说明它比地面高一点点。
		panel.Style(style.Shadow(func() style.BoxShadow {
			return style.BoxShadow{Y: 1, Color: colorNow(theme.TopLight)}
		}))

		panel.Children(func() {
			a.primaryRow()
			a.secondaryRow()
		})
	})
}

// primaryRow 是一级分区行：左侧可横滑的分组 tab，右侧分区搜索框。
func (a *App) primaryRow() {
	// 这一层按 catBarKey（平台 + 分区树代次）换代，取当下分组建一次。
	groups := ui.Untrack(a.getGroups)
	names := make([]string, len(groups))
	for i, g := range groups {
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
				// 滑块索引读选中项的信号：点哪一格它自己滑过去。写死成
				// a.GroupIndex 的话，滑块永远停在第一次建视图时的位置。
				sliderAt("group-slide", box, func() int { return a.getGroupIndex() },
					groupTabH, theme.RadiusMD, theme.AccentSoft)
				for i, g := range groups {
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
	// 选中与否读信号：1.0 的视图只建一次，写死成建视图那一刻的布尔，
	// 点中的那一格既不放手 hover 底，字色也停在旧的那一档。
	picked := func() bool { return a.getGroupIndex() == i }
	// 自绘 Box 不进无障碍树，没有 Label 时自动化只能按坐标点。
	tab := ui.Box().Style(style.Height(groupTabH), style.Padding(0, groupTabPadH, 0, groupTabPadH), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("分区:" + name)
	tab.Group()
	// 选中态的底色由下面的滑块画：同一块材质移过去，而不是旧的白一下、
	// 新的亮一下。这里只留 hover 的反应，而且选中项不叠 hover 底，
	// 否则会把滑块盖掉半块——点下去的那一帧也不叠，这一帧滑块还在上一格，
	// 而选中态已经交出去了（见 hoverFillWhenNot）。
	tab.OnClick(func() {
		a.selectGroup(i)
	})
	tab.Style(hoverFillWhenNot(picked, theme.FillQuaternary))
	tab.Children(func() {
		// 选中是强调色加粗，其余常态次级、指针经过提亮一级——悬停交给样式层。
		ui.Text(name).
			Style(style.FontSize(groupFont)).
			Style(pickInk(picked, theme.TextSecondary, theme.TextPrimary, theme.AccentInk)).
			Style(pickWeight(picked))
	})
}

// categorySearch 是分区搜索：胶囊输入框 + 结果浮层。
//
// 搜索框常态宽 176，聚焦或有输入时 240ms 过渡到 220；边框在聚焦时变 accent-ink。
func (a *App) categorySearch() {
	// 输入框拿到焦点、或者用户又改了词，就要展开到 220 并给出结果面板。
	// 两条都是边沿，挂在回调上：写在构建体里等于只认建视图那一帧，
	// Esc 收掉面板之后就再也不会自己打开。
	//
	// 只认焦点不够：Esc 收起面板、选中一条结果之后焦点还在框里，
	// 焦点边沿永远不会再来。所以「词变了」也开一次——只在词非空时算，
	// Esc 把词清成空串那一步不能当成用户又想搜。
	// 开关有两面：面板（PopoverBase）只吃信号，不建视图的路径只读普通
	// 字段。写进口只能是门面的 Set，写信号不写字段的话，测试和「Esc 收起
	// 了吗」这类判据看到的永远是 false。
	flag := a.categorySearchFlag()
	open := flag.Signal()
	query := a.ensureCategoryQuery()
	// 输入框直接写 query 信号（不走 setCategoryQuery）：新词时高亮项归零、
	// 非空就展开面板。面板和搜索逻辑读的是同一枚信号。
	ui.Watch(query.Get, func(q, _ string) {
		a.setCategoryHit(0)
		if q != "" {
			flag.Set(true)
		}
	})

	// 静态不描边：填充和卡片差 8.8 个 L*，形状自己就站得住；描边只留给聚焦。
	// .catSearch { transition: width 240ms var(--ease-out) }
	// .catField:focus-within { border-color: accent-ink }，190ms
	// 聚焦时描边变成强调色，宽度跟着展开状态伸缩：两条都是样式层的
	// 状态 + 过渡，不用每帧问元素或喂动画。
	//
	// 1.0 的 ui.Animate 只占一个槽：宽度走 Reveal、边框色走 Chrome，
	// 挂同一元素上后一条会把前一条整份替换。外层只管宽度，内层 field
	// 填满它，两条过渡才能并存。field 必须在外层 Children 里建，否则会被
	// 直接挂到分区栏那一行上，Grow(1) 把它撑满整行。
	var field ui.Element
	outer := ui.Row().Style(style.Width(func() float32 {
		if open.Get() || query.Get() != "" {
			return catSearchWide
		}
		return catSearchW
	}), ui.Animate(&ui.Transition{Animation: theme.Reveal(), Width: true}))
	outer.Children(func() {
		field = ui.Row().Style(style.Height(catSearchH), style.Padding(0, 8, 0, 12), style.Gap(7), style.Radius(theme.RadiusFull), style.Background(theme.FillQuaternary), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorText), style.Grow(1)).Label("分区搜索框")
		field.Style(style.BorderWidth(1), style.BorderColor(style.Transparent),
			style.Dynamic(func() style.Attr {
				return style.FocusWithin(style.BorderColor(colorNow(theme.AccentInk)))
			}),
			ui.Animate(&ui.Transition{Animation: theme.Chrome(), Colors: true}))
		field.Children(func() {
			input := ui.TextInputBase(query).
				Placeholder("搜索分区").
				OnTextKey(func(k ui.TextKey) bool { return a.categorySearchKey(k) }).Ref(&a.CategorySearchHandle).
				Style(style.FontSize(theme.TextXS), style.Grow(1), style.PlaceholderColor(theme.TextTertiary)).
				Label("搜索分区")
			// 焦点落在**输入框**上才算「在搜」：挂在外面那层 Row 上挂不上——
			// 焦点永远落在更深一层的输入框里，Row 的聚焦回调一次也不会来。
			input.OnFocus(func(in bool) {
				if in {
					flag.Set(true)
				}
			})

			// 有词才有清空键：Show 跟着信号开关。读的是信号，不是普通字段——
			// 字段那一份在建视图时就冻住了，清空键永远不出也不进。
			ui.Show(func() bool { return query.Get() != "" }, func() {
				clear := ui.Box().
					Style(style.Width(18), style.Height(18), style.Radius(9), style.Align(style.Center),
						style.Justify(style.Center), style.Cursor(style.CursorPointer)).
					Style(hoverFill(theme.FillTertiary)).
					Label("清空分区搜索")
				clear.Group()
				clear.OnClick(func() {
					// 清空后焦点还给输入框，保持展开
					a.setCategoryQuery("")
					a.CategorySearchHandle.Focus()
				})
				clear.Children(func() {
					ui.Icon(iconX).Style(style.FontSize(12), hoverInk(theme.TextTertiary, theme.TextPrimary))
				})
			}, func() { ui.Box() })

			ui.Icon(iconSearch).Style(style.FontSize(14), style.TextColor(theme.TextTertiary))
		})
	})

	// 浮层跟着输入框的展开状态走：空查询时面板给一块 0×0 的不可见占位，
	// 这样点外部仍会通过 PopoverBase 关闭并把焦点放掉，输入框才会收回去。
	//
	// 「点外部就清空」是 PopoverBase 自己做的（它把开关写成 false），
	// 我们只需要跟着开关收尾：开关从真变假时清词、放掉焦点。这一条挂在
	// ui.Watch 上，因为面板的关闭不是这个函数的调用，而是一次状态变化。
	// 面板尺寸与内边距按词走绑定，内容按 Show 开关：把整块尺寸写进 DynamicOn
	// 里重设会让浮层量不到内容高度（面板只剩内边距那么高，结果行全被裁掉）。
	empty := func() bool { return strings.TrimSpace(query.Get()) == "" }
	ui.PopoverBase(field, open, func(panel ui.Element) {
		panel.Style(
			style.Width(func() style.Length {
				if empty() {
					return style.Px(0)
				}
				return style.Px(catPanelW)
			}),
			style.Height(func() style.Length {
				if empty() {
					return style.Px(0)
				}
				return style.Auto
			}),
			style.Padding(func() float32 {
				if empty() {
					return 0
				}
				return 6
			}),
			style.Radius(theme.RadiusMD),
			style.Background(theme.BgElevated), style.BorderWidth(1), style.BorderColor(theme.Border),
			style.Shadow(func() []style.BoxShadow {
				return []style.BoxShadow{
					{Y: 22, Blur: 56, Spread: -22, Color: colorNow(theme.ShadowPanel)},
					{Y: 4, Blur: 12, Color: colorNow(theme.ShadowContact)},
				}
			}))
		ui.Show(func() bool { return !empty() }, func() {
			ui.DynamicOn(func() catSearchKey {
				return catSearchKey{q: query.Get(), ver: a.catTreeVer()}
			}, func(catSearchKey) { a.categorySearchPanel() })
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 8})
	ui.Watch(open.Get, func(isOpen, _ bool) {
		if isOpen {
			return
		}
		// 关掉浮层：清空查询，并且把焦点一起放掉，否则下一帧「聚焦就展开」
		// 的逻辑会把面板又打开。
		a.setCategoryQuery("")
	})
}

// categorySearchKey 处理输入框里的方向键 / Enter / Esc。
// 返回值 true 表示这次按键被输入框吃掉，不再传给窗口。
func (a *App) categorySearchKey(k ui.TextKey) bool {
	hits := a.categoryHits()
	switch k.Key {
	case ui.KeyEscape:
		a.setCategoryQuery("")
		a.categorySearchFlag().Set(false)
		return true
	case ui.KeyDown:
		if len(hits) == 0 {
			return false
		}
		a.setCategoryHit((a.getCategoryHit() + 1) % len(hits))
		return true
	case ui.KeyUp:
		if len(hits) == 0 {
			return false
		}
		a.setCategoryHit((a.getCategoryHit() - 1 + len(hits)) % len(hits))
		return true
	case ui.KeyEnter:
		if len(hits) == 0 || a.getCategoryHit() < 0 || a.getCategoryHit() >= len(hits) {
			return false
		}
		a.pickCategoryHit(hits[a.getCategoryHit()])
		return true
	}
	return false
}

// categoryHits 把全部一级分组下的二级分区摊平，按这套规则匹配并排序：
// 分区名命中排在前面，其次是分组名命中带出来的那些，最多 40 条。
func (a *App) categoryHits() []categoryHit {
	q := strings.TrimSpace(a.getCategoryQuery())
	if q == "" {
		return nil
	}

	var hits []categoryHit
	for gi, g := range a.getGroups() {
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
	return hits
}

func (a *App) pickCategoryHit(h categoryHit) {
	if h.GroupIndex == a.getGroupIndex() && h.CategoryIndex == a.getCategoryIndex() {
		// 搜到的就是当前这一档：只收掉搜索，不换代。
		a.moreFlag().Set(false)
		a.setCategoryQuery("")
		a.categorySearchFlag().Set(false)
		return
	}
	a.navFlip(a.ensureNavSeq())
	a.setGroupIndex(h.GroupIndex)
	a.setCategoryIndex(h.CategoryIndex)
	a.moreFlag().Set(false)
	a.setCategoryQuery("")
	a.categorySearchFlag().Set(false)
	a.reloadRooms()
}

func (a *App) categorySearchPanel() {
	// 面板按 catSearchKey（词 + 分区树代次）换代，这里取当下命中建一次。
	hits := ui.Untrack(a.categoryHits)
	// 面板本体按词换代（见 categorySearch 的 DynamicOn），所以这里这条
	// 建视图期分支是安全的：它只在换代时求值一次，而换的就是词。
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
	// 高亮项读信号：浮层只按词换代，键盘 ↑↓ 改的是同一个列表里的选中项，
	// 建视图那一刻算死的布尔永远不会变。
	picked := func() bool { return a.getCategoryHit() == i }
	row := ui.Row().Style(style.Padding(8, 10, 8, 10), style.Gap(10), style.Radius(theme.RadiusXS), style.Align(style.Center), style.Cursor(style.CursorPointer)).
		Label("分区结果:" + h.Category)
	// 选中与悬停共用一处赋值：先 Background(选中色) 再被悬停覆盖，
	// 键盘 ↑↓ 选中的那一条就没有底色。所以选中期间整层悬停样式不挂。
	//
	// 指针只影响绘制，不写模型：指针停在列表上时每帧写 CategoryHit 会把
	// 键盘 ↑↓ 刚改好的选中项覆盖掉。
	row.Style(style.Dynamic(func() style.Attr {
		rest := func() style.Color { return style.Transparent }
		if picked() {
			rest = theme.FillQuaternary
		}
		return hoverFillRestOn(!picked(), rest, theme.FillSecondary)
	}))
	row.OnClick(func() {
		a.setCategoryHit(i)
		a.pickCategoryHit(h)
	})
	row.Children(func() {
		ui.Text(h.Category).Style(style.FontSize(theme.TextSM), style.SingleLine(true), style.TextColor(theme.TextPrimary), style.Grow(1))
		ui.Text(h.Group).Style(style.FontSize(theme.Text2XS), style.TextColor(theme.TextTertiary), style.SingleLine(true))
	})
}

// secondaryRow 是二级分区行：chip 横滑 + 「全部」浮层入口 + 订阅按钮。
func (a *App) secondaryRow() {
	// 二级分区表是信号（后台加载、切平台、导入都写它），而 1.0 的视图只建
	// 一次：换一套 chip 就是换一代（见 ensureCatVer / bumpCategories）。
	ui.DynamicOn(func() catRowKey {
		return catRowKey{platform: a.getPlatform(), group: a.getGroupIndex(), ver: a.catTreeVer()}
	}, func(catRowKey) { a.secondaryRowBody() })
}

// secondaryRowBody 是二级分区行的本体，按一条代次建一次。
func (a *App) secondaryRowBody() {
	// 窗口宽度是从信号读的（Reader 在任何地方都能读，不用 ui.Current()）。
	size := ui.Current().Size()
	// 这一行真实能给 chips 的宽度：从第一枚 chip 的左沿，到订阅按钮左沿，再让开行间距。
	//   bodyPadX          正文左右内边距（1240 以下 10，常态 14）——c.Size() 是**窗口**
	//                     宽度，不是面板的，所以这一份得自己扣
	// + 面板左右内边距 14 / 14
	// + ScrollView 的左内边距 2（右边不扣：chips 是被 Scroll 盒子的右沿裁掉的，
	//   实测裁剪点正好在订阅按钮左沿往左 12）
	// + 行 gap 12
	// 少扣这一份，判成"装得下"而最后一枚 chip 其实被裁：用户看见半枚 chip，
	// 却没有「更多分区」入口。1052–1068 DIP 这一段原来就是这样（少扣 18）。
	avail := func() float32 {
		return size.Get().Width - 2*bodyPadXFor(size.Get().Width) -
			a.subscribeWidth() - 2*14 - 2 - 12
	}

	// 这一行按 catRowKey（平台 + 组下标 + 分区树代次）换代，取当下分类建一次。
	cats := ui.Untrack(a.currentCategories)
	// 二级分区是这一套里最"重"的一层：滑块是实心的 accent，
	// 一级和三级都是柔底。层的轻重按它在信息结构里的分量来，不都画成一样。
	box := measureChips(cats, theme.TextSM, labelWeight, chipPadH, chipGap, chipMaxW)
	a.navBox = box
	// 是否溢出直接问同一份格子：另写一遍量法，改一处忘另一处就会错。
	//
	// 但**可用宽度**必须每帧重读：写成一个建视图期的布尔，窗口改多大都停在
	// 第一次的结论上——「最后一枚 chip 被裁却没有入口」「窗口很宽还多一枚全部」
	// 都是这么来的。Show 的条件与 Watch 的输入都吃这个函数，它们跟着尺寸
	// 信号走。
	overflow := func() bool { return box.last() > avail() }

	row := ui.Row().Style(style.Gap(12), style.Align(style.Center))
	row.Children(func() {
		ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.Padding(2)).Scrollbars(false).Children(func() {
			ui.Row().Style(style.Gap(chipGap)).Children(func() {
				sliderAt("chip-slide", box, func() int { return a.getCategoryIndex() },
					chipH, theme.RadiusMD, theme.Accent)
				for i, name := range cats {
					a.categoryChip(i, name, box.w[i])
				}
			})
		})
		ui.Show(overflow, func() { a.moreButton(row) })
		a.subscribeButton()
	})
	// 「全部」入口不在了，它开着的浮层就得跟着关。PopoverBase 自己只在点
	// 外面 / Esc 时置 false；按钮整个不被构建时没人收尾，值留在那里，窗口
	// 一窄回来浮层会自己弹开。这条读的是同一个 overflow，所以尺寸一变就结算。
	ui.Watch(overflow, func(on, _ bool) {
		if !on {
			a.moreFlag().Set(false)
		}
	})
}

func (a *App) categoryChip(i int, name string, w float32) {
	// 选中与否读信号：滑块已经滑过来了，字色和 hover 底也得跟着走。
	picked := func() bool { return a.getCategoryIndex() == i }
	chip := ui.Box().Style(style.Height(chipH), style.Padding(0, chipPadH, 0, chipPadH), style.MaxWidth(chipMaxW), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.BorderWidth(1), style.BorderColor(style.Transparent)).Label("分类:" + name)
	chip.Group()
	// 底部那层淡色底不画：滑块就在这一层下面滑过去，chip 一旦有自己的底色，
	// 就会把正在经过的滑块整块盖住——切换时看起来像被吃掉。
	// 高亮只由滑块这一块材质承担，未选中就什么都不画；点下去的那一帧同样
	// 不画（这一帧滑块还在上一格），见 hoverFillWhenNot。
	chip.OnClick(func() {
		a.selectCategory(i)
	})
	chip.Style(hoverFillWhenNot(picked, theme.FillTertiary))
	chip.Children(func() {
		// 选中态由滑块承担，字色只分两档：选中是强调色，其余常态次级、
		// 指针经过提亮一级——悬停这一档交给样式层，不用在视图里问指针。
		ui.Text(name).
			Style(style.FontSize(theme.TextSM), style.SingleLine(true)).
			Style(pickInk(picked, theme.TextSecondary, theme.TextPrimary, theme.AccentText)).
			Style(pickWeight(picked))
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
	// 开着的时候是软强调底 + 强调字：两种状态各给一层，用 When 切，
	// 不是构建期读一次字段。
	open := a.moreFlag().Signal()
	btn := ui.Row().
		Style(style.Height(chipH), style.Padding(0, 13, 0, 13), style.Gap(4),
			style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center),
			style.Cursor(style.CursorPointer)).
		Style(hoverFill(theme.FillTertiary)).
		Style(style.Dynamic(func() style.Attr {
			if open.Get() {
				return style.Background(colorNow(theme.AccentSoft))
			}
			return style.Attr{}
		})).
		Label("更多分区")
	btn.Group()
	btn.OnClick(func() { a.moreFlag().Toggle() })

	// 墨水随「开着」在强调色与次级/悬停两档之间切：两种状态和颜色令牌都在
	// 一个 s.Dynamic 里算（s.When 里只收常量，不能包 hoverInk 的动态层）。
	ink := func() style.Attr {
		return style.Dynamic(func() style.Attr {
			if open.Get() {
				return hoverInk(colorNow(theme.AccentInk), colorNow(theme.AccentInk))
			}
			return hoverInk(colorNow(theme.TextSecondary), colorNow(theme.TextPrimary))
		})
	}

	btn.Children(func() {
		ui.Text("全部").
			Style(style.FontSize(theme.TextSM), style.FontWeight(500)).
			Style(ink())
		// 展开时箭头掉头：角度走样式过渡，触发器只写信号。
		ui.Icon(iconChevron).
			Style(style.FontSize(12)).
			Style(ink()).
			Style(style.Rotate(func() float32 {
				if open.Get() {
					return 180
				}
				return 0
			})).
			Style(ui.Animate(&ui.Transition{Animation: theme.Chrome(), Pose: true, Colors: true}))
	})

	ui.PopoverBase(row, open, func(panel ui.Element) {
		// 浮层宽度、列数跟着窗口走：给函数，不给建浮层那一刻的常数。
		panel.Style(style.Width(func() style.Length { return style.Px(a.morePanelWidth()) }))
		panel.Style(style.Padding(16), style.Radius(theme.RadiusXL),
			style.Background(theme.BgElevated), style.BorderWidth(1), style.BorderColor(theme.Border),
			style.Shadow(func() []style.BoxShadow {
				return []style.BoxShadow{
					{Y: 22, Blur: 56, Spread: -22, Color: colorNow(theme.ShadowPanel)},
					{Y: 4, Blur: 12, Color: colorNow(theme.ShadowContact)},
				}
			}))
		// 列数只跟宽度走：跨过一格的最小宽时才重排。
		ui.DynamicOn(func() int { return morePanelCols(a.morePanelWidth()) }, func(cols int) {
			a.morePanel(cols)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 12})
}

// morePanelWidth 是「全部」浮层的宽度：min(720px, 二级分区行的宽度)。
func (a *App) morePanelWidth() float32 {
	// Peek：浮层宽度按当下窗口算一次，跟着窗口走的活值由 style.Width 的函数
	// 承担（见下面 panel.Style）。
	winW := ui.Current().Size().Peek().Width
	w := winW - 2*14 // 分区栏面板的左右 padding
	if w > morePanelMaxW {
		w = morePanelMaxW
	}
	return w
}

// morePanelCols 是「全部」浮层在当前宽度下能放几列。
func morePanelCols(w float32) int {
	inner := w - 2*16 // 浮层自身的 padding
	cols := max(int((inner+moreItemGap)/(moreItemMinW+moreItemGap)), 1)
	return cols
}

func (a *App) morePanel(cols int) {
	// 浮层里选一项会关掉浮层，这里取当下分组建一次。
	group := ui.Untrack(a.currentGroup)
	cats := group.Categories

	ui.Row().Style(style.Padding(0, 4, 10, 4), style.Gap(10), style.Align(style.Baseline)).Children(func() {
		ui.Text(group.Name).Style(style.FontSize(theme.TextMD), style.FontWeight(600), style.TextColor(theme.TextPrimary), style.Grow(1))
		ui.Textf("%d 个分区", len(cats)).Style(style.FontSize(theme.Text2XS), style.TextColor(theme.TextTertiary))
	})

	ui.ScrollView().Style(style.MaxHeight(morePanelMaxH)).Children(func() {
		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(moreItemGap)).Children(func() {
			for i, name := range cats {
				a.morePanelItem(i, name)
			}
		})
	})
}

func (a *App) morePanelItem(i int, name string) {
	active := i == ui.Untrack(a.getCategoryIndex)
	item := ui.Box().Style(style.Height(moreItemH), style.Padding(0, 10, 0, 10), style.Radius(theme.RadiusXS), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
		Label("分类:" + name)
	item.Group()
	if active {
		item.Style(style.Background(theme.Accent))
	} else {
		item.Style(hoverFill(theme.FillQuaternary))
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
		txt.Style(style.FontWeight(500)).Style(hoverInk(rest, on))
		if active {
			txt.Style(style.FontWeight(600))
		}
	})
}

// subscribeButton 是二级分区行右侧的订阅入口。
// 未订阅：1px 描边 + accent-ink 字；已订阅：accent 实底 + accent-text 字。
func (a *App) subscribeButton() {
	// 订阅状态从字段读：getSubs/getPlatform/... 都挂着版本信号，改了会重算。
	subscribed := func() bool { return a.subscribed() }
	btn := ui.Row().Style(style.Height(chipH), style.Padding(0, 13, 0, 13), style.Gap(6), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
		// Label 固定「订阅分区」，和升级前一致：状态由里面的文案表达。
		Label("订阅分区")
	btn.Style(style.Dynamic(func() style.Attr {
		if subscribed() {
			return style.Of(style.Background(colorNow(theme.Accent)), style.BorderWidth(1), style.BorderColor(style.Transparent))
		}
		// 未订阅常态透明，指针经过才铺 AccentSoft 并把描边换成强调色——
		// 与升级前 hoverSurface / hoverInk 的几种状态一致。
		return style.Of(
			style.Background(style.Transparent),
			style.Hover(
				style.Background(colorNow(theme.AccentSoft)),
				style.BorderColor(colorNow(theme.AccentInk)),
			),
			style.BorderWidth(1),
			style.BorderColor(colorNow(theme.BorderFunctional)),
			inkFade(),
		)
	}))
	btn.OnClick(func() {
		a.toggleSubscribe()
	})
	col := func() style.Color {
		if subscribed() {
			return colorNow(theme.AccentText)
		}
		return colorNow(theme.AccentInk)
	}
	btn.Children(func() {
		ui.Icon(func() *ui.SVG {
			if subscribed() {
				return iconCheck
			}
			return iconPlus
		}).Style(style.FontSize(13), style.TextColor(col))
		ui.Text(func() string {
			if subscribed() {
				return "已订阅"
			}
			return "订阅分区"
		}).Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.TextColor(col))
	})
}

// textWidth 量一段文字在给定字号 / 字重下的宽度，用于复刻 DOM 的溢出判断。
func textWidth(s string, size, weight float32) float32 {
	l := ui.ShapeText(s, style.Of(style.FontSize(size), style.FontWeight(style.Weight(int(weight)))), 0)
	return l.Width
}
