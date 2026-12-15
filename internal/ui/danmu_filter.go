package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 过滤面板的尺寸。宽度和弹幕设置面板对齐（232）；输入框 34 高，
// 列表最高 168——词多了在面板里滚，不把浮层顶出窗口。
const (
	danmuFilterMaxH float32 = 168
)

// danmuFilterButton 是控制台里的弹幕过滤入口（漏斗图标）。
//
// 只有点击才开，不做 hover 打开：面板里有输入框，指针路过就弹出来会打断
// 正在打字的操作，也不像个能久留的面板。关闭交给 PopoverBase 自己处理——
// 点面板外面、按 Esc、再点一次按钮都收得回去。
func (a *App) danmuFilterButton() {
	btn := ui.Box().Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label("弹幕屏蔽")
	// TODO(mygo 1.0): this handler changes a.DanmuFilterOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	btn.OnClick(func() {
		a.DanmuFilterOpen = !a.DanmuFilterOpen
	})
	col := playerIconColor(btn, a.DanmuFilterOpen)
	btn.Children(func() { danmuTVIcon(iconDanmuBadgeFilter, col, col) })

	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.DanmuFilterOpen in a *ui.Signal and pass it
	ui.PopoverBase(btn, &a.DanmuFilterOpen, func(panel ui.Element) {
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(s.Width(danmuPanelW)).Style(s.Padding(14, 16, 14, 16)).Style(s.Radius(16)).Style(s.BorderWidth(1), s.BorderColor(theme.MediaHair)).Style(s.Shadow(s.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: 0, Color: theme.MediaShadow})).Style(s.Margin(0, 0, 10, 0)).
			AttachTo(btn, s.AnchorTopRight, s.AnchorBottomRight)
		panel = mediaPanel(panel)
		panel.Children(func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				a.danmuFilterHeader()
				// 输入框与已加的词语合成一个标签输入：回车 / 逗号 / 失焦提交，
				// 点药丸上的叉删除，去重忽略大小写。词多时在面板里滚。
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(danmuFilterMaxH)).
					TrackScroll(&a.danmuFilterScroll).Children(func() {
					tag, changed := danmuTagInput(&a.DanmuFilters, "弹幕屏蔽词", "输入关键词，回车添加")
					tag.Style(s.Background(theme.MediaRow)).Style(s.BorderWidth(1), s.BorderColor(theme.MediaRowLine))
					if *changed {
						a.markDirty()
					}
				})
			})
		})
	})
}

func (a *App) danmuFilterHeader() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text("屏蔽词").Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(theme.MediaText), s.Grow(1))
		ui.Textf("%d 个", len(a.DanmuFilters)).
			Style(s.FontSize(theme.Text2XS), s.TextColor(theme.Accent))
	})
}

// danmuBlocked 报告一条弹幕是否命中屏蔽词。
//
// 命中就整条丢：既不上屏也不进右侧历史——只挡画面、面板里照常滚动，
// 等于没过滤。
func (a *App) danmuBlocked(text string) bool {
	if len(a.DanmuFilters) == 0 || text == "" {
		return false
	}
	low := strings.ToLower(text)
	for _, word := range a.DanmuFilters {
		if word == "" {
			continue
		}
		if strings.Contains(low, strings.ToLower(word)) {
			return true
		}
	}
	return false
}
