package ui

import (
	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// systemDarkNow 读系统外观（深色还是浅色）。真窗口里问系统；测试里没有
// 真系统外观，退回窗口主题的明暗（1.0 起 c.Theme 会被我们锁成自己的配色，
// 这里只保证 Tester 下的行为稳定）。
func (a *App) systemDarkNow() bool {
	if a.Win != nil {
		return mygo.Theme.IsDark()
	}
	return ui.Untrack(ui.Current().Theme).Dark
}

// themeSwitchDur 是日夜 / 配色切换的时长。190ms 是项目动效里的中档，
// 再长整屏换色会拖，再短会显得硬切。
const themeSwitchDur = theme.MotionChrome

// resolveThemeTarget 算出这一刻该显示的目标调色板（含高对比的替换）以及
// 高对比开关，并按开关更新 theme 包的高对比标志。
func (a *App) resolveThemeTarget() (*theme.Palette, bool) {
	target := theme.Find(a.ensurePaletteSig().Peek())
	if target == nil {
		target = &theme.Palettes[0]
		a.setPaletteID(target.ID)
	}
	hc := ui.Untrack(ui.Current().Preferences).HighContrast
	theme.SetHighContrast(hc)
	if hc {
		if h := theme.FindHC(target.ID); h != nil {
			target = h
		}
	}
	return target, hc
}

// applyTheme 在首次建树（或外壳按辅助设置换代重来）时把配色直接写上：
// 首帧没有 from，直切；之后由 tickTheme 每帧核对目标、走 190ms 交叉淡入。
func (a *App) applyTheme() {
	target, hc := a.resolveThemeTarget()
	theme.Show(target)
	a.themeFrom = target
	a.themeTo = target
	a.themeTargetID = target.ID
	a.themeHC = hc
	a.themeActive = false
}

// tickTheme 是配色过渡的每帧推进，由 tickShell 调。
//
// 不重建树：颜色令牌是读 shown 信号的函数（见 internal/theme），Show 写的
// 每个中间调色板在同一帧换掉所有抓过令牌的样式，列表滚动位置与焦点不动。
// 内置控件和 s.Palette 令牌从窗口主题取色，所以同步 SetTheme 一份混合中的
// 主题（升级前 Shell 每帧重画、每帧 SetTheme 同一份，所以行为一致）。
//
// 换目标时 from 取当前显示（可能已经混合）的调色板：切换途中再换目标，颜色
// 从当前位置继续，不跳回上一套的起点。首帧和高对比变化直切（前者没有
// from，后者是辅助功能设置）。时长 / 曲线与升级前 root.AnimateTo(themeMixKey,
// 1, anim) 一致，且换色不产生位移：系统要求减少动效时也照做，不硬切。
func (a *App) tickTheme() {
	// 跟随系统时每帧按系统外观校正配色（系统切主题不用重启）；面板开着时的
	// 全屏清理也靠这个每帧必经的入口。
	a.syncThemeMode(a.systemDarkNow())
	target, hc := a.resolveThemeTarget()
	if a.themeTargetID == "" || a.themeHC != hc {
		theme.Show(target)
		a.themeFrom = target
		a.themeTo = target
		a.themeTargetID = target.ID
		a.themeHC = hc
		a.themeActive = false
		a.syncWindowTheme()
		return
	}
	if target.ID != a.themeTargetID {
		a.themeFrom = theme.CurrentPeek()
		a.themeTo = target
		a.themeTargetID = target.ID
		a.themeActive = true
		a.themeStart = a.frameNow
	}
	if !a.themeActive {
		return
	}
	anim := theme.EaseOut(themeSwitchDur)
	elapsed := a.frameNow.Sub(a.themeStart)
	var t float32
	if elapsed >= themeSwitchDur {
		t = 1
	} else {
		if elapsed < 0 {
			elapsed = 0
		}
		p := float32(elapsed) / float32(themeSwitchDur)
		if anim.Ease != nil {
			t = anim.Ease(p)
		} else {
			t = ui.EaseOut(p)
		}
	}
	if t >= 1 {
		theme.Show(target)
		a.themeActive = false
	} else {
		theme.Show(theme.Blend(a.themeFrom, target, t))
	}
	a.syncWindowTheme()
}

// syncWindowTheme 把 shown 的当前配色（可能是混合中间帧）交给窗口主题：
// s.Palette 令牌、滚动条和内置控件都从 ui.Theme 取色。
func (a *App) syncWindowTheme() {
	ui.Current().SetTheme(theme.Theme())
}
