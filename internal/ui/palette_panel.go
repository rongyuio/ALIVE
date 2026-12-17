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
	// 开着与悬停都是「这枚按钮在被看」，只是浓度不同：两档各给一层，
	// 开着压过悬停（When 在 Hover 之后写）。
	open := a.paletteFlag().Signal()
	btn := ui.Box().
		Style(s.Width(chromeH), s.Height(chromeH), s.Radius(theme.RadiusFull),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
		Style(s.Dynamic(func() s.Attr {
			ft := colorNow(theme.FillTertiary)
			return s.Of(
				s.Background(s.Transparent),
				s.Hover(s.Background(ft)),
				s.When(open.Get, s.Background(ft)),
			)
		})).
		Style(inkFade()).
		Label("配色面板")
	btn.Group()
	btn.OnClick(func() { a.paletteFlag().Toggle() })
	btn.Children(func() {
		ui.Icon(iconPalette).
			Style(s.FontSize(18)).
			Style(hoverInk(theme.TextSecondary, theme.TextPrimary)).
			Style(s.Dynamic(func() s.Attr {
				if open.Get() {
					return s.TextColor(colorNow(theme.TextPrimary))
				}
				return s.Attr{}
			}))

		// 小色点：用 1.5px 的地面色描边充当 box-shadow 的那圈隔离
		ui.Box().Style(s.Position(s.Absolute), s.Right(9), s.Bottom(8), s.Width(6), s.Height(6), s.Radius(theme.RadiusFull), s.Background(theme.Accent), s.BorderWidth(1.5), s.BorderColor(theme.BgPrimary))
	})

	ui.PopoverBase(btn, open, func(panel ui.Element) {
		panel.Style(s.Width(palettePanelW), s.Padding(12), s.Radius(theme.RadiusXL),
			s.Background(theme.BgElevated), s.BorderWidth(1), s.BorderColor(theme.Border),
			s.Shadow(func() []s.BoxShadow {
				return []s.BoxShadow{
					{Y: 38, Blur: 72, Spread: -30, Color: colorNow(theme.ShadowModal)},
					{Y: 6, Blur: 16, Color: colorNow(theme.ShadowContact)},
				}
			})).
			Label("配色浮层")
		a.palettePanel()
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 10})
}

// 夜 / 日 / 跟随系统的三种选择。取值会落盘，改名要连带迁移。
const (
	themeModeSystem = "system"
	themeModeDark   = "dark"
	themeModeLight  = "light"
)

// ensurePaletteSig 是当前配色 ID 的唯一状态，默认第一套配色。
func (a *App) ensurePaletteSig() *ui.Signal[string] {
	if a.paletteSig == nil {
		a.paletteSig = ui.NewSignal(theme.Palettes[0].ID).OwnedWrite()
	}
	return a.paletteSig
}

// ensureThemeModeSig 是夜 / 日 / 跟随系统选择的唯一状态，默认跟随系统。
func (a *App) ensureThemeModeSig() *ui.Signal[string] {
	if a.themeModeSig == nil {
		a.themeModeSig = ui.NewSignal(themeModeSystem)
	}
	return a.themeModeSig
}

func (a *App) getPaletteID() string { return a.ensurePaletteSig().Get() }

func (a *App) getThemeMode() string { return a.ensureThemeModeSig().Get() }

func (a *App) setPaletteID(id string) { a.ensurePaletteSig().Set(id) }

func (a *App) setThemeMode(mode string) { a.ensureThemeModeSig().Set(mode) }

// themeWantsDark 报告当前选择希望用深色还是浅色配色。
func (a *App) themeWantsDark(systemDark bool) bool {
	switch a.ensureThemeModeSig().Peek() {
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
		a.paletteFlag().Set(false)
		a.setAuthOpen(false)
	}

	a.systemDark = systemDark
	want := a.themeWantsDark(systemDark)
	cur := theme.Find(a.ensurePaletteSig().Peek())
	if cur == nil {
		if want {
			a.setPaletteID(theme.Palettes[0].ID)
		} else {
			a.setPaletteID(theme.Counterpart(theme.Palettes[0].ID))
		}
		return
	}
	// 旧版落盘的 ID 在这里归一成新 ID；下一次保存写的才是新值。
	next := cur.ID
	if cur.Dark != want {
		next = theme.Counterpart(cur.ID)
	}
	if next != a.ensurePaletteSig().Peek() {
		a.setPaletteID(next)
	}
}

