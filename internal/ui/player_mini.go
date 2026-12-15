package ui

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/images"
	"alive/internal/theme"
)

// ---------------------------------------------------------------- 小窗播放

// 小窗的初始尺寸与最小尺寸：16:9，和画面比例一致。
// 500 宽足够看清画面又不挡别的窗口；缩到 240 宽仍然能用（浏览器 PiP 也是这个量级）。
const (
	miniW    = 500
	miniH    = 281
	miniMinW = 240
	miniMinH = 135
)

// newMiniWindow 开一个小窗。
//
// 抽成变量只为一件事：`mygo.NewWindow` 在 `ui.Tester` 里会一直等平台就绪
// （实测把测试挂到 3 分钟超时），于是"小窗开着"这件事从来没被断言过——
// 也就没人知道主窗口藏起来之后画面还在不在走。多这一行间接之后，测试可以
// 把真窗口换成返回 nil 的假实现，只验小窗的行为（见 player_mini_test.go）。
// 生产路径永远是 mygo.NewWindow。
var newMiniWindow = mygo.NewWindow

// miniOpen 报告小窗此刻是否真的开着——模式开着，而且窗口还在。
//
// 不依赖「关窗时清指针」的回调：窗口可能是被 Alt+F4 或系统关掉的，
// 每次直接问窗口自己有没有被销毁，指针就永远不会指向一个死窗口。
// 窗口为 nil 同样算没开：pipOn 只是"模式"，窗口还没建出来（或建失败）时
// 屏幕上什么都没有，报"开着"只会给用户一颗连不到画面的"退出小窗"按钮。
func (a *App) miniOpen() bool {
	return a.pipOn && a.Mini != nil && !a.Mini.IsDestroyed()
}

// togglePip 开关小窗播放。
//
// 浏览器那边的 Picture-in-Picture 是由系统托管的视频浮窗；
// 原生这边没有那套 API，就真开一个无边框置顶窗口来装画面。
//
// 开小窗时主窗口收起来——小窗接管画面，原来的界面留着只会碍事；
// 关掉小窗（点叉、Alt+F4、系统菜单都算）再把主界面还回来。
func (a *App) togglePip() {
	if a.miniOpen() {
		a.closePip()
		return
	}
	// 主窗口要是正全屏着，先退出来：隐藏一个全屏窗口，恢复时的窗口状态不可预期
	if a.Win != nil {
		a.WinFull = false
		if windowFullScreen(a.Win) {
			windowSetFullScreen(a.Win, false)
		}
	}
	mini := newMiniWindow(mygo.WindowOptions{
		Title:     "ALIVE 小窗",
		Width:     miniW,
		Height:    miniH,
		MinWidth:  miniMinW,
		MinHeight: miniMinH,
		Frameless: true,
		// 小窗的全部意义就是浮在别的窗口上面
		AlwaysOnTop: true,
		// 小窗底下就是画面，地面用视频舞台的那支纯黑令牌：
		// 它不跟配色走，浅色主题里也不会在画面边缘露出一圈白。
		BackgroundColor: theme.HexOf(theme.Black),
		Content:         ui.View(a.MiniPlayer),
	})
	a.Mini = mini
	a.pipOn = true
	// 还原挂在窗口的关闭事件上，而不是只挂在自己的关闭按钮上：
	// 用户 Alt+F4 关掉小窗时，主界面一样得回来。
	if mini != nil {
		mini.OnClosed(func() { a.showMain() })
	}
	if a.Win != nil {
		a.Win.Hide()
	}
	// 主窗口被小窗换下去：墙这一屏整体看不见了。Shell 不再重建，走不到
	// watchHide，所以这里主动标一次——回来时「刚回到墙上」的收尾（离线格
	// 立刻重探、补一条隐藏/显示日志）才知道墙离开过。
	a.WatchHidden()
}

// closePip 关掉小窗并把主界面还回来。窗口可能是 nil（测试里不开真窗口）。
func (a *App) closePip() {
	if !a.pipOn {
		return
	}
	a.pipOn = false
	if mini := a.Mini; mini != nil {
		a.Mini = nil
		mini.Close()
	}
	a.showMain()
}

