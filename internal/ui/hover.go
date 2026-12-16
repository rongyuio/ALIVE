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
//	hoverFillWhenNot 上一条 + 活条件（条件读信号，变了当场挂上或摘掉）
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

// hoverFillWhenNot 是 hoverFillOn 的活条件版：selected() 读信号，选中项一变
// 整层悬停样式当场挂上或摘掉。
//
// 为什么这一档不带颜色过渡：这些控件的选中态由滑块画，而滑块要跑满一根弹簧。
// 点中的那一帧滑块还停在上一格、选中态却已经交出去了；这块 hover 底如果从
// 旧值往透明淡出，接下来二百多毫秒它就压在正滑过来的滑块上——屏幕上看起来
// 是两个选中项。底色整块来、整块去，字色那一层（pickInk）照旧走过渡，读起来
// 是「这一格亮了」，不是两套反馈。
func hoverFillWhenNot(selected func() bool, on s.Color) s.Attr {
	return s.Of(s.Background(s.Transparent),
		s.When(func() bool { return !selected() }, s.Hover(s.Background(on))))
}

// pickInk 是「这一格是不是选中项」的墨色：选中压过悬停，其余常态次级、指针
// 经过提亮一档。
//
// 读信号而不是建视图那一刻的布尔：1.0 的视图只建一次，写成布尔的话点中的
// 那一格字色永远停在旧的那一档，而滑块已经滑过来了。
func pickInk(selected func() bool, rest, on, picked s.Color) s.Attr {
	return s.Dynamic(func() s.Attr {
		if selected() {
			return hoverInk(picked, picked)
		}
		return hoverInk(rest, on)
	})
}

// pickWeight 是选中项的加粗。宽度按 600 量（见 labelWeight），所以字重变了
// 不会把格子撑开。
func pickWeight(selected func() bool) s.Attr {
	return s.FontWeight(func() s.Weight {
		if selected() {
			return 600
		}
		return 500
	})
}

// hoverInk 是"指针经过时字色变一下"的统一写法。
//
// 和 hoverFill 同一族动效：同一枚控件上底色与文字必须同步，否则一半在弹、
// 一半在跳。rest 是常态色，on 是悬停色。
func hoverInk(rest, on s.Color) s.Attr {
	return s.Of(s.TextColor(rest), s.Hover(s.TextColor(on)), inkFade())
}

// hoverBorder 是边框色的悬停写法：常态 rest，指针经过 on。
//
// 和 hoverInk 是一族，只是落在边框上。1.0 之前两者是同一类返回
// ui.Color 的取色函数，迁移时把边框那几处错接到了 hoverInk——它现在只设
// 字色，边框色整条丢失（订阅按钮、岛上的 X 与关注、取消订阅、播放页收起）。
func hoverBorder(rest, on s.Color) s.Attr {
	return s.Of(s.BorderColor(rest), s.Hover(s.BorderColor(on)), inkFade())
}

// inkFade 是颜色过渡本身。1.0 把它挂在元素样式上一次性交给引擎，
// 不再是每帧给 el.AnimateColor 喂目标值。
func inkFade() s.Attr {
	return ui.Animate(&ui.Transition{Animation: theme.HoverInk(), Colors: true})
}
