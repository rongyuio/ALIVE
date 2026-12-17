package ui

import (
	"fmt"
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
	open := a.danmuFilterFlag().Signal()
	btn := ui.Box().
		Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer)).
		Label("弹幕屏蔽")
	btn.Style(s.Dynamic(func() s.Attr {
		if open.Get() {
			return s.TextColor(colorNow(theme.Accent))
		}
		return s.Of(s.TextColor(playerIcon), s.Hover(s.TextColor(playerIconOn)), inkFade())
	}))
	btn.OnClick(func() { a.danmuFilterFlag().Toggle() })
	btn.Children(func() {
		// 面板开着时图标是强调色，和别的控制条按钮同一套语言；关着时
		// 颜色从按钮继承，hover 整个 30×30 热区都会提亮。
		box := ui.Box().Style(s.Width(danmuTVSize), s.Height(danmuTVSize))
		box.Children(func() {
			ui.Icon(iconDanmuTV).Style(s.Width(danmuTVSize), s.Height(danmuTVSize))
			ui.Icon(iconDanmuBadgeFilter).
				Style(s.Width(danmuTVSize), s.Height(danmuTVSize), s.Position(s.Absolute), s.Top(0), s.Left(0))
		})
	})

	ui.PopoverBase(btn, open, func(panel ui.Element) {
		panel.Style(s.Width(danmuPanelW), s.Padding(14, 16, 14, 16), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(theme.MediaHair),
			s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Color: theme.MediaShadow}))
		panel = mediaPanel(panel)
		panel.Children(func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				a.danmuFilterHeader()
				// 输入框与已加的词语合成一个标签输入：回车 / 逗号 / 失焦提交，
				// 点药丸上的叉删除，去重忽略大小写。词多时在面板里滚。
				if a.danmuFilterScroll == nil {
					a.danmuFilterScroll = ui.NewScrollState()
				}
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(danmuFilterMaxH)).
					TrackScroll(a.danmuFilterScroll).Children(func() {
					danmuTagInput(a.ensureDanmuFilters(), "弹幕屏蔽词", "输入关键词，回车添加", func() {
						a.markDirty()
						a.bumpDanmuFilterVer()
					})
				})
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 10})
}

func (a *App) ensureDanmuFilterVer() *ui.Signal[int] {
	if a.danmuFilterVer == nil {
		a.danmuFilterVer = ui.NewSignal(0)
	}
	return a.danmuFilterVer
}

func (a *App) bumpDanmuFilterVer() {
	a.ensureDanmuFilterVer().Update(func(v int) int { return v + 1 })
}

func (a *App) danmuFilterHeader() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text("屏蔽词").Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(theme.MediaText), s.Grow(1))
		// 计数盯词表版本号：面板建一次，词表在标签输入里增删后这里要跟着变。
		ui.Text(func() string {
			_ = a.ensureDanmuFilterVer().Get()
			return fmt.Sprintf("%d 个", len(a.getDanmuFilters()))
		}).Style(s.FontSize(theme.Text2XS), s.TextColor(theme.Accent))
	})
}

// danmuBlocked 报告一条弹幕是否命中屏蔽词。
//
// 命中就整条丢：既不上屏也不进右侧历史——只挡画面、面板里照常滚动，
// 等于没过滤。
func (a *App) danmuBlocked(text string) bool {
	if len(a.getDanmuFilters()) == 0 || text == "" {
		return false
	}
	low := strings.ToLower(text)
	for _, word := range a.getDanmuFilters() {
		if word == "" {
			continue
		}
		if strings.Contains(low, strings.ToLower(word)) {
			return true
		}
	}
	return false
}
