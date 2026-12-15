package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 悬停底色的唯一写法，1.0 版。
//
// 同一枚控件上，底色和文字色必须是同一族动效：底色瞬间跳、文字在弹，读起来
// 是两种反馈，用户分不清哪一下代表"选中了"。1.0 里指针状态不再是要轮询的
// 东西：`s.Hover(…)` 这一层由样式引擎在指针进出时自己开关，跟着 ui.Animate
// 给的颜色过渡一起走。所以这里只回答一个问题——「常态什么色、经过什么色」。
//
// 四个取用函数覆盖全部情形：
//
//	hoverFill       常态透明，指针经过时铺一层底（图标按钮、行）
//	hoverFillOn     同上，但只在条件成立时铺（选中项不叠悬停底，见下）
//	hoverFillRest   常态有色，指针经过时换成另一色（有底色的胶囊、按钮）
//	hoverFillRestOn 上一条 + 条件
//
// **底色是赋值不是叠加。** 同一层里后写的 s.Background 覆盖先写的，所以
// 「先 Background(常态色)，再 Background(悬停色)」会把常态色整块抹掉——指针
// 不在上面时按钮没有底。这一条曾经在 9 处同时犯（重试键、退出直播间、键盘
// 选中的搜索结果、订阅、同步面板主按钮、岛上的 X…），其中几处让关键按钮在
// 静止态完全不可读。有常态底色的控件一律用后两个函数，把常态色当场传进来。
//
// 透明那一端明写 s.Transparent 而不是"不设置"：颜色过渡需要两端都有值才能
// 插值，缺席的那一端按透明算。
func hoverFill(on s.Color) s.Attr {
	return hoverFillRest(s.Transparent, on)
}

// hoverFillOn 是「只在条件成立时铺」的版本：选中项的底由滑块画，这里不铺。
//
// 不能只是不写 s.Hover。选中期间不喂它，它就停在最后一次悬停的颜色上：一旦
// 这格重新可悬停、指针又不在上面，它从那旧值往透明淡出——滑块已经走了，
// 原地留下一块灰，250ms 才散。所以条件为假时整层悬停样式不挂。
func hoverFillOn(enabled bool, on s.Color) s.Attr {
	return hoverFillRestOn(enabled, s.Transparent, on)
}

// hoverFillRest 是带常态色的版本：指针不在时 rest，经过时 on。
func hoverFillRest(rest, on s.Color) s.Attr {
	return hoverFillRestOn(true, rest, on)
}

// hoverFillRestOn 是上面几条的唯一实现。
//
// enabled 为假时始终取 rest：选中项不叠 hover 底（否则会盖住它自己的滑块／
// 选中色），这是「结果列表里键盘 ↑↓ 选中的那一条」用的形态。
func hoverFillRestOn(enabled bool, rest, on s.Color) s.Attr {
	if !enabled {
		return s.Background(rest)
	}
	return s.Of(s.Background(rest), s.Hover(s.Background(on)), inkFade())
}

// hoverInk 是"指针经过时字色变一下"的统一写法。
//
// 和 hoverFill 同一族动效：同一枚控件上底色与文字必须同步，否则一半在弹、
// 一半在跳。rest 是常态色，on 是悬停色。
func hoverInk(rest, on s.Color) s.Attr {
	return s.Of(s.TextColor(rest), s.Hover(s.TextColor(on)), inkFade())
}

// hoverBorderInk 是「常态颜色不变，指针经过换色」的一层：底色和文字都
// 由调用方先给，这一层只补悬停那一档。
func hoverBorderInk(on s.Color) s.Attr {
	return s.Of(s.Hover(s.TextColor(on)), inkFade())
}

// hoverBorder 是边框的悬停色，用法同 hoverInk。
func hoverBorder(rest, on s.Color) s.Attr {
	return s.Of(s.BorderColor(rest), s.Hover(s.BorderColor(on)), inkFade())
}

// inkFade 是颜色过渡本身。1.0 把它挂在元素样式上一次性交给引擎，
// 不再是每帧给 el.AnimateColor 喂目标值。
func inkFade() s.Attr {
	return ui.Animate(&ui.Transition{Animation: theme.HoverInk(), Colors: true})
}
