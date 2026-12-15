package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/images"
	"alive/internal/live"
	"alive/internal/theme"
)

const (
	// authPanelW 按二维码定：168 的码 + 左右各 14 的 padding 再多一点余量。
	// 之前写 240，比内容宽出一截，二维码摆进去右边空一大块。
	authPanelW = 212
	// authQRSize 是二维码白底的边长。图本身留出内边距，扫码识别需要
	// 四周有一圈静区，贴边画会扫不出来。
	authQRSize = 168
)

// authFor 返回某个平台的登录入口（扫码），没有则 nil。
//
// 与 currentAuth 的区别只在于平台由调用方给：切平台时要预取的是
// 「所有平台」的头像，而不只是当前这个。
//
// 抽成变量是为了能在测试里验登录界面：真实实现会去问平台、发网络请求，
// 而「点登录之后屏幕上出现什么」是纯界面的事，不该依赖网络。测试注入一个
// 假的 Authenticator，界面那条路一行都不用改。
var authFor = func(platform string) live.Authenticator {
	auth, _ := live.AuthFor(live.Platform(platform))
	return auth
}

// syncAuthAvatars 把各平台已登录账号的头像提前备进图片缓存。
//
// 顶栏头像只画当前平台那一个，切平台就换人。换过去的那一帧，新平台的
// 头像通常还没进 L1，只能先画灰色人形占位，等下载和解码回来再跳成真
// 头像——这就是「切平台闪一下」里剩下的那部分（封面和主播头像都已预取）。
// 一共四个平台、各一张，全备好，切谁都是瞬时的。
//
// 每帧调用只是查表：只有头像地址变了（刚登录、换号）才真的发请求。
func (a *App) syncAuthAvatars() {
	if a.Win == nil {
		return // 视图测试不发真实请求
	}
	for _, id := range a.PlatformOrder {
		auth := authFor(id)
		if auth == nil {
			continue
		}
		url := auth.Auth().Avatar
		if url == "" || a.authAvatarPrefetched[id] == url {
			continue
		}
		a.authAvatarPrefetched[id] = url
		images.Preload(url)
	}
}

// closeAuthPanel 收起账号入口。
//
// 入口从顶栏消失的页面（「全部关注」「订阅」）也要调一次——只把按钮不画，
// 状态还留在 AuthOpen，等回到有账号入口的页面时浮层会自己弹回来。
func (a *App) closeAuthPanel() {
	a.AuthOpen = false
}

// authButton 是顶栏右上角的登录入口。
//
// 账号是**按平台**的：当前 tab 是 B 站就显示 B 站的号，切到斗鱼换成斗鱼的。
// 播放页跟着正在看的主播走（viewPlatform），不是进房之前停留的那个 tab。
// 没有登录能力的平台（抖音）整块不出现，而不是摆一个点了没用的图标。
func (a *App) authButton() {
	auth := a.currentAuth()
	if auth == nil {
		return
	}
	st := auth.Auth()
	key := string(st.Platform)

	size := chromeH
	dia := size - 12

	btn := ui.Box().Style(s.Width(size), s.Height(size), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
	if st.LoggedIn {
		btn.Label("账号")
	} else {
		btn.Label("登录")
	}

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := btn.Hovered()
	switch {
	case a.AuthOpen:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(s.Background(theme.FillSecondary))
	case hovered:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(s.Background(theme.FillTertiary))
	}

	// TODO(mygo 1.0): this handler changes a.AuthOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	btn.OnClick(func() {
		a.AuthOpen = !a.AuthOpen
		// 第一次打开就顺手要一张码：进去还要再点一下才出码太啰嗦。
		if a.AuthOpen && !st.LoggedIn && len(st.QR) == 0 && st.Err == "" {
			auth.BeginLogin()
		}
	})
	btn.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.LoggedIn && st.Avatar != "" {
			if src := images.Avatar(st.Avatar); src != nil {
				ui.Image(src).Fit(ui.Cover).Style(s.Width(dia), s.Height(dia), s.Radius(dia/2))
				return
			}
		}
		// 未登录，或者头像还在路上：画占位人像。
		ui.Box().Style(s.Width(dia), s.Height(dia), s.Radius(dia/2), s.Background(theme.FillTertiary), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			col := theme.TextSecondary
			if a.AuthOpen || hovered {
				col = theme.TextPrimary
			}
			ui.Icon(iconUser).Style(s.FontSize(dia*0.6), s.TextColor(col))
		})
	})

	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.AuthOpen in a *ui.Signal and pass it
	ui.PopoverBase(btn, &a.AuthOpen, func(panel ui.Element) {
		// 用 MinWidth 而不是 Width：内容（二维码 / 长一点的错误文案）
		// 比这个宽时要能自己撑开，写死宽度会把二维码右侧裁掉。
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		panel.Style(s.MinWidth(authPanelW)).Style(s.Padding(14)).Style(s.Radius(theme.RadiusXL)).Style(s.Background(theme.BgElevated)).Style(s.BorderWidth(1), s.BorderColor(theme.Border)).
			Label("登录浮层").
			// --shadow-lg: 0 38px 72px -30px rgba(0,0,0,.Style(s.Shadow(s.BoxShadow{X: 0, Y: 38, Blur: 72, Spread: -30, Color: theme.ShadowModal})).Style(s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: 0, Color: theme.ShadowContact})).Style(s.Margin(10, 0, 0, 0)).
			AttachTo(btn, s.AnchorBottomRight, s.AnchorTopRight)
		if st.LoggedIn {
			a.authAccountPanel(auth, st)
			return
		}
		a.authScanPanel(auth, st, key)
	})
}

