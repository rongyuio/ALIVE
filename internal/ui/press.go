package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 按下反馈。
//
// 全应用以前只有 hover 变色，按下时零反应：按下去和没按下去长得一样，只有
// 松开之后才有结果。Apple 那条「按下即响应」说的就是这件事——延迟一出现，
// 直接感就掉一档。
//
// 做法只有一层压暗，没有动画：按下是二值的，它要的是"立刻"。给它一段
// 过渡反而会让快速连点看起来像卡顿。松开时遮罩直接消失，和 CSS 的
// :active 同一条语义。
//
// 不用 Scale：MyGo 的缩放会让文字重新栅格化，40 高的按钮在 0.97 下按一下
// 会整块抖一次。亮度只动颜色，不碰排版。
const pressDimAlpha float32 = 0.16

// pressDim 在控件内部盖一层按下遮罩，调用点必须写在 Children 的最后。
//
// 遮罩 PassThrough：它只是装饰，压在按钮上不能把点击吃掉——否则按下去
// 的那一下反而落不到按钮上。
//
// radius 传控件自己的圆角，遮罩才不会在四角露出直边。
func pressDim(down bool, radius float32) {
	if !down {
		return
	}
	// TODO(mygo 1.0): .Background(theme.Black.Alpha(pressDimAlpha)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Radius(radius), s.Background(theme.Black.Alpha(pressDimAlpha))).PassThrough(true)
}
