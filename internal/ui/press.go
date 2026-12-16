package ui

// pressDimAlpha 是按下那一层压暗的浓度：控件内部盖一层黑 16%，
// 让「按下去了」和「只是悬停」在同一帧里分得开。
//
// 1.0 里这不再是插在 Children 最后的一个绝对定位遮罩元素，而是元素样式
// 的一个状态：style.Pressed(style.Background(theme.Black.Alpha(pressDimAlpha)))。
// 遮罩那套要自己算圆角、还要 PassThrough 让指针穿过去，样式层两样都省了。
const pressDimAlpha float32 = 0.16
