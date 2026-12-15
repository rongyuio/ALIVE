package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 悬停底色的唯一写法。
//
// 同一枚控件上，底色和文字色必须是同一族动效：底色瞬间跳、文字在弹，读起来
// 是两种反馈，用户分不清哪一下代表"选中了"。以前每个控件各写一遍
// `if hovered { el.Background(x) }`，于是同一屏里有的弹、有的跳。
//
// 四个取用函数覆盖全部情形：
//
//	hoverSurface      常态透明，指针经过时铺一层底（图标按钮、行）
//	hoverSurfaceOn    同上，但只在满足条件时铺（选中项不叠悬停底，见下）
//	hoverSurfaceRest  常态有色，指针经过时换成另一色（有底色的胶囊、按钮）
//	hoverSurfaceRestOn 上一条 + 条件
//
// **底色是赋值不是叠加。** `Element.Background` 在 MyGo 里就是 `e.bg = c`，
// 最后一次生效。所以「先 Background(常态色)，再 Background(hoverSurface(...))」
// 会把常态色整块抹成透明——指针不在上面时按钮没有底。
// 这一条曾经在 9 处同时犯（重试键、退出直播间、键盘选中的搜索结果、订阅、
// 同步面板主按钮、岛上的 X…），其中几处让关键按钮在静止态完全不可读。
// 有常态底色的控件一律用后两个函数，把常态色当场传进来。
//
// 透明那一端用 ui.Transparent 而不是"不设置"：AnimateColor 需要两端都有值
// 才能插值，缺席的那一端按透明算。
func hoverSurface(el ui.Element, key string, hovered bool, on s.Color) s.Color {
	return hoverSurfaceRestOn(el, key, hovered, true, s.Transparent, on)
}

// hoverSurfaceOn 是「只在条件成立时铺」的版本：选中项的底由滑块画，这里不铺，
// 而且**这一帧就透明**。
//
// 不能只是少调一次 AnimateColor。色值的状态是每枚控件每把 key 各存一份的
// （mygo/ui/motion.go 的 colorMotion），不喂它，它就停在最后一次悬停的颜色上：
//   - 选中期间不画没事，可一旦这格重新可悬停、指针又不在上面，它就从那个旧值
//     往透明淡出——滑块已经走了，原地留下一块灰，250ms 才散；
//   - 反过来，点中目标的那一帧如果按「上一帧的选中位」铺了底，这块底又要淡出，
//     而滑块正往同一格滑过来。两层颜色同时在场，相邻的时候叠成一团——这就是
//     「点中的目标和当前所处的各有一层」的来源。
//
// 所以状态照喂（目标透明，淡出照跑），画出来的却是常量透明：一帧都不画。
// 代价是那 250ms 里多跑几帧，而滑块本来也在跑。
func hoverSurfaceOn(el ui.Element, key string, hovered, enabled bool, on s.Color) s.Color {
	if !enabled {
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		el.AnimateColor(key, s.Transparent, theme.HoverInk())
		return s.Transparent
	}
	return hoverSurfaceRest(el, key, hovered, s.Transparent, on)
}

// hoverSurfaceRest 是带常态色的版本：指针不在时 rest，经过时 on。
func hoverSurfaceRest(el ui.Element, key string, hovered bool, rest, on s.Color) s.Color {
	return hoverSurfaceRestOn(el, key, hovered, true, rest, on)
}

// hoverSurfaceRestOn 是上面几条的唯一实现。
//
// enabled 为假时始终取 rest：选中项不叠 hover 底（否则会盖住它自己的滑块／
// 选中色），这是「结果列表里键盘 ↑↓ 选中的那一条」用的形态。
func hoverSurfaceRestOn(el ui.Element, key string, hovered, enabled bool, rest, on s.Color) s.Color {
	c := rest
	if hovered && enabled {
		c = on
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return el.AnimateColor(key, c, theme.HoverInk())
}

// hoverInk 是"指针经过时字色变一下"的统一写法。
//
// 和 hoverSurface 同一族动效：同一枚控件上底色与字色必须同步，否则一半在弹、
// 一半在跳。rest 是常态色，on 是悬停色。
func hoverInk(el ui.Element, key string, hovered bool, rest, on s.Color) s.Color {
	c := rest
	if hovered {
		c = on
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	return el.AnimateColor(key, c, theme.HoverInk())
}