// showMain 把主窗口重新显示出来并聚焦。
func (a *App) showMain() {
	if a.Win == nil || a.Win.IsDestroyed() {
		return
	}
	a.Win.Update(func() {
		a.Win.Show()
		a.Win.Focus()
		a.WatchShown()
	})
}

// MiniPlayer 是小窗的根视图。
//
// 整个画面就是拖动区（我的窗口移动不了比什么都难受），
// 控制条浮在底部、指针进来才淡入——系统的 PiP 也是鼠标移上去才出控件。
func (a *App) MiniPlayer() {
	// 小窗存在的时候主窗口是收起来的，播放页不再构建——那边每帧做的
	// syncPlayer / trackFirstFrame 全部停摆，得在这里接上：
	//   syncPlayer    暂停键翻了焦点会话的播放意图之后真的要推给播放器
	//   trackFirstFrame  首帧预算、地址到期、断流看门狗
	c := ui.Current()
	a.syncPlayer()
	a.trackFirstFrame()

	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Black), s.Overflow(s.Clip))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := root.Hovered()

	root.Children(func() {
		// 画面：和播放页同一条优先级——有播放器就画真流，首帧没到（或者
		// 播放器还没建出来）再用封面顶着。
		//
		// Video 必须画：MyGo 的播放器只在「窗口可见、并且这一帧把它画出来」
		// 时推进，mpv 的画面也是那时才被取走。之前这里只有封面，主窗口一藏，
		// 全应用就没有任何一帧在显示这个播放器，画面自然永远是静止的封面。
		p := a.media.eng()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p != nil {
			ui.Video(p).Fit(ui.Contain).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p == nil || !p.Ready() {
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			w, _ := c.Size()
			if src := images.Image(a.currentCover(), w); src != nil {
				ui.Image(src).Fit(ui.Cover).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
			} else {
				// 封面还在路上：给小窗自己排一次重绘，否则它不会跟着缓存刷新
				// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
				c.After(200 * time.Millisecond)
			}
		}

		// 拖动区：铺满整个画面。控制条后画，所以仍然可点。
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).DragWindow()

		// 底部控制条：半透明长条，和主控制台同一套材质。
		//
		// 浏览器的 PiP 由系统托管，里面一个自绘控件都没有；原生版的窗口
		// 没有系统给的关闭键，所以留最少的两个：播放/暂停、关闭。别的都不放，
		// 小窗越小越不碍事。
		bar := ui.Row().Style(s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(8), s.Height(36), s.Padding(4, 8, 4, 8), s.Radius(12), s.Gap(8), s.Align(s.Center), s.Background(theme.MediaBarBg), s.BorderWidth(1), s.BorderColor(theme.MediaHair))
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		op := bar.AnimateTo("mini-bar", boolF(hovered), theme.Micro())
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		bar.Style(ui.LiveOpacity(op))
		// 淡出时既不该还能点到，也不该留在 Tab 序列里：看不见的按钮最烦人，
		// 而读屏会照样念到它们。IgnoreInput 同时解决这两件。
		bar.IgnoreInput(!hovered)

		bar.Children(func() {
			playIcon := iconPlay
			if a.focusPlaying() {
				playIcon = iconPause
			}
			playLabel := "播放"
			if a.focusPlaying() {
				playLabel = "暂停"
			}
			a.miniBtn(playIcon, playLabel, 20, func() {
				a.setFocusPlaying(!a.focusPlaying())
			})

			ui.Box().Style(s.Grow(1))

			a.miniBtn(iconPlayerBack, "关闭小窗", 16, a.closePip)
		})
	})

	// 续帧：播放器停帧不会主动报错，只靠用户操作触发帧会漏掉故障。
	// 节拍和播放页一致——等首帧时催得紧，出图之后降成健康检查。
	if p := a.media.eng(); a.focusPlaying() && p != nil && p.Err() == nil {
		if !a.media.firstFrame() {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(firstFramePollInterval)
		} else {
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(playbackHealthPollInterval)
		}
	}
}

