package ui

import (
	"github.com/egoist/mygo/ui"
)

// shellKeys 处理全局键盘，覆盖关注面板和播放页。
//
// 调用点在 Shell 的末尾，也就是整棵视图构建完之后。这个位置是有意的：
// 浮层的 Esc 由 PopoverBase 在构建时消费（OverlayShortcut），如果这里先跑，
// 一次 Esc 会同时关掉浮层和它外面的东西。输入框同理——顶栏搜索、分区搜索、
// 关注面板搜索都在 OnTextKey 里自己处理并吃掉按键，轮不到这里。
//
// 一次 Esc 只做一件事，从最内层往外：浮层 → 关注面板 → 全屏 → 返回列表。
func (a *App) shellKeys() {
	// 系统全屏的上一帧状态由 tickShell 每帧记进 a.wasOSFullScreen（见
	// home.go 的 tickShell）：它必须在每帧更新，不能只在建树那一次读。
	// 以前写在这里，外壳只建一次之后 wasFull 永远停在建树那一刻。
	//
	// Esc 只认一次按键，但不需要自己去重：框架保证一次按键只投递一次
	// （ui/input.go 的 engine.shortcut 命中后把它从 delivered 里摘掉）。以前这里
	// 拿 200ms 时间窗口去重，多此一举，还吞掉了手快时的第二次 Esc。
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.handleEscape(a.wasOSFullScreen)
	})

	// 播放页专属的键在回调里判路由与焦点：写在构建体里是一次性判断，
	// 视图只建一次，从首页进播放页之后就永远注册不上（反过来也不会撤）。
	//
	// 下面几个都是开关，按住不放不该连续触发。
	//
	// ShortcutRepeated 说的是「刚刚命中的那个键是不是自动重复」，所以必须
	// 先调 Shortcut 再读它。提前读出来拿到的是本帧更早的快捷（或上一帧）
	// 留下的状态，通常恒为 false，闸门形同虚设：按住空格时每个自动重复
	// 都会被当成一次新按下。
	a.onceKeys()
	// Shift + / 就是 ?
	ui.Shortcut(ui.Shift, ui.KeySlash, func() {
		if !a.playerKeyReady() {
			return
		}
		a.shortcutsFlag().Toggle()
	})
}

// playerKeyReady 报告播放页专属快捷键此刻是否该生效：在播放页上，且焦点
// 不在文本控件里。
func (a *App) playerKeyReady() bool {
	return a.routePath() == routePlayer && !ui.Current().FocusTakesText()
}

// handleEscape 是 Esc 的层级：一次只关一层，从最内层往外。
//
// 浮层（PopoverBase）比这里更早拿到 Esc——它们在构建时就消费了，
// 所以能走到这里说明浮层已经关掉或不在了。两片全屏模态（数据同步、快捷键
// 说明）也是自己绑 Esc：Modal 之下窗口级快捷键收不到，这两支原本就永远走
// 不到，留着只会让后来的人以为这里是它们的一条出口。
func (a *App) handleEscape(wasFull bool) {
	if a.Router == nil {
		return
	}
	if a.routePath() != routePlayer {
		// 第二档：结束这一路——和岛上那颗 X 同一个动作。焦点在观测墙里时
		// 只收声、格子留成静音预览；不在墙上就连引擎一起关。没有焦点时
		// closeFocus 什么都不做。
		a.closeFocus()
		return
	}
	// 窗口全屏是我们自己的状态，一定要在系统全屏之前退：
	// 系统全屏可能已经被窗口自己消费掉，错过这里就再没有入口了。
	if a.getWinFull() {
		a.setWinFull(false)
		return
	}
	// 全屏时 Esc 只退出全屏，绝不顺手把用户踢出直播间
	if windowFullScreen(a.Win) {
		windowSetFullScreen(a.Win, false)
		return
	}
	// 同一次按键可能先被窗口消费成「退出全屏」，随后又送到这里：上一帧还在系统
	// 全屏、这一帧不在了，就是那种情况。用状态认，比按时间窗口猜可靠；也不会
	// 连带吞掉用户紧接着按的第二下。
	if wasFull {
		return
	}
	// 第一档：收进岛。引擎、取流、声音全留着，岛不动，接着出声；
	// 再按一次才结束这一路。真的结束是岛上那颗 X（和播放页顶栏那颗同名的
	// 动作不在那里了：顶栏只剩收起）。
	a.collapsePlayer()
}

// toggleWinFull 切换应用内窗口全屏（铺满应用窗口、
// 任务栏仍在，不动系统窗口状态）。
//
// 两种全屏互斥。系统全屏里点这颗按钮，先退出系统全屏再进窗口全屏——不然两个
// 状态同时为真，画面看不出变化，退出系统全屏后还会留着一层没人收的全屏壳。
func (a *App) toggleWinFull() {
	if a.getWinFull() {
		a.setWinFull(false)
		return
	}
	if windowFullScreen(a.Win) {
		windowSetFullScreen(a.Win, false)
	}
	a.setWinFull(true)
}

// toggleFullscreen 切换系统原生全屏。
//
// 进系统全屏前先清掉窗口全屏（原因见 toggleWinFull）：两个状态互斥，退出
// 系统全屏之后不会再掉回一层窗口全屏。
func (a *App) toggleFullscreen() {
	if a.Win == nil {
		return
	}
	full := windowFullScreen(a.Win)
	if !full {
		a.setWinFull(false)
	}
	windowSetFullScreen(a.Win, !full)
}

// toggleMute 静音 / 取消静音：记住静音前的音量，恢复时回到那个值。
func (a *App) toggleMute() {
	if v := a.focusVolume(); v > 0 {
		a.volumeBeforeMute = v
		a.setVolume(0)
		return
	}
	if a.volumeBeforeMute > 0 {
		a.setVolume(a.volumeBeforeMute)
		return
	}
	// 没有「静音前是多少」可恢复（本来就在 0，或者这一路刚起），回落到默认音量。
	// 这里以前硬写 0.6，和 DefaultVolume 是两份语义：导入过配置、或者落盘的
	// volume 不是 0.6 时，按 M 会跳到一个用户没设过的值。
	a.setVolume(a.getDefaultVolume())
}

// onceKeys 是播放页那几个开关：空格 / K 播放暂停、F 全屏、M 静音。
//
// 按住不放不该连续触发。1.0 的 ui.Shortcut 在命中的那一刻调一次回调，
// 自动重复的按键由调用方用 Context.ShortcutRepeated 挡掉——它说的是
// 「刚刚命中的那个键是不是自动重复」，所以必须在回调里读。
func (a *App) onceKeys() {
	ui.Shortcut(0, ui.KeySpace, func() {
		if a.playerKeyReady() && !ui.Current().ShortcutRepeated() {
			a.setFocusPlaying(!a.focusPlaying())
		}
	})
	ui.Shortcut(0, ui.KeyK, func() {
		if a.playerKeyReady() && !ui.Current().ShortcutRepeated() {
			a.setFocusPlaying(!a.focusPlaying())
		}
	})
	ui.Shortcut(0, ui.KeyF, func() {
		if a.playerKeyReady() && !ui.Current().ShortcutRepeated() {
			a.toggleFullscreen()
		}
	})
	ui.Shortcut(0, ui.KeyM, func() {
		if a.playerKeyReady() && !ui.Current().ShortcutRepeated() {
			a.toggleMute()
		}
	})
}
