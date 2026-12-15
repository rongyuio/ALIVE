package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 配色面板的尺寸与锚点。
//
// 面板挂在配色按钮下方（top: 100% + 10, right: 0），
// 原生这边面板画在 Shell 最上层（否则会被页面内容盖住），所以位置按
// 「按钮右边缘距窗口右边多远」直接算：padding 14 + 窗口按钮 118 + 间隔 8
// + 分隔线 1 + 间隔 8 ≈ 149。
const (
	palettePanelW = 352
)

// paletteButton 是工具组里的配色按钮：chromeH 见方，图标 + 右下角一枚当前强调色的小点。
func (a *App) paletteButton() {
	btn := ui.Box().Style(s.Width(chromeH), s.Height(chromeH), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label("配色面板")
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := btn.Hovered()
	if a.PaletteOpen || hovered {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(s.Background(theme.FillTertiary))
	}
	// TODO(mygo 1.0): this handler changes a.PaletteOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	btn.OnClick(func() {
		a.PaletteOpen = !a.PaletteOpen
	})
	btn.Children(func() {
		col := theme.TextSecondary
		if a.PaletteOpen || hovered {
			col = theme.TextPrimary
		}
		ui.Icon(iconPalette).Style(s.FontSize(18), s.TextColor(col))

		// 小色点：用 1.5px 的地面色描边充当 box-shadow 的那圈隔离
		ui.Box().Style(s.Position(s.Absolute), s.Right(9), s.Bottom(8), s.Width(6), s.Height(6), s.Radius(theme.RadiusFull), s.Background(theme.Accent), s.BorderWidth(1.5), s.BorderColor(theme.BgPrimary))
	})

	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.PaletteOpen in a *ui.Signal and pass it
	ui.PopoverBase(btn, &a.PaletteOpen, func(panel ui.Element) {
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(s.Width(palettePanelW)).Style(s.Padding(12)).Style(s.Radius(theme.RadiusXL)).Style(s.Background(theme.BgElevated)).Style(s.BorderWidth(1), s.BorderColor(theme.Border)).
			Label("配色浮层").
			// --shadow-lg: 0 38px 72px -30px rgba(0,0,0,.Style(s.Shadow(s.BoxShadow{X: 0, Y: 38, Blur: 72, Spread: -30, Color: theme.ShadowModal})).Style(s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: 0, Color: theme.ShadowContact})).Style(s.Margin(10, 0, 0, 0)).
			AttachTo(btn, s.AnchorBottomRight, s.AnchorTopRight)
		a.palettePanel()
	})
}

// 夜 / 日 / 跟随系统的三种选择。取值会落盘，改名要连带迁移。
const (
	themeModeSystem = "system"
	themeModeDark   = "dark"
	themeModeLight  = "light"
)

// themeWantsDark 报告当前选择希望用深色还是浅色配色。
func (a *App) themeWantsDark(systemDark bool) bool {
	switch a.ThemeMode {
	case themeModeDark:
		return true
	case themeModeLight:
		return false
	default:
		return systemDark
	}
}

// syncThemeMode 让当前配色跟上「夜 / 日 / 跟随系统」的选择。
//
// 同色系日夜成对存在（青柠 · 夜 / 青柠 · 日），所以只切换同一色的另一半，
// 不把用户选的色系换掉。跟随系统时每帧按系统外观校正，系统切主题不用重启。
func (a *App) syncThemeMode(systemDark bool) {
	// 全屏时 Shell 整块跳过 Navbar，配色 / 登录按钮（两个浮层的锚点）
	// 一起消失；开关状态却留在 App 上，退出全屏后 PopoverBase 看到
	// open 仍为 true，浮层会在没有点击的情况下自己弹回来。Navbar 对
	// SearchOpen 有「按钮不在就收掉」的处理，全屏这条路以前漏了。
	// syncThemeMode 是 Shell 每帧必经、且不依赖顶栏的入口，清理放在
	// 这里才能在顶栏缺席的帧里也执行到。
	if a.playerFullscreen() {
		a.PaletteOpen = false
		a.AuthOpen = false
	}

	a.systemDark = systemDark
	want := a.themeWantsDark(systemDark)
	cur := theme.Find(a.PaletteID)
	if cur == nil {
		if want {
			a.PaletteID = theme.Palettes[0].ID
		} else {
			a.PaletteID = theme.Counterpart(theme.Palettes[0].ID)
		}
		return
	}
	// 旧版落盘的 ID 在这里归一成新 ID；下一次保存写的才是新值。
	a.PaletteID = cur.ID
	if cur.Dark != want {
		a.PaletteID = theme.Counterpart(cur.ID)
	}
}