// miniBtn 是小窗控制条上的一枚图标按钮：无底色，hover 才亮。
func (a *App) miniBtn(ico *ui.SVG, label string, size float32, on func()) {
	btn := ui.Box().Style(s.Width(28), s.Height(28), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label(label)
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	btn.Style(s.Background(hoverSurface(btn, "mini-btn-bg", btn.Hovered(), theme.MediaHair)))
	btn.OnClick(func() {
		on()
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	col := hoverInk(btn, "mini-btn-ink", btn.Hovered(), theme.MediaTextBody, theme.White)
	btn.Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(ico).Style(s.FontSize(size), s.TextColor(col))
	})
}

// invalidateWindows 让主窗口和小窗都重画一遍：两边读的是同一份播放状态。
//
// 判据是「有没有窗口」，不是「小窗模式开没开」：模式开着但窗口没建出来时
// （pipOn 为真、Mini 为空），照样没有可以重画的对象。
func (a *App) invalidateWindows() {
	if a.Win != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.Win.Invalidate()
	}
	if a.Mini != nil && !a.Mini.IsDestroyed() {
		a.Mini.Invalidate()
	}
}

// boolF 把布尔转成动画目标值。
func boolF(v bool) float32 {
	if v {
		return 1
	}
	return 0
}

// ------------------------------------------------- 全屏下的窗口按钮（Win11 样式）

// 10×10 的 1px 描边，和系统标题栏按钮同尺寸同线宽。
// 这几个不是 lucide：都是手写 SVG 去对齐 Win11 自己的 caption 按钮。
func captionSVG(inner string) *ui.SVG {
	return ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" ` +
			`stroke="currentColor" stroke-width="1" stroke-linecap="round" stroke-linejoin="round">` +
			inner + `</svg>`))
}

var (
	captionMin     = captionSVG(`<path d="M0 5h10"/>`)
	captionMax     = captionSVG(`<rect x="0.5" y="0.5" width="9" height="9" rx="1.5"/>`)
	captionRestore = captionSVG(`<path d="M2.5 2.5V1.5A1 1 0 0 1 3.5.5h5A1 1 0 0 1 9.5 1.5v5a1 1 0 0 1-1 1h-1"/><rect x="0.5" y="3.5" width="6" height="6" rx="1"/>`)
	captionClose   = captionSVG(`<path d="M0 0l10 10M10 0L0 10"/>`)
)

// playerCaption 是两种全屏下贴在画面右上角的三个窗口按钮。
//
// 全屏时应用自己的标题栏被画面盖住了，最小化 / 最大化 / 关闭得有地方可去。
// 尺寸 46×32、无底色，hover 一层白 10%，关闭键 hover 转 Win11 的 #C42B1C。
func (a *App) playerCaption() {
	if !a.playerFullscreen() || a.Win == nil {
		return
	}
	maximized := windowMaximized(a.Win)

	// Key 见 chromeFade：这一排排在控制条之后，前面有兄弟来去时按位置算的
	// 身份照样会挪，窗口按钮会跟着一帧到位。
	row := ui.Row().Key("player-caption").Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Height(32))
	a.chromeFade(row)
	row.Children(func() {
		a.captionBtn(captionMin, "最小化", false, func() { a.Win.Minimize() })
		icon := captionMax
		if maximized {
			icon = captionRestore
		}
		a.captionBtn(icon, "最大化", false, func() {
			if maximized {
				a.Win.Unmaximize()
			} else {
				a.Win.Maximize()
			}
		})
		a.captionBtn(captionClose, "关闭窗口", true, func() { a.Win.Close() })
	})
}

// captionBtn 是一枚 caption 按钮。close 决定 hover 是不是 Win11 的关闭红。
func (a *App) captionBtn(ico *ui.SVG, label string, close bool, on func()) {
	w := float32(46)
	btn := ui.Box().Style(s.Width(w), s.Height(32), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := btn.Hovered()
	switch {
	case hovered && close:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(s.Background(theme.MediaCaptionClose))
	case hovered:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(s.Background(theme.MediaHair))
	}
	btn.OnClick(func() {
		on()
	})
	col := hoverInk(btn, "caption-btn-ink", hovered, theme.MediaText, theme.White)
	btn.Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(ico).Style(s.FontSize(10), s.TextColor(col))
	})
}
