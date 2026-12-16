package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 弹幕控件的电视图标：和控制条其它图标同一个 24px。
// 开 / 关 / 设置 / 屏蔽四种状态共用同一台挖了右下角的电视，徽标叠在同一张
// 24 网格上，所以四者视觉重量一致。
//
// 24 和平常一样：机身在 24 网格里画成 18×18（描边 2），墨迹正好 20×20，
// 和 lucide 那几颗的墨迹同高；徽标收在机身墨迹里面，不会把整颗撑高。
const danmuTVSize = playerIconSize

// danmuTVIcon 把电视机身和右下角徽标叠在一起。徽标为 nil 时只画机身。
//
// 两张 SVG 必须同尺寸、同原点：机身在右下角用 mask 挖了一个圆口，徽标
// 正好压在这个口子上，读起来才是「徽标盖在电视机上」而不是两个并排的图形。
// 徽标单独取色，开启态的勾才能是主题色。
func danmuTVIcon(badge func() *ui.SVG, badgeColor func() s.Color) ui.Element {
	box := ui.Box().Style(s.Width(danmuTVSize), s.Height(danmuTVSize))
	box.Children(func() {
		// 机身和徽标都跟着按钮的 hover 提亮：指针在按钮上时它们也在
		// hover 链里，s.Hover 一样生效，不必自己记指针。
		ui.Icon(iconDanmuTV).Style(s.Width(danmuTVSize), s.Height(danmuTVSize),
			s.TextColor(playerIcon), s.Hover(s.TextColor(playerIconOn)), inkFade())
		ui.Show(func() bool { return badge() != nil }, func() {
			ui.Icon(badge).Style(s.Width(danmuTVSize), s.Height(danmuTVSize),
				s.TextColor(badgeColor), s.Hover(s.TextColor(playerIconOn)),
				s.Position(s.Absolute), s.Top(0), s.Left(0), inkFade())
		})
	})
	return box
}

// danmuToggleButton 是控制台里的弹幕开关。
//
// 整颗图标不再随开关染色：电视保持常态色，状态只由右下角的勾 / 禁止符
// 表达，勾固定用主题色；hover 时电视和禁止符提亮到纯白。
func (a *App) danmuToggleButton() {
	on := a.pl().danmuOn
	btn := ui.Box().Style(s.Width(30), s.Height(30), s.Radius(15), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
		Label(func() string {
			if on.Get() {
				return "关闭弹幕"
			}
			return "开启弹幕"
		})
	btn.Style(s.Pressed(s.Background(theme.Black.Alpha(pressDimAlpha))))
	btn.OnClick(func() {
		a.setDanmuOn(!a.DanmuOn)
	})
	btn.Children(func() {
		danmuTVIcon(func() *ui.SVG {
			if on.Get() {
				return iconDanmuBadgeCheck
			}
			return iconDanmuBadgeOff
		}, func() s.Color {
			if on.Get() {
				return colorNow(theme.Accent)
			}
			return playerIcon
		})
	})
}

// setDanmuOn 是弹幕开关的唯一写入口：字段给不建视图的路径读（落盘、
// 裁切、播放页收尾），信号给界面跟。
func (a *App) setDanmuOn(on bool) {
	a.DanmuOn = on
	if a.pstate.danmuOn != nil {
		a.pstate.danmuOn.Set(on)
	}
	a.markDirty()
}
