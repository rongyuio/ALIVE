package ui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/images"
	"alive/internal/theme"
)

// Streamer 是首页一张卡片需要的数据。协议层接上之前先用假数据。
type Streamer struct {
	Platform string
	RoomID   string // 平台房间号；进入播放页 / 关注时使用
	Name     string
	Title    string
	Category string
	Viewers  int
	Live     bool
	Hue      float32 // 封面渐变的色相种子，让每张卡有各自的气质
	// 真封面和头像；为空或还没下载完时回落到渐变占位
	CoverURL  string
	AvatarURL string
	// BackdropURL 是主播设的房间背景图，播放页拿它铺黑边底（B 站的做法）。
	// 为空时回落到 CoverURL。
	BackdropURL string
}

// cardLineHeight 是 MyGo 文本的默认行高：字号 × 4/3。
//
// 13 → 17.33、12 → 16：两行加 3 的行距正好撑起 64.33 的信息条。
// 骨架按同一个数撑高，数据到达换屏时整行才不会矮一截。
func cardLineHeight(size float32) float32 { return size * 4 / 3 }

// cardMetaHeight 是信息条的固定高度：上下 padding + 两行文字 + 行距。
//
// 13 + 15 + 17.33 + 3 + 16 = 64.33。骨架和真卡都用这一条公式撑高，
// theme.CardMetaH（60）只是名义值，比真实高度矮 4.33——它撑不住两行字。
func cardMetaHeight() float32 {
	return 13 + 15 + cardLineHeight(theme.TextSM) + 3 + cardLineHeight(theme.TextXS)
}

// CardHeight 返回给定列宽下卡片的总高度。
//
// 封面严格 16:9，信息条高度由 cardMetaHeight 给出，和真实布局一致。
func CardHeight(w float32) float32 {
	return w*9/16 + cardMetaHeight()
}

