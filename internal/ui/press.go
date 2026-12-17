package ui

// pressDimAlpha 是按下那一层压暗的浓度：控件内部盖一层黑 16%，
// 让「按下去了」和「只是悬停」在同一帧里分得开。
//
// 1.0 里仍是一个绝对定位的覆盖子元素（PassThrough，不接指针、带控件圆角），
// 但不挂在同元素的 style.Pressed 上：按钮本身大多带 inkFade 颜色过渡，同元素
// 按下状态也会跟着那段过渡走，要几百毫秒才变暗。覆盖层只写 Background 常态 +
// style.GroupPressed 按下色，没有 Transition，父控件 .Group() 后按下同帧生效。
// 不透明按下底色的按钮则把覆盖层放在内容之前，垫在图标文字下面。
const pressDimAlpha float32 = 0.16