// palettePanel 是六套配色的选择面板。
//
// 布局：352 宽、两列、每格上方一条三色预览带，
// 下面写配色名和明暗；选中项用强调色描边 + 右上角一枚勾。
func (a *App) palettePanel() {
	ui.Column().Style(s.Gap(10)).Children(func() {
		// ---- 标题行：左边标题，右边夜 / 日 / 跟随系统
		ui.Row().Style(s.Padding(2, 4, 8, 4), s.Align(s.Center)).Children(func() {
			ui.Text("主题配色").Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(theme.TextPrimary))
			ui.Box().Style(s.Grow(1))
			a.themeModeButton()
		})

		// ---- 两列配色格：只列当前这一侧的三套，日夜由上面的按钮决定
		// 夜间 / 日间在面板开着时切换，这半边要跟着换（配色变了不重建外壳）。
		ui.Box().Style(s.Width(palettePanelW-24), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(6)).Children(func() {
			ui.DynamicOn(func() bool { return theme.Current().Dark }, func(dark bool) {
				for _, p := range theme.Side(dark) {
					a.paletteItem(p)
				}
			})
		})
	})
}

// themeModeButton 是标题行右侧的圆形按钮：一个按钮循环切换
// 日 → 夜 → 跟随系统，当前状态由图标表达。
//
// 三个状态各占一个按钮会挤掉标题、而且三种选择本来就是同一件事的三种取值，
// 圆形按钮 + 图标更像一个开关，不用读字。
func (a *App) themeModeButton() {
	mode := a.ensureThemeModeSig()
	label := func() string { _, l := themeModeIcon(mode.Get()); return l }
	btn := ui.Box().Style(s.Width(26), s.Height(26), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
		Label(func() string { return "配色模式 " + label() }).
		Tooltip(func() string { return "配色模式：" + label() + "（点击切换）" })
	// 常态就有底：这颗圆钮坐在 SurfaceChrome 托盘里，透明着只剩一个图标。
	// hoverSurface 的常态是透明，所以常态色必须走 Rest 版本从这儿传进去。
	btn.Style(hoverFillRest(theme.FillQuaternary, theme.FillTertiary))
	btn.OnClick(func() {
		a.setThemeMode(themeModeNext(a.getThemeMode()))
		// 立即按新选择换到同色系的另一半，面板里的格子跟着换。
		a.syncThemeMode(a.systemDark)
		a.markDirty()
	})
	btn.Group()
	btn.Children(func() {
		col := hoverInk(theme.TextSecondary, theme.TextPrimary)
		ui.Icon(func() *ui.SVG { ico, _ := themeModeIcon(mode.Get()); return ico }).Style(s.FontSize(15), col)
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
	active := func() bool { return p.ID == a.getPaletteID() }

	item := ui.Column().Style(s.Width((palettePanelW-24-6)/2), s.Gap(6), s.Padding(7), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Cursor(s.CursorPointer)).Label("配色:" + p.Name)
	// 选中态跟着配色信号走（日 / 夜按钮会把另一侧也换成选中色），不能写成建
	// 视图那一刻的布尔。颜色令牌是活值函数，s.When 只收常量，所以整块走 s.Dynamic。
	item.Style(s.Dynamic(func() s.Attr {
		border := colorNow(theme.BorderStrong)
		if active() {
			border = colorNow(theme.AccentLine)
		}
		rest := colorNow(theme.FillQuaternary)
		if active() {
			rest = colorNow(theme.FillTertiary)
		}
		return s.Of(s.BorderColor(border), hoverFillRestOn(!active(), rest, theme.FillTertiary))
	}))
	item.OnClick(func() {
		a.setPaletteID(p.ID)
		a.paletteFlag().Set(false)
		a.markDirty()
	})

	item.Children(func() {
		// 三色预览带：地 / 文字 / 强调色，等分
		swatch := ui.Row().Style(s.Height(30), s.Radius(7))
		swatch.Style(s.ClipInset(s.Inset{Radius: 7}))
		swatch.Children(func() {
			for _, hex := range p.Swatch {
				ui.Box().Style(s.Grow(1), s.Height(30), s.Background(theme.HexColor(hex)))
			}
		})

		ui.Column().Style(s.Gap(1)).Children(func() {
			// 只留配色名：深浅由上面的圆形按钮决定，说明文字在面板宽度里
			// 只会折成两行，压住下一格。
			ui.Text(p.Name).Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.SingleLine(true), s.TextColor(theme.TextPrimary))
		})

		ui.Show(active, func() {
			badge := ui.Box().Style(s.Position(s.Absolute), s.Top(11), s.Right(11), s.Width(18), s.Height(18), s.Radius(9), s.Background(theme.Accent), s.Align(s.Center), s.Justify(s.Center))
			badge.Children(func() {
				ui.Icon(iconCheck).Style(s.FontSize(10), s.TextColor(theme.AccentText))
			})
		})
	})
}
