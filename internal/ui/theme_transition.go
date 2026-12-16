package ui

import (
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// themeTargetID 是这一刻该生效的配色 ID：PaletteID 归一过旧 ID 之后的值。
//
// 找不到时按第一套算，和 applyTheme 同一个兜底——两处必须同一份判据，否则
// 外壳上的键和真正写进去的令牌会对不上，换配色时整棵树既不换也不更新。
func themeTargetID(id string) string {
	if t := theme.Find(id); t != nil {
		return t.ID
	}
	return theme.Palettes[0].ID
}

// applyTheme 按目标调色板写包级令牌。
//
// 1.0 里颜色令牌是构建期读的常量，改了包级变量不会让已经建好的视图重读。
// 所以换配色走的是「换代重建」：外壳那棵树的键里带着配色（见 projection.go
// 的 shellKey），换目标 → 键变 → 整棵树重来一遍，重来时这里把令牌写成新
// 配色。代价是换色是一次硬切，不再是 190ms 的交叉淡入——交叉淡入要求每帧
// 重写令牌并且每帧重建整棵树（列表滚动位置、焦点会在过渡里被清 60 次），
// 那条路在 1.0 的模型里买不起。
//
// SetTheme 用的是我们这套令牌，所以顺序是：先写令牌，再让 Shell 调 SetTheme。
func (a *App) applyTheme() {
	target := theme.Find(a.PaletteID)
	if target == nil {
		target = &theme.Palettes[0]
		a.PaletteID = target.ID
	}
	hc := ui.Untrack(ui.Current().Preferences).HighContrast
	theme.SetHighContrast(hc)
	if hc {
		if h := theme.FindHC(target.ID); h != nil {
			target = h
		}
	}
	theme.Show(target)
}