// authScanPanel 是未登录时的扫码面板。
func (a *App) authScanPanel(auth live.Authenticator, st live.AuthState, key string) {
	// 二维码是 PNG，解一次缓存起来；每帧重解码是白烧 CPU。
	// 解码要在主线程做（会建纹理），所以放在这里而不是后台。
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.QRSeq != a.authQRSeq[key] {
		a.authQRSeq[key] = st.QRSeq
		a.authQR[key] = nil
		if len(st.QR) > 0 {
			if bmp, err := ui.DecodeBitmap(st.QR); err == nil {
				a.authQR[key] = bmp
			}
		}
	}
	qr := a.authQR[key]

	// 列要显式居中：默认是左对齐，二维码 168 摆进 212 宽的面板里会全挤到
	// 左边，右边空一大块，标题和文案也跟着贴左。
	ui.Column().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text("登录 "+platformLabel(key)).Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(theme.TextPrimary), s.TextAlign(s.Center), s.MaxLines(1))

		ui.Box().Style(s.Width(authQRSize), s.Height(authQRSize), s.Radius(theme.RadiusMD), s.Background(theme.White), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if qr != nil {
				ui.Image(qr).Fit(ui.Contain).Style(s.Width(authQRSize-20), s.Height(authQRSize-20))
				return
			}
			ui.Icon(iconQRCode).Style(s.FontSize(30), s.TextColor(theme.AuthQrIconInk))
		})

		// 状态文案最多两行：错误信息带接口原文，一行放不下，
		// 但也不能任它把面板撑得老高。
		switch {
		case st.Err != "":
			ui.Text(st.Err).Style(s.FontSize(theme.TextXS), s.TextColor(theme.DangerInk), s.TextAlign(s.Center), s.MaxLines(2))
			a.authRetry(auth)
		case st.Status != "":
			ui.Text(st.Status).Style(s.FontSize(theme.TextXS), s.TextColor(theme.TextTertiary), s.TextAlign(s.Center), s.MaxLines(2))
		default:
			ui.Text("正在获取二维码…").Style(s.FontSize(theme.TextXS), s.TextColor(theme.TextTertiary), s.TextAlign(s.Center))
		}
	})
}

// authAccountPanel 是已登录时的账号面板。
func (a *App) authAccountPanel(auth live.Authenticator, st live.AuthState) {
	ui.Column().Style(s.Gap(12)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			if src := images.Avatar(st.Avatar); src != nil {
				ui.Image(src).Fit(ui.Cover).Style(s.Width(36), s.Height(36), s.Radius(18))
			} else {
				ui.Box().Style(s.Width(36), s.Height(36), s.Radius(18), s.Background(theme.FillTertiary), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(iconUser).Style(s.FontSize(20), s.TextColor(theme.TextSecondary))
				})
			}
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(st.Name).Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(theme.TextPrimary), s.SingleLine(true))
				ui.Text(platformLabel(string(st.Platform))+" 账号").
					Style(s.FontSize(theme.Text2XS), s.TextColor(theme.TextTertiary), s.NoWrap(true))
			})
		})

		logout := ui.Row().Style(s.Height(32), s.Width(s.Fill), s.Padding(0, 10, 0, 10), s.Gap(6), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Cursor(s.CursorPointer)).Label("退出登录")
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		logout.Style(s.Background(hoverSurfaceRest(logout, "logout-bg", logout.Hovered(),
			theme.FillTertiary, theme.FillSecondary)))
		// TODO(mygo 1.0): this handler changes a.AuthOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		logout.OnClick(func() {
			auth.Logout()
			a.AuthOpen = false
			a.markDirty()
		})
		logout.Children(func() {
			ui.Icon(iconLogOut).Style(s.FontSize(14), s.TextColor(theme.TextSecondary))
			ui.Text("退出登录").Style(s.FontSize(theme.TextXS), s.TextColor(theme.TextSecondary))
		})
	})
}

// authRetry 是二维码拿不到时的重试按钮。
func (a *App) authRetry(auth live.Authenticator) {
	btn := ui.Row().Style(s.Height(30), s.Width(s.Fill), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label("重新获取")
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	btn.Style(s.Background(hoverSurface(btn, "retry-bg", btn.Hovered(), theme.FillSecondary)))
	btn.OnClick(func() {
		auth.RefreshQRCode()
	})
	btn.Children(func() {
		ui.Text("重新获取").Style(s.FontSize(theme.TextXS), s.TextColor(theme.TextPrimary))
	})
}