// Card 构建一张主播卡片。
//
// 结构是封面（16:9，悬停放大 1.02）+
// 信息条（头像 32、昵称 13/600、标题 12）。
// hover 时表面亮一档、播放按钮与关注按钮淡入。
//
// 卡片本身没有任何进出场动画：切换平台 / 分区时它要么还在（旧一屏），
// 要么已经在新位置上（新一屏），中间没有「淡入」「上浮」这一档。
// 之前这里带 opacity 0→1 + translateY 10→0，量出来整屏下落 10 DIP、
// 行内最多错开 6.6 DIP，而封面还在加载——这就是「切换后画面一直在抖」。
func Card(s Streamer, w float32, followed bool, onOpen, onToggleFollow, onWatch func()) ui.Element {
	coverH := w * 9 / 16

	card := ui.Column().Style(style.Width(w), style.Radius(theme.RadiusMD))
	// inset 0 1px 0 rgba(255,255,255,.04)：顶部受光边，让平涂表面有厚度
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	card.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: theme.TopLight, Inset: true}))

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered()
	// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
	card.Style(style.Cursor(style.CursorPointer))
	// 卡片整块可点：无障碍树里要能读到是哪位主播。
	card.Label("直播间:" + s.Name)
	cardBg := theme.BgSecondary
	if hovered {
		// 悬停色 color-mix(bg-secondary 88%, bg-tertiary)
		cardBg = theme.BgSecondary.Mix(theme.BgTertiary, 0.12)
	}
	// 悬停底色和昵称着色同一族动效：底色瞬间跳、文字在弹是两种反馈。
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	card.Style(style.Background(card.AnimateColor("card-bg", cardBg, theme.HoverInk())))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if onOpen != nil && card.Clicked() {
		onOpen()
	}
	card.ContextMenu(func(m *ui.Menu) {
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if onWatch != nil && m.Item("悲鸣观测").Chosen() {
			onWatch()
		}
	})

	card.Children(func() {
		// ---------------------------------------------------------- 封面区
		// 封面只把上两个角切圆：底部负 inset 让封面延伸到信息条底下，
		// 信息条用同色不透明底封住，等价于 overflow: hidden。
		cover := ui.Box().Style(style.Width(w), style.Height(coverH))
		// TODO(mygo 1.0): ClipInset is an attribute now: s.ClipInset(s.Inset{Top, Right, Bottom, Left})
		cover.ClipInset(0, 0, -theme.RadiusMD, 0, theme.RadiusMD)
		cover.Children(func() {
			// 封面本体单独包一层：悬停时把封面从 1 放大到 1.02
			//（320ms ease-out），缩放只作用于画面，不带动角标。
			art := ui.Box().Style(style.Width(w), style.Height(coverH))
			target := float32(1)
			if hovered {
				target = 1.02
			}
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			scale := art.AnimateTo("cover", target, theme.Reveal())
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			art.Style(style.Scale(scale, scale))
			art.Children(func() {
				// 真封面优先；还没下载完就先用静止的占位撑住版式，加载完成后
				// 图片缓存会触发一次 Update，下一帧从这里换成真图。
				//
				// 换的那一下没有动画：同一块 16:9 的几何，只把像素从占位色
				// 换成图。这里曾经套过一层 Transition（Enter 缩放 0.985），
				// 但占位和图片共用同一个元素身份，Enter 根本不会播——留着
				// 只会在以后某次结构改动里突然开始播，所以直接去掉。
				if src := images.Image(s.CoverURL, w); src != nil {
					ui.Image(src).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				} else {
					coverArt(w, coverH)
				}
			})

			// 封面上没有压暗遮罩，LIVE 角标直接落在画面上。

			// 观看人数胶囊：右上角，高 22，圆角胶囊
			ui.Row().Style(style.Position(style.Absolute), style.Top(10), style.Right(10), style.Height(22), style.Padding(0, 9, 0, 9), style.Radius(theme.RadiusFull), style.Background(theme.OverlayInk), style.Align(style.Center), style.Justify(style.Center)).
				Children(func() {
					ui.Text(viewerText(s.Viewers)).
						Style(style.FontSize(theme.Text2XS), style.FontWeight(600), style.TextColor(theme.White94), style.FontFeatures("tnum"))
				})

			// 卡片不显示直播 / 未开播状态：首页拉的直播间天然是在播的

			// 关注按钮：左上角。悬停淡入，已关注时一直显示。
			//
			// **常驻构建，不随 hover 增删。** 只在 hover 时才建的按钮在无障碍树里
			// 根本不存在——读屏用户永远找不到「关注」这一项；而且指针扫过左上角
			// 的那一瞬间元素树变了，按下与抬起可能落在两个不同节点上，那一下点击
			// 就丢了。MyGo 的写法是常驻 + `Opacity(0)` + `IgnoreInput(!可见)`：
			// 透明时不接指针、不进 Tab，但读屏仍能找到（docs/ui/input.md 那一节
			// 点名的就是这个场景）。
			{
				shown := hovered || followed
				follow := ui.Box().Style(style.Position(style.Absolute), style.Left(8), style.Top(8), style.Width(32), style.Height(32), style.Radius(16), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
				if followed {
					follow.Label("取消关注:" + s.Name)
				} else {
					follow.Label("关注:" + s.Name)
				}
				follow.IgnoreInput(!shown)
				op := float32(1)
				if !shown {
					op = 0
				}
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				follow.Style(ui.LiveOpacity(follow.AnimateTo("card-follow-op", op, theme.Micro())))
				// 关注键压在封面上：常态 rgba(8,9,11,.72)，悬停再深一档。
				// 底色和其余控件同一族动效，不瞬间跳。
				if followed {
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					follow.Style(style.Background(theme.Accent)).Style(style.BorderWidth(1), style.BorderColor(style.Transparent))
				} else {
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					follow.Style(style.Background(hoverSurface(follow, "card-follow-bg",
						follow.Hovered(), theme.OverlayInkStrong))).Style(style.BorderWidth(1), style.BorderColor(theme.White12))
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if follow.Clicked() && onToggleFollow != nil {
					onToggleFollow()
				}
				follow.Children(func() {
					// 未关注是空心星（白 90%），已关注是实心星（accent 底上的深色）
					if followed {
						ui.Icon(iconStarFilled).Style(style.FontSize(15), style.TextColor(theme.AccentText))
						return
					}
					ui.Icon(iconStar).Style(style.FontSize(15), style.TextColor(theme.White90))
				})
			}

			// 播放提示：圆心 46，深色遮罩 + 白三角，hover 淡入。
			//
			// 这里曾经是 accent 圆底。首页一屏十几张封面，鼠标扫过去每张都亮一次
			// 青柠，强调色就不叫强调色了——封面本来就是彩色的，这个圆只需要
			// 让"点它会播"这件事看得见，不需要品牌色。
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if hovered {
				// TODO(mygo 1.0): .Top(coverH/2 - 23) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Position(style.Absolute), style.Left(w/2-23), style.Top(coverH/2-23), style.Width(46), style.Height(46), style.Radius(23), style.Background(theme.OverlayInk), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text("▶").Style(style.FontSize(15), style.TextColor(theme.White94))
				})
			}
		})

		// ---------------------------------------------------------- 信息条
		// 同色底 + 圆角：既封住封面底部的那点溢出，又保住卡片底部的两个圆角。
		ui.Row().Style(style.Padding(13, 12, 15, 12), style.Gap(10), style.Background(cardBg), style.Radius(theme.RadiusMD)).Children(func() {
			avatar(s)

			texts := ui.Column().Style(style.Grow(1), style.Gap(3))
			// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
			texts.Style(style.Overflow(s.Clip))
			texts.Children(func() {
				name := ui.Text(s.Name).Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.SingleLine(true), style.TextColor(theme.TextPrimary))
				if hovered {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					name.Style(style.TextColor(theme.AccentInk))
				}
				ui.Text(s.Title).Style(style.FontSize(theme.TextXS), style.SingleLine(true), style.TextColor(theme.TextTertiary))
			})

			// 分类胶囊已去掉：卡片本来就列在该分区下，再标一次是重复信息，
			// 还会挤掉标题的可用宽度。
		})
	})
	return card
}

