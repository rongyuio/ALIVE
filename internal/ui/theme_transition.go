package ui

import (
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// themeSwitchDur 是日夜 / 配色切换的时长。190ms 是项目动效里的中档，
// 再长整屏换色会拖，再短会显得硬切。
const (
	themeSwitchDur = theme.MotionChrome
	themeMixKey    = "theme-mix"
)

// applyTheme 按目标调色板写包级令牌；换目标时在 themeSwitchDur 内混合。
//
// 进度是 App 上的一条动画（themeMix），换目标时从当前位置重新起跑。
// 1.0 的元素没有 AnimateTo 了：动画值自己就是状态，读它的地方跟它走。
// 混合色每帧写进包级令牌，重画由这条动画自己唤醒的那一帧带动。
//
// 首帧和高对比开关变化直切：前者没有 from，后者是辅助功能设置。
func (a *App) applyTheme() {
	c := ui.Current()
	target := theme.Find(a.PaletteID)
	if target == nil {
		target = &theme.Palettes[0]
		a.PaletteID = target.ID
	}
	hc := c.Preferences().HighContrast
	theme.SetHighContrast(hc)
	if hc {
		if h := theme.FindHC(target.ID); h != nil {
			target = h
		}
	}

	if a.themeTargetID == "" || a.themeHC != hc {
		theme.Show(target)
		a.themeFrom = target
		a.themeTargetID = target.ID
		a.themeHC = hc
		a.themeActive = false
		return
	}
	if target.ID != a.themeTargetID {
		a.themeFrom = theme.Current()
		a.themeTargetID = target.ID
		a.themeActive = true
	}
	if !a.themeActive {
		theme.Show(target)
		return
	}

	t := a.themeMix()
	if t >= 1 {
		theme.Show(target)
		a.themeActive = false
		return
	}
	theme.Show(theme.Blend(a.themeFrom, target, t))
}

// themeMix 是从 0 走到 1 的切换进度：换一次目标重起一次，全程 themeSwitchDur。
//
// 颜色交叉淡入不产生位移；reduced motion 下仍然做，不做硬切。
func (a *App) themeMix() float32 {
	if a.themeMixAnim == nil {
		anim := theme.EaseOut(themeSwitchDur)
		anim.NonMotion = true
		a.themeMixAnim = ui.NewAnimated(0, anim)
		return 0
	}
	// 换目标那一帧从 0 重跑；走到 1 之后停在 1，直到下一套配色进来。
	if a.themeActive && a.themeMixAnim.Peek() >= 1 {
		a.themeMixAnim.Jump(0)
	}
	a.themeMixAnim.Animate(1, theme.EaseOut(themeSwitchDur))
	return a.themeMixAnim.Get()
}
