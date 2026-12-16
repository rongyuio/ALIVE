package ui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// shortcuts 是播放页的快捷键说明。
var shortcuts = []struct{ key, action string }{
	{"Space / K", "播放 / 暂停"},
	{"F", "进入 / 退出全屏"},
	{"M", "静音 / 取消静音"},
	{"Esc", "退出全屏；再按收进岛"},
	{"?", "打开 / 关闭本说明"},
}

// shortcutsOverlay 是 ? 唤出的快捷键说明：居中弹层，点空白或 Esc 关掉。
func (a *App) shortcutsOverlay() {
	// 和数据同步面板同一套：Modal 让窗口级快捷键等待，否则遮罩盖住整屏时
	// Space / K / F / M 仍会穿到 Shell 的 shellKeys，对背后正在播的那一路
	// 生效。
	//
	// 代价是 shellKeys 在这一层开着时一个键也收不到——Context.Shortcut 在
	// 模态子树之外恒返回 false（third_party/mygo/ui/context.go 的 insideModal）。
	// 所以 Esc 和唤起它的那个 ? 都得由这一层自己绑：OverlayShortcut 走的是
	// 浮层的投递，不受这道闸门影响。少绑 ? 的话，面板打开就再也关不掉，
	// 只有点遮罩一条路。
	c := ui.Current()
	// TODO(mygo 1.0): .Padding(c.Theme().Space(5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// 读一次：遮罩内距按当前配色算，配色换了外壳整棵树会重建。
	bg := ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(style.RGBA(0, 0, 0, .18)), style.Align(style.Center), style.Padding(ui.Untrack(c.Theme).Space(5))).Modal().Label("关闭快捷键说明")
	// 点遮罩与两个快捷键都只是「关掉」，挂成回调而不是每帧问一次。
	bg.OnClick(func() { a.shortcutsFlag().Set(false) })
	bg.OverlayShortcut(0, ui.KeyEscape, func() { a.shortcutsFlag().Set(false) })
	bg.OverlayShortcut(ui.Shift, ui.KeySlash, func() { a.shortcutsFlag().Set(false) })
	bg.Children(func() {
		ui.Box().Style(style.Grow(1))
		panel := ui.Column().Style(style.Width(420), style.Padding(20, 20, 18, 20), style.Radius(theme.RadiusXL), style.Background(theme.BgElevated), style.BorderWidth(1), style.BorderColor(theme.Border), style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -24, Color: theme.ShadowPanel}, style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: theme.ShadowContact}))
		// 点面板本身不该关掉它
		// TODO(mygo 1.0): this handler changes a.ShortcutsOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		panel.OnClick(func() {
			a.shortcutsFlag().Set(true)
		})
		panel.Children(func() {
			ui.Text("快捷键").Style(style.FontSize(theme.TextLG), style.FontWeight(600), style.TextColor(theme.TextPrimary))
			ui.Column().Style(style.Gap(6), style.Padding(0, 0, 0, 0)).Children(func() {
				for i, s := range shortcuts {
					a.shortcutRow(s.key, s.action, i == len(shortcuts)-1)
				}
			})
		})
		ui.Box().Style(style.Grow(2))
	})
}

// shortcutRow 是一行「按键胶囊 + 说明」，最后一行不带分隔线。
func (a *App) shortcutRow(key, action string, last bool) {
	ui.Column().Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Padding(7, 2, 7, 2), style.Gap(16)).Children(func() {
			ui.Box().Style(style.Padding(3, 8, 3, 8), style.Radius(theme.RadiusXS), style.Background(theme.FillQuaternary)).Children(func() {
				ui.Text(key).Style(style.FontSize(theme.TextXS), style.FontWeight(600), style.TextColor(theme.TextSecondary), style.FontFeatures("tnum"))
			})
			ui.Text(action).Style(style.FontSize(theme.TextSM), style.TextColor(theme.TextPrimary), style.Grow(1))
		})
		if !last {
			ui.Box().Style(style.Height(1), style.Background(theme.Separator))
		}
	})
}
