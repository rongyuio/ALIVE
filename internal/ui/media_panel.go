package ui

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// mediaPanel 给浮在画面上的面板上底。
//
// 弹幕设置、关键词面板、清晰度下拉都浮在视频上，是这个应用里第二类
// "下面真有内容"的地方。能玻璃就玻璃，系统要求减少透明时退回实色。
//
// 为什么不用整块 MediaPanel（0.88）当 tint：那个不透明度会把模糊全遮掉，
// 玻璃就只是贵一点的实色。这里用 0.72，字靠模糊后的背景仍然压得住。
func mediaPanel(el ui.Element) ui.Element {
	c := ui.Current()
	// 读一次：玻璃还是实色是当下那档设置，设置变了外壳整棵树会重建。
	if ui.Untrack(c.Preferences).ReduceTransparency {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return el.Style(s.Background(theme.MediaPanel))
	}
	return el.Material(glass.Glass{Style: glass.Regular, Tint: theme.MediaPanelTint})
}