// coverArt 是封面还没到时的占位：**什么都不画**，只把版式撑住。
//
// 这里先后有过两版"安静的场"：转动的圆环，然后一块平涂底色（先是跟着配色
// 走的 BgTertiary，后来是不跟配色的 MediaPlaceholder）。两版都错在同一件事
// ——它们在封面到达的那一帧被照片整个替换掉。
//
// 那个替换就是用户报的「切换分区画面闪烁」。录屏逐帧量过：整屏亮度
// 143.6 → 202.1 → 166.5，中间只有一帧。33ms 内先亮一下再暗回去，方向
// 掉头了——闪的成因是「掉头」，不是「差多少」。
//
// 斗鱼和 B站 这块区域从头到尾都是透明的（实测 card / item / cover-wrap /
// cover 四层容器的 background-color 全是 rgba(0,0,0,0)），图没到就露出页面
// 底色，图到了直接出现：只有两种状态，没有第三种颜色，也就没得闪。
// 这里对齐它们——不画色，只留盒子。
func coverArt(w, h float32) {
	ui.Box().Style(style.Width(w), style.Height(h))
}

// avatar 画圆形头像：先用真头像，没有就退回底色 + 名字首字。
func avatar(s Streamer) {
	avatarCircle(s, 32)
}

// avatarCircle 是任意直径的头像（卡片 32、搜索结果 34、关注面板 40）。
func avatarCircle(s Streamer, size float32) {
	if src := images.Avatar(s.AvatarURL); src != nil {
		ui.Image(src).Fit(ui.Cover).Style(style.Width(size), style.Height(size), style.Radius(size/2))
		return
	}
	ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Text(avatarInitials(s.Name)).Style(style.SingleLine(true), style.FontSize(max(8, 6+size*.16)), style.FontWeight(500))
	})
}

// avatarInitials 取前两个词的首字母，英文大写；与当前头像占位一致。
func avatarInitials(name string) string {
	var b strings.Builder
	for i, word := range strings.Fields(name) {
		if i == 2 {
			break
		}
		for _, r := range word {
			b.WriteRune(unicode.ToUpper(r))
			break
		}
	}
	return b.String()
}

// initial 取名字的第一个字符（中文取一个字，英文取首字母大写）。
func initial(name string) string {
	for _, r := range name {
		return strings.ToUpper(string(r))
	}
	return "?"
}

// viewerText 把人气格式化成 1.6万 / 982 这种写法。
func viewerText(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/10000)
	}
	return fmt.Sprint(n)
}
