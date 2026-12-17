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
func danmuTVIcon(badge func() *ui.SVG, active func() bool) ui.Element {
	box := ui.Box().Style(s.Width(danmuTVSize), s.Height(danmuTVSize))
	box.Children(func() {
		// 机身和徽标都继承按钮的 TextColor / Hover：指针在热区任何位置
		// 都提亮。徽标在开启态是主题色，压过悬停。
		ui.Icon(iconDanmuTV).Style(s.Width(danmuTVSize), s.Height(danmuTVSize))
		ui.Show(func() bool { return badge() != nil }, func() {
			ui.Icon(badge).Style(s.Width(danmuTVSize), s.Height(danmuTVSize),
				s.Position(s.Absolute), s.Top(0), s.Left(0),
				s.Dynamic(func() s.Attr {
					if active() {
						return s.TextColor(colorNow(theme.Accent))
					}
					return s.Attr{}
				}))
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
	btn.Group()
	btn.Style(s.Of(s.TextColor(playerIcon), s.Hover(s.TextColor(playerIconOn)), inkFade()))
	btn.OnClick(func() {
		a.setDanmuOn(!a.getDanmuOn())
	})
	btn.Children(func() {
		danmuTVIcon(func() *ui.SVG {
			if on.Get() {
				return iconDanmuBadgeCheck
			}
			return iconDanmuBadgeOff
		}, on.Get)
		// 压暗盖在内容上：同元素挂状态会被 inkFade 的颜色过渡拖慢，覆盖层
		// 走 GroupPressed，按下那一帧就到位。
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Radius(15), s.Background(s.Transparent),
			s.GroupPressed(s.Background(theme.Black.Alpha(pressDimAlpha)))).PassThrough(true)
	})
}

// setDanmuOn 是弹幕开关的唯一写入口：状态就是 pl().danmuOn 这一枚信号。
func (a *App) setDanmuOn(on bool) {
	sig := a.pl().danmuOn
	if sig.Peek() != on {
		sig.Set(on)
	}
	a.markDirty()
}