// palettePanel 是六套配色的选择面板。
//
// 布局：352 宽、两列、每格上方一条三色预览带，
// 下面写配色名和明暗；选中项用强调色描边 + 右上角一枚勾。
func (a *App) palettePanel() {
	dark := theme.Current().Dark

	ui.Column().Style(s.Gap(10)).Children(func() {
		// ---- 标题行：左边标题，右边夜 / 日 / 跟随系统
		ui.Row().Style(s.Padding(2, 4, 8, 4), s.Align(s.Center)).Children(func() {
			ui.Text("主题配色").Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(theme.TextPrimary))
			ui.Box().Style(s.Grow(1))
			a.themeModeButton()
		})

		// ---- 两列配色格：只列当前这一侧的三套，日夜由上面的按钮决定
		ui.Box().Style(s.Width(palettePanelW-24), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(6)).Children(func() {
			for _, p := range theme.Side(dark) {
				a.paletteItem(p)
			}
		})
	})
}

// themeModeButton 是标题行右侧的圆形按钮：一个按钮循环切换
// 日 → 夜 → 跟随系统，当前状态由图标表达。
//
// 三个状态各占一个按钮会挤掉标题、而且三种选择本来就是同一件事的三种取值，
// 圆形按钮 + 图标更像一个开关，不用读字。
func (a *App) themeModeButton() {
	icon, label := themeModeIcon(a.ThemeMode)
	btn := ui.Box().Style(s.Width(26), s.Height(26), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
		Label("配色模式 " + label).
		Tooltip("配色模式：" + label + "（点击切换）")
	// 常态就有底：这颗圆钮坐在 SurfaceChrome 托盘里，透明着只剩一个图标。
	// hoverSurface 的常态是透明，所以常态色必须走 Rest 版本从这儿传进去。
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	btn.Style(s.Background(hoverSurfaceRest(btn, "palette-mode-bg", btn.Hovered(),
		theme.FillQuaternary, theme.FillTertiary)))
	// TODO(mygo 1.0): this handler changes a.ThemeMode, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	btn.OnClick(func() {
		a.ThemeMode = themeModeNext(a.ThemeMode)
		// 立即按新选择换到同色系的另一半，面板里的格子跟着换。
		a.syncThemeMode(a.systemDark)
		a.markDirty()
	})
	btn.Children(func() {
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		col := hoverInk(btn, "palette-mode-ink", btn.Hovered(), theme.TextSecondary, theme.TextPrimary)
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(s.FontSize(15), s.TextColor(col))
	})
}

// themeModeNext 是按钮的切换顺序：日 → 夜 → 跟随系统 → 日。
func themeModeNext(mode string) string {
	switch mode {
	case themeModeLight:
		return themeModeDark
	case themeModeDark:
		return themeModeSystem
	default:
		return themeModeLight
	}
}

// themeModeIcon 返回某个模式对应的图标与文案。
func themeModeIcon(mode string) (*ui.SVG, string) {
	switch mode {
	case themeModeLight:
		return iconSun, "日"
	case themeModeDark:
		return iconMoon, "夜"
	default:
		return iconSystemTheme, "跟随系统"
	}
}

// paletteItem 是配色面板里的一格。
func (a *App) paletteItem(p *theme.Palette) {
	active := p.ID == a.PaletteID

	item := ui.Column().Style(s.Width((palettePanelW-24-6)/2), s.Gap(6), s.Padding(7), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Cursor(s.CursorPointer)).Label("配色:" + p.Name)
	if active {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		item.Style(s.BorderWidth(1), s.BorderColor(theme.AccentLine)).Style(s.Background(theme.FillTertiary))
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		item.Style(s.BorderColor(theme.BorderStrong)).Style(s.Background(hoverSurfaceRest(item, "palette-item-bg",
			item.Hovered(), theme.FillQuaternary, theme.FillTertiary)))
	}
	// TODO(mygo 1.0): this handler changes a.PaletteID, a.PaletteOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	item.OnClick(func() {
		a.PaletteID = p.ID
		a.PaletteOpen = false
		a.markDirty()
	})

	item.Children(func() {
		// 三色预览带：地 / 文字 / 强调色，等分
		swatch := ui.Row().Style(s.Height(30), s.Radius(7))
		// TODO(mygo 1.0): ClipInset is an attribute now: s.ClipInset(s.Inset{Top, Right, Bottom, Left})
		swatch.ClipInset(0, 0, 0, 0, 7)
		swatch.Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, hex := range p.Swatch {
				// TODO(mygo 1.0): .Background(theme.HexColor(hex)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Grow(1), s.Height(30), s.Background(theme.HexColor(hex)))
			}
		})

		ui.Column().Style(s.Gap(1)).Children(func() {
			// 只留配色名：深浅由上面的圆形按钮决定，说明文字在面板宽度里
			// 只会折成两行，压住下一格。
			ui.Text(p.Name).Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.SingleLine(true), s.TextColor(theme.TextPrimary))
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if active {
			badge := ui.Box().Style(s.Position(s.Absolute), s.Top(11), s.Right(11), s.Width(18), s.Height(18), s.Radius(9), s.Background(theme.Accent), s.Align(s.Center), s.Justify(s.Center))
			badge.Children(func() {
				ui.Icon(iconCheck).Style(s.FontSize(10), s.TextColor(theme.AccentText))
			})
		}
	})
}
