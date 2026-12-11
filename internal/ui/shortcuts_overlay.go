package ui

import (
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
func (a *App) shortcutsOverlay(c *ui.Context) {
	// 和数据同步面板同一套：Modal 让窗口级快捷键等待，否则遮罩盖住整屏时
	// Space / K / F / M 仍会穿到 Shell 的 shellKeys，对背后正在播的那一路
	// 生效。
	//
	// 代价是 shellKeys 在这一层开着时一个键也收不到——Context.Shortcut 在
	// 模态子树之外恒返回 false（third_party/mygo/ui/context.go 的 insideModal）。
	// 所以 Esc 和唤起它的那个 ? 都得由这一层自己绑：OverlayShortcut 走的是
	// 浮层的投递，不受这道闸门影响。少绑 ? 的话，面板打开就再也关不掉，
	// 只有点遮罩一条路。
	bg := ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.RGBA(0, 0, 0, .18)).AlignItems(ui.Center).Padding(c.Theme().Space(5)).Modal().Label("关闭快捷键说明")
	if bg.Clicked() || bg.OverlayShortcut(0, ui.KeyEscape) || bg.OverlayShortcut(ui.Shift, ui.KeySlash) {
		a.ShortcutsOpen = false
	}
	bg.Children(func() {
		ui.Box(c).Grow(1)
		panel := ui.Column(c).Width(420).Padding(20, 20, 18, 20).
			Radius(theme.RadiusXL).Background(theme.BgElevated).
			Border(1, theme.Border).
			Shadow(0, 24, 60, -24, theme.ShadowPanel).Shadow(0, 4, 12, 0, theme.ShadowContact)
		// 点面板本身不该关掉它
		if panel.Clicked() {
			a.ShortcutsOpen = true
		}
		panel.Children(func() {
			ui.Text(c, "快捷键").FontSize(theme.TextLG).FontWeight(600).
				TextColor(theme.TextPrimary)
			ui.Column(c).Gap(6).Padding(0, 0, 0, 0).Children(func() {
				for i, s := range shortcuts {
					a.shortcutRow(c, s.key, s.action, i == len(shortcuts)-1)
				}
			})
		})
		ui.Box(c).Grow(2)
	})
}

// shortcutRow 是一行「按键胶囊 + 说明」，最后一行不带分隔线。
func (a *App) shortcutRow(c *ui.Context, key, action string, last bool) {
	ui.Column(c).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Padding(7, 2, 7, 2).Gap(16).Children(func() {
			ui.Box(c).Padding(3, 8, 3, 8).Radius(theme.RadiusXS).
				Background(theme.FillQuaternary).Children(func() {
				ui.Text(c, key).FontSize(theme.TextXS).FontWeight(600).
					TextColor(theme.TextSecondary).FontFeatures("tnum")
			})
			ui.Text(c, action).FontSize(theme.TextSM).TextColor(theme.TextPrimary).Grow(1)
		})
		if !last {
			ui.Box(c).Height(1).Background(theme.Separator)
		}
	})
}
