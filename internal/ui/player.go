package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/images"
	"alive/internal/theme"
)

// 播放页里常用的半透明底色。控制条和顶栏胶囊都是
// 「深色半透明 + 1px 白色 12% 描边」，叠在画面上才压得住。
var (
	playerBarBg     = theme.MediaBarBg
	playerBarBorder = theme.MediaHair
	playerIcon      = theme.MediaTextBody
	playerIconOn    = theme.White
)

// PlayerPage 是播放页。
//
// 版式分这几层：
//
//	playerShell（圆角 16 的整块）
//	└─ stage（黑底画面，铺满）
//	   ├─ 画面
//	   └─ chrome（顶栏 + 底部控制台，浮在画面上）
//
// 直播流最后再接，现在画面先用当前直播间的封面顶着——版式、圆角、
// 压暗、chrome 对比度都能照常验证。
func (a *App) PlayerPage() {
	// 浮层淡出值是这一页子树里的一条动画：ui.NewAnimated 把帧循环登记在
	// 创建它的作用域上，页面一被丢弃（收起 / 关闭 / 换页），帧循环和
	// target 的 Watch 一起停。缓在 App 上跨页面复用的话，再进播放页拿到
	// 的是一条停住不动的值——离开时刚好淡到 0，之后无论从墙还是从平台
	// 进来，顶栏和控制条永远不显示。
	a.chromeFadeAnim = ui.AnimateTo(func() float32 {
		if a.pl().chrome.Get() {
			return 0
		}
		return 1
	}, theme.EaseOut(chromeFadeDur))
	// 起播 / 连弹幕 / 推动器都在 tickShell 里每帧问（见那里的三个 ensure）：
	// 0.x 的播放页每帧重建，写在页面体里就等于每帧跑；1.0 的播放页只建
	// 一次，同路由换台（Router.Replace）连重建都没有。syncPlayer 与首帧
	// 预算在 tickShell 里每帧跑：它们是"每帧观察一次播放器状态"的东西，
	// 挂在构建里只会在进页面那一帧跑一次。
	// 左右 14（窄屏 10）、底部不留：整块一直铺到窗口下沿。
	// 两种全屏下四边都不留（shellFull 是 inset:0）。
	//
	// 判据和 Shell 用的是同一份观测：fullscreenNow 读的是
	// publishPlayerState 每帧写好的信号，所以进出全屏时留白跟着走。
	//
	// 弹幕推动器的生命周期绑在这一屏上：离开播放页或关窗时由框架收掉。
	ui.OnCleanup(a.stopDanmuLoop)

	page := ui.Box().
		Style(s.Grow(1), s.PaddingY(0), s.PaddingX(func() float32 { return a.pagePadX() })).
		Label("播放页")

	// 指针进出窗口由 Shell 的根元素记（home.go 的 shellBody）：这里只
	// 覆盖播放页那块的 OnHover 会把「挪到灵动岛/顶栏」当成离开窗口。

	// 这一屏要每帧跑的两件事：浮层的空闲计时、弹幕层的推进。挂在页面上，
	// 离开播放页就一起收掉。
	ui.OnFrame(func(f ui.Frame) bool {
		a.tickChrome(f)
		a.tickDanmuLayer()
		a.tickDanmuPanel()
		return true
	})

	page.Children(func() {
		// 外壳不描边：和设备页、卡片一样，边界交给地→画面的色阶和圆角。
		// 以前那 1px 是为了遮住「描边压在圆角裁剪线上」的接缝，不画描边就没有
		// 这条接缝——Clip 直接把舞台裁成圆角。
		shell := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.BgSecondary))
		shell.Style(s.When(func() bool { return !a.fullscreenNow() },
			s.Radius(theme.RadiusXL), s.Overflow(s.Clip)))

		shell.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
				stage := ui.Box().Style(s.Grow(1), s.Background(theme.Black)).
					Label("播放画面（双击全屏）")
				// 空闲态：控件让位之后连光标一起藏掉。
				stage.Style(s.Cursor(func() s.CursorShape {
					if a.pl().chrome.Get() {
						return s.CursorNone
					}
					return s.CursorDefault
				}))
				// 指针在画面这块上动一下就把浮层全叫回来：stage 盖住整个播放
				// 页（画面 + 顶栏 + 控制条 + 弹幕面板都是它的子树），动画面、
				// 动浮层本身都算。动外壳顶栏 / 灵动岛不叫醒浮层——那两块是
				// Shell 的兄弟根，不在 stage 里。
				stage.OnPointerMove(func(x, y float32) { a.chromeActive() })
				stage.Children(func() {
					a.stageFrame()
					a.danmuLayer()
					// 状态层压在画面和弹幕之上、chrome 之下：它是 z-index 15，
					// 控制条和顶栏是 20。
					a.stageOverlay()
					a.bufferingPill()
					a.noticePill()
					// 窗口全屏时顶栏没了，画面上得有一块能拖动窗口的区域
					// （拖窗区：navbar 高度 64，压在视频之上、
					// chrome 之下）。只铺顶部一条，整块铺满会把画面下方的
					// 双击也吃掉。
					//
					// 位置必须排在这里：MyGo 的命中链只取最上层的那个元素和
					// 它的祖先，不会穿过兄弟往下找。原来它画在 stageFrame 之前，
					// 于是视频、状态层、顶栏、顶栏里那根弹性空 Box 每一层都能
					// 把它挡掉，实际只剩 14px 高的一条能拖。
					//
					// chrome 淡出时这层必须撤掉：它在原生侧就是标题栏，鼠标一
					// 进去页面就收不到 move，控制条再也唤不回来（那段注释
					// 就是为这个写的）。
					ui.Show(func() bool { return a.pl().winFull.Get() && !a.pl().chrome.Get() }, func() {
						ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(theme.NavbarHeight)).DragWindow()
					})
					a.playerTopbar()
					a.playerControls()
					a.playerCaption()
				})
				// 双击画面：已经在全屏里就退出去，没全屏就进窗口全屏。
				// 原来只翻 WinFull，系统全屏下双击等于没反应。
				//
				// 按钮、下拉、头像这些命中目标自带点击身份，在命中链里排在
				// stage 前面，双击落在它们身上时这里收不到——控制条上连点
				// 不会误切全屏。
				stage.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind != ui.PointerPress || ev.Button != 0 || ev.Clicks < 2 {
						return
					}
					switch {
					case a.getWinFull():
						a.setWinFull(false)
					case windowFullScreen(a.Win):
						windowSetFullScreen(a.Win, false)
					default:
						a.setWinFull(true)
					}
				})
				// 右侧弹幕列表。
				//
				// 只有系统全屏不给：那是真全屏，画面独占整块屏幕。窗口全屏
				// （应用内沉浸、任务栏还在）照常保留——那边弹幕列表本身就是
				// 功能，没有理由跟着画面一起消失。收起 / 展开仍然走面板左沿
				// 那颗小舌。
				//
				// 它不跟着浮层的自动隐藏走：弹幕列表是内容，不是控件，而且
				// 它自己有收起入口。跟着计时一起淡掉只会在画面右边留一条
				// 宽度没变、里面什么都没有的空洞。
				ui.Show(func() bool { return !a.pl().sysFull.Get() }, func() {
					a.danmuPanel()
				})
			})
		})
	})
}

// 浮层的自动隐藏参数：2800ms 后淡出，280ms 淡完。
const (
	chromeIdleAfter = 2800 * time.Millisecond
	chromeFadeDur   = theme.MotionSurface
)

// playerChrome 是播放页所有浮层的显隐：一份状态，一个判据。
//
// 顶栏（返回 + 身份胶囊）、控制条和它上面的清晰度 / 线路下拉、弹幕设置和
// 过滤面板、两种全屏下的窗口按钮，全部读这一份。以前它们各读各的：窗口
// 模式下顶栏常驻、控制条自己计时、四个面板写死在「开着就不许隐藏」里，
// 于是同一屏画面里跑着三套逻辑，指针一动，有的回来了有的没有。
//
// 不在这份状态里的是「内容」和「状态」：弹幕列表（自己有收起入口）、
// 缓冲中 / 降档提示这两个小胶囊、画面上的状态层（拉流中 / 未开播 / 失败）。
// 它们说的是画面怎么了，不是可以点的按钮，跟着计时一起消失只会让人错过
// 一条正在说的信息。
type playerChrome struct {
	Hidden  bool
	idleAt  time.Time // 指针最后一次动的时刻：空闲从这里算起
	ptrSeen bool      // 指针在这个窗口里出现过：见过之后「不在窗口里」才叫离开
	full    bool      // 上一帧是否全屏：进出全屏要先把浮层亮出来
	// outside 是「指针已经离开窗口」。它压过其余全部判据——人不在这一屏了，
	// 暂停常显、状态层常显都不再成立。
	outside bool
}

// chromeActive 记一笔「指针动了」：浮层亮起来，空闲计时从这一刻重来。
//
// 指针进出与移动全由页面上的 OnHover / OnPointerMove 送进来——1.0 没有
// 「根元素的指针位置」这种东西，把这两个事件挂在播放页根节点上，效果和
// 旧版读 Root().PointerPosition() 一样：动一下就来一帧，哪怕动的是没有
// 控件的空白处。
func (a *App) chromeActive() {
	a.chrome.ptrSeen = true
	a.chrome.outside = false
	a.chrome.idleAt = ui.Current().Now()
	if a.chrome.Hidden {
		a.chrome.Hidden = false
		a.pl().chrome.Set(false)
	}
}

// tickChrome 是播放页浮层显隐的唯一判据，每帧跑一次（挂在 PlayerPage 的
// 帧循环上）。
//
// 规则只有两条，和系统播放器一样：
//
//	指针离开窗口 → 立刻让位，不等计时（这一条在页面的 OnHover 里做）；
//	指针在窗口里停住 chromeIdleAfter → 一起让位（连光标一起藏掉）。
//
// 一动就全回来。「离开窗口」排在最前：人不在这一屏了，也就是最该让位的
// 时候，画面在不在走都一样。剩下的判断只在指针还在窗口里时才有意义——
//
//	没在播（暂停等人）、状态层开着（它带着「重试」）、快捷键说明开着
//	（模态）：一律常显，那几种时候屏幕上的字才是要点，不能自己消失；
//	刚进出全屏：先亮出来，别让人切回来时对着空画面找按钮。
func (a *App) tickChrome(f ui.Frame) {
	now := f.Now
	show := func() {
		a.chrome.Hidden = false
		a.chrome.idleAt = now
		// 界面读的是这枚投影信号：只改字段的话，暂停/快捷键说明/浮层
		// 把浮层叫回来的那条路不会真的显示。
		if a.pl().chrome.Peek() {
			a.pl().chrome.Set(false)
		}
	}
	// 指针已经离开窗口：这一条排在最前，连「暂停常显」也压过去。
	if a.chrome.outside {
		a.hideChrome()
		return
	}
	state := a.stageStateNow()
	if !a.chrome.ptrSeen {
		// 指针不在这一屏（或者还没动过）：不许计时让位。没动过的时候
		// 本来也没别的帧，留着浮层比藏起来好。
		if a.focusPlaying() && state == stageLive && a.chrome.Hidden {
			// 已经在屏幕外的窗口：保持藏着的状态，不必再做什么。
			return
		}
		show()
		return
	}
	if !a.focusPlaying() || state != stageLive || a.shortcutsFlag().Value() || a.popoverOpen() {
		show()
		return
	}
	// 进出全屏先把浮层亮出来：切回来的那一刻不该对着空画面找按钮。
	if full := a.playerFullscreen(); full != a.chrome.full {
		a.chrome.full = full
		show()
		return
	}
	if a.chrome.idleAt.IsZero() {
		a.chrome.idleAt = now
	}
	if now.Sub(a.chrome.idleAt) >= chromeIdleAfter {
		a.hideChrome()
	}
}

// popoverOpen 报告有没有浮层面板开着（清晰度 / 线路 / 弹幕设置 / 屏蔽词）。
//
// 面板是独立的层，不在页面的元素树里：指针挪到面板上，页面收到的是一条
// 「离开」。有面板开着时就不该按指针离开处理，否则手刚进菜单，顶栏和
// 控制条就一起跑了。
func (a *App) popoverOpen() bool {
	return a.qualityFlag().Value() || a.lineFlag().Value() ||
		a.danmuSettingsFlag().Value() || a.danmuFilterFlag().Value()
}

// fullscreenNow 报告播放页是不是任意一种全屏，读的是 publishPlayerState
// 每帧写好的那份信号：留白和圆角要跟着它变。
func (a *App) fullscreenNow() bool { return a.pl().winFull.Get() || a.pl().sysFull.Get() }

// pagePadX 是播放页左右留白：常态 14，1240 以下 10，两种全屏下为 0。
func (a *App) pagePadX() float32 {
	if a.fullscreenNow() {
		return 0
	}
	return a.bodyPadXLive()
}

// hideChrome 让全部浮层一起让位，顺手把开着的浮层收掉。
//
// 下拉开着的时候指针停住，触发条和菜单一起淡出；菜单必须真的关掉：只是
// 「看不见但还开着」的话，指针一动它就原样弹回来，而人早就忘了自己点过它。
func (a *App) hideChrome() {
	if a.chrome.Hidden {
		return
	}
	a.chrome.Hidden = true
	a.chrome.idleAt = time.Time{}
	a.pl().chrome.Set(true)
	a.qualityFlag().Set(false)
	a.lineFlag().Set(false)
	a.danmuSettingsFlag().Set(false)
	a.danmuFilterFlag().Set(false)
}

// chromeFade 让一块浮层跟着隐藏淡出，返回那条动画值。
//
// 隐藏靠 opacity 过渡；隐藏态再补两样，缺一样都留个坑：
//
//	IgnoreInput  淡到 0 的顶栏和控制条仍然占着命中矩形，画面上的双击和
//	             点击播放会被它们吃掉；它们也还在 Tab 序列里。
//	AccessHidden 读屏仍然会念到一组「看不见的按钮」（IgnoreInput 明确
//	             把元素留给辅助技术，见 element.go 的文档）。
//	Translate    调用方自己补：控制条往下让 10px、顶栏往上让 10px，
//	             读的就是这里返回的那个值。
//
// 1.0 里淡出不再挂在元素身上，而是**一条动画值**：全部浮层共用一个
// ui.Animated，一起走、一起停——那正是「一起让位」这条规则要的形状。
// 以前按元素建通道时，通道身份跟着元素位置走，播放页里排在浮层之前的
// 兄弟又是条件建的（窗口全屏的拖窗区、缓冲胶囊），兄弟一走一回来，后面
// 元素的身份全挪一位，新通道从目标值开始，淡出就成了一帧到位。共用一条
// 值，谁站在前面都不影响。
func (a *App) chromeFade(e ui.Element) *ui.Animated {
	fade := a.chromeFadeAnim
	e.Style(ui.LiveOpacity(fade))
	e.IgnoreInput(func() bool { return a.pl().chrome.Get() })
	e.AccessHidden(func() bool { return a.pl().chrome.Get() })
	return fade
}

// playerFullscreen 报告播放页是否处于任意一种全屏：应用内的窗口全屏
// （WinFull）或系统原生全屏。两者都会让顶栏让位给画面。
func (a *App) playerFullscreen() bool {
	if a.routePath() != routePlayer {
		return false
	}
	return a.pl().winFull.Peek() || a.winFullscreen
}

// sysFullscreen 报告窗口是否处于系统原生全屏。
//
// 单拎出来是因为有两处只关心系统全屏、不关心窗口全屏：系统全屏下不画
// 弹幕侧栏，飞幕的宽度也就不能扣掉面板。
func (a *App) sysFullscreen() bool {
	return windowFullScreen(a.Win)
}

// windowFullScreen 问系统这一扇窗是不是全屏。测试里换成常量：零值
// *mygo.Window 的任何方法都要走 onMain，而 Tester 的 backend 有 mainID，
// 非主线程等 done 会永久阻塞。真实播放用例需要一个「有窗口」的凭据，
// 但不需要真的问系统。
var windowFullScreen = func(w *mygo.Window) bool {
	return w != nil && w.IsFullScreen()
}

// windowMaximized 同理：全屏时画面右上角那三个窗口按钮要按「现在是不是
// 最大化」画图标，而 IsMaximized 在 Tester 里一样会等主线程。测试要验
// 「系统全屏时那三个按钮在不在」，就得能替换它。
var windowMaximized = func(w *mygo.Window) bool {
	return w != nil && w.IsMaximized()
}

// windowSetFullScreen 进 / 退系统全屏。
//
// 同样是为了能在 Tester 里验：SetFullScreen 走 onMain，测试里会永久阻塞。
// 换掉它之后，「Esc 只退全屏、不把用户踢出直播间」这条规则才测得到——
// 它是 shell_keys.go 里写明的意图，也是用户按 Esc 时最容易踩错的一处。
var windowSetFullScreen = func(w *mygo.Window, on bool) {
	if w != nil {
		w.SetFullScreen(on)
	}
}

// BindWindow 记下主窗口，把窗口状态（系统全屏、最大化）改成事件驱动。
//
// 以前这两样都在 tickShell 里每帧问窗口：IsFullScreen / IsMaximized 走
// onMainValue，帧循环里同步等主线程。只要帧不是主线程跑的，这就是死锁；
// 窗口状态没变时还每帧白问一次。现在只在绑定和事件里写。
func (a *App) BindWindow(w *mygo.Window) {
	a.Win = w
	if w == nil {
		a.winFullscreen = false
		return
	}
	a.winFullscreen = windowFullScreen(w)
	// 最大化信号由播放页第一次需要时按当时的窗口状态创建；这里只挂事件，
	// 不提前创建视图信号。事件来早了信号还没建也没关系，创建时会读到
	// 已经变化后的窗口状态。
	w.OnEnterFullScreen(func() { a.winFullscreen = true })
	w.OnLeaveFullScreen(func() { a.winFullscreen = false })
	w.OnMaximize(func() { a.setWinMaximized(true) })
	w.OnUnmaximize(func() { a.setWinMaximized(false) })
}

// setWinMaximized 写窗口最大化信号，只写变化。信号还没建时什么都不用做：
// 第一次建它的人会从窗口读当前状态。
func (a *App) setWinMaximized(v bool) {
	if a.winMaxSig != nil && a.winMaxSig.Peek() != v {
		a.winMaxSig.Set(v)
	}
}

// leavePlayer 收掉播放页留下的窗口级与界面级状态，离开播放页时调用。
//
// 两种全屏必须在这里退出。系统全屏留着不走，窗口回到首页时还是整屏、
// 没有 WS_THICKFRAME 边框——拖边缘改不了大小，而 Esc 在首页只管返回、
// 控制条又已经不在了，人没有任何办法把窗口变回普通窗口。WinFull 留着
// 不走，下次进直播间会直接是全屏态，看着像「退出没生效」。
//
// 其余是播放页的跨帧状态：浮层显隐、几个浮层的开关、拖面板和拖
// 音量的标记。不清的话下次进直播间会以上一次的隐藏 / 展开态开局。
//
// 幂等，每帧调用都没问题；判据由调用方给（Router 不是播放页）。
func (a *App) leavePlayer() {
	a.setWinFull(false)
	if windowFullScreen(a.Win) {
		windowSetFullScreen(a.Win, false)
	}
	a.chrome = playerChrome{}
	a.qualityFlag().Set(false)
	a.lineFlag().Set(false)
	a.danmuSettingsFlag().Set(false)
	a.danmuFilterFlag().Set(false)
	a.shortcutsFlag().Set(false)
	if a.volumeDrag != nil {
		a.volumeDrag.Set(false)
	}
	a.volumeWheelAccum = 0
	a.panelDragW, a.panelDragX = 0, 0
}

// ensureVolumeDrag 是「音量条正被按住」那个信号，第一次进视图时建。
func (a *App) ensureVolumeDrag() *ui.Signal[bool] {
	if a.volumeDrag == nil {
		a.volumeDrag = ui.NewSignal(false)
	}
	return a.volumeDrag
}

// stageFrame 是画面本身，按 publishPlayerState 写好的 stageNow 重建。
//
// 有播放器就画真流，没有（还在取流、或者房间没开播）就先用封面顶着，
// 这样版式不会跳。
//
// 重建只发生在 stageNow 真的变了的时候：引擎起来、首帧到、换房间、改
// 窗口大小。这些事都不常发生，而每帧重建 Video 又会把画面重新挂一遍。
func (a *App) stageFrame() {
	ui.DynamicOn(func() stageNow { return a.pl().stage.Get() }, func(n stageNow) {
		// 黑边底必须排在画面之前。它是一张**静态**图：抓一帧、缩小、
		// 模糊，之后就不再变。
		if r := backdropReading(n); r != nil {
			ui.Show(images.Shown(r), func() { backdropLayers(r) })
		}
		// Video 元素必须一直在：视频只有在被显示时才会往下走，藏起来
		// 或干脆不画，解码就停，首帧永远等不到。
		//
		// 「一直在」不等于「舞台这一帧就画它」：画面归属由 videoOwnerOf
		// 裁决（stageNow.owns），舞台这一帧可能只画底。一帧里两个 ui.Video
		// 画同一个播放器，实测只有一个出画，另一个是黑的。
		if n.player != nil && n.owns {
			// 四边贴死：只写 Fill 的话元素会按自己的比例排，容器比 16:9
			// 高时底下就空出一条黑边（控制条会浮在那条黑边上）。
			// contain 是有意选的：宁可留黑边也不裁、不拉伸，
			// 弹幕层再盖到黑边上去。
			ui.Video(n.player).Fit(ui.Contain).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
		}
		// 封面只在这两种时候出现：播放器还没开，或者开了但首帧没到。
		// 只有舞台画画面时才铺封面：这一帧画面归别处（墙上那格）就留
		// 黑底，否则两处同时露出「这一个直播间」。
		if n.owns && !n.ready {
			if r := coverReading(n); r != nil {
				ui.Show(images.Shown(r), func() {
					ui.Image(images.At(r)).Fit(ui.Contain).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
				})
			}
		}
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(theme.MediaScrimSoft))
	})
}

// coverReading 取这一间封面的图源。
//
// 宽度按**窗口**算，不按元素算：同一个 URL + 同一个宽度才是同一个缓存键，
// 换尺寸前后拿到的才是同一张图。
func coverReading(n stageNow) ui.Reader[ui.ImageSource] {
	if n.cover == "" || n.winW <= 0 {
		return nil
	}
	return images.Image(n.cover, n.winW)
}

// backdropReading 取黑边底图的图源：主播设的背景图优先，没有就是封面
// （stageNowOf 里已经挑好了）。
func backdropReading(n stageNow) ui.Reader[ui.ImageSource] {
	if n.backdrop == "" || n.winW <= 0 {
		return nil
	}
	return backdropSource(n.backdrop, n.winW*(1+theme.MediaBackdropOverscan))
}

// fixedSource 是测试里把一张固定的图源当 Reader 用。
type fixedSource struct{ src ui.ImageSource }

func (f fixedSource) Get() ui.ImageSource  { return f.src }
func (f fixedSource) Peek() ui.ImageSource { return f.src }

// backdropSource 取一张背景图：生产里就是 images.Image 的异步 Reader，
// 图到了界面跟着更新；测试里换成直接给固定图。
var backdropSource = func(url string, width float32) ui.Reader[ui.ImageSource] {
	return images.Image(url, width)
}

// backdropLayers 在当前元素里铺黑边模糊底：过扫的底图 + 模糊 + 压暗。
//
// 舞台的黑边底和封面底都走这一处：各写一套的话，切过去的第一帧会从「糊」
// 跳到「实」——那是用户报的「闪一下」里最容易漏掉的一种。
func backdropLayers(src ui.Reader[ui.ImageSource]) {
	// 过扫：底图铺得比元素大一圈，模糊把边缘吃掉之后四边仍然是满的。
	// 这是 H5 的 scale(1.2)：元素本身仍占舞台那么大，只是内容被放大了。
	pad := theme.MediaBackdropOverscan
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).PassThrough(true).Children(func() {
		ui.Image(images.At(src)).
			Fit(ui.Cover).Style(s.Position(s.Absolute), s.Top(-pad), s.Left(-pad), s.Right(-pad), s.Bottom(-pad))
	}).Blur(theme.MediaBackdropBlur)
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(theme.MediaBackdropScrim)).PassThrough(true)
}

// stageState 是画面这一层此刻的状态。它同时决定两件事：状态层画什么，
// 以及浮层有没有资格自己让位（syncChrome 只让 stageLive 让位）。
//
// 两个用户、一个判据：状态层带着「重试」和「立即刷新」，画面没在走的时候
// 它不能跟着计时一起消失——分开各判一次，迟早会有一处漏掉某个状态。
type stageState int

const (
	// stageLive 是画面真在走：没有状态层。
	stageLive stageState = iota
	// stageFetching 是正在取流，或者解码器还没出首帧。
	stageFetching
	// stageFetchFailed 是取流失败，平台或者网络没给出地址。
	stageFetchFailed
	// stagePlaybackFailed 是播放器开出来了但解码失败（首片坏、编码不支持）。
	stagePlaybackFailed
	// stageOffline 是平台说这一间没开播。
	stageOffline
)

// stageStateNow 求这一帧画面是什么状态。
//
// 取到地址不等于画面就绪：播放器开出来之后，还要下首片、建解码器，实测
// 2~4 秒才出第一帧。所以加载态延到播放器真的 Ready 为止，
// 否则观感是「loading → 黑屏几秒 → 突然有画面」。
//
// 播放器开出来了但解码失败时它永远 Ready 不了，必须单独一档，不然会一直
// 卡在加载层上。
func (a *App) stageStateNow() stageState {
	m := &a.media
	if m.roomKey() == "" {
		return stageLive
	}
	switch {
	case m.isLoading():
		return stageFetching
	case m.eng() != nil && !m.eng().Ready() && m.eng().Err() == nil && !a.media.settling():
		// 刚换完地址的那几秒不报加载态。新引擎要按新的呈现尺寸重配一次输出，
		// Ready 会短暂变假，可屏幕上的画面是连续的——这时候压一层加载态、把
		// 浮层一起叫回来，比什么都不显示更糟。真加载（isLoading）照报。
		return stageFetching
	case m.errText() != "":
		return stageFetchFailed
	case m.eng() != nil && m.eng().Err() != nil:
		return stagePlaybackFailed
	case m.streamNow().RoomID != "" && !m.streamNow().Live:
		return stageOffline
	}
	return stageLive
}

// stageOverlay 画画面上的状态层。画哪一档由 publishPlayerState 每帧投影的
// stageState 决定，这里只负责按它画。
//
// 状态层和浮层显隐共用这一个判据（tickChrome 也只让 stageLive 让位）：
// 它带着「重试」和「立即刷新」，画面没在走的时候不能跟着计时一起消失。
func (a *App) stageOverlay() {
	ui.DynamicOn(func() stageState { return a.pl().stageState.Get() }, func(state stageState) {
		m := &a.media
		switch state {
		case stageFetching:
			a.overlayLayer(func() {
				spinner(30)
				a.overlayText("正在拉取直播流…")
			})

		case stageFetchFailed:
			a.overlayLayer(func() {
				a.overlayText(m.errText())
				// 多线路平台失败过才提示，单线路说了也没用。
				if len(m.streamNow().Lines) > 1 {
					ui.Text("可以在控制条切换线路后重试").
						Style(s.FontSize(theme.TextXS), s.TextColor(theme.White.Alpha(0.6)), s.TextAlign(s.Center), s.LineHeight(1.7))
				}
				a.overlayButton("重试", a.retryStream)
			})

		case stagePlaybackFailed:
			a.overlayLayer(func() {
				a.overlayText("播放失败，请重试或切换线路")
				a.overlayButton("重试", a.retryStream)
			})

		case stageOffline:
			a.overlayLayer(func() {
				// 58 圆底 + 26 图标
				icon := ui.Box().Style(s.Width(58), s.Height(58), s.Radius(29), s.Margin(0, 0, 4, 0), s.Background(theme.MediaRowLine), s.BorderWidth(1), s.BorderColor(theme.MediaHair), s.Align(s.Center), s.Justify(s.Center))
				icon.Children(func() {
					ui.Icon(iconMonitorOff).Style(s.FontSize(26), s.TextColor(theme.MediaTextDim))
				})
				ui.Text("主播暂时没有开播").Style(s.FontSize(theme.TextLG), s.FontWeight(600), s.TextColor(theme.White94))
				a.overlayText("主播开播后请点「立即刷新」；回到列表重新进入也会重连")
				a.overlayButton("立即刷新", a.retryStream)
			})
		}
	})
}

// overlayLayer 是状态层的底板：铺满 stage 的深色半透明 + 居中的一列。
//
// 底板是 pointer-events: none（只有按钮重新开启命中），
// 为的是样式全屏时窗口拖拽还能穿透。这边控制在它之后画，所以直接把
// 底板做实——状态层出现时本来也没有别的东西要点。
func (a *App) overlayLayer(fn func()) {
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(theme.MediaOverlayScrim)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(fn)
	})
}

// overlayText 是状态层的说明文字：13px / 白 86% / 居中 / 行高 1.7，
// 最大宽度取窗口的 70%。
func (a *App) overlayText(text string) {
	ui.Text(text).Style(s.FontSize(theme.TextSM), s.TextColor(theme.MediaTextBody), s.LineHeight(1.7), s.TextAlign(s.Center),
		// 宽度跟着窗口走：它只在状态层里用，状态层按 stageState 重建，
		// 但改窗口大小时状态不变，所以这里读信号而不是写死的数。
		s.MaxWidth(func() float32 { return ui.Current().Size().Get().Width * 0.7 }))
}

// overlayButton 是状态层上的主按钮：
// 40 高、左右 24、纯白胶囊、深色字。
//
// 白底必须从 hoverSurfaceRest 传进去，不能先 Background(theme.White) 再
// Background(hoverSurface(...))——后者常态返回 Transparent，会把白底抹掉，
// 深色字就压在深色遮罩上了（对比度≈1.05:1）。这是取流失败/未开播时唯一
// 能点的按钮。
func (a *App) overlayButton(label string, on func()) {
	btn := ui.Row().Style(s.Height(40), s.Padding(0, 24, 0, 24), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label(label)
	btn.Style(hoverFillRest(theme.White, theme.MediaOverlayBtnHover))
	btn.OnClick(func() {
		on()
	})
	btn.Group()
	btn.Children(func() {
		ui.Icon(iconSync).Style(s.FontSize(13), s.TextColor(theme.MediaOverlayBtnInk))
		ui.Text(label).Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(theme.MediaOverlayBtnInk))
		// 压暗盖在内容上：同元素的 s.Pressed 会被 hoverFillRest 的颜色过渡拖慢。
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Radius(theme.RadiusFull), s.Background(s.Transparent),
			s.GroupPressed(s.Background(theme.Black.Alpha(pressDimAlpha)))).PassThrough(true)
	})
}

// bufferingPill 是左下角的「缓冲中…」小胶囊：
// left 16 / bottom 76 / 30 高 / 胶囊底，压在控制条下面。
//
// 判定看的是「画面有没有在动」，不是 VideoPlayer.Buffering() ——
// 后者在直播 HLS 上会永久卡在 true（原因见 playerMedia.stalled）。
func (a *App) bufferingPill() {
	// 只读观测结果，不在构建路径里观测：stalled(p) 会写 lastPos/lastPosAt，
	// 那是状态变更，归 trackFirstFrame。值取观测本身（论断的唯一真相），
	// 订阅投影信号只为让这一层在观测变化时重建——信号每帧由
	// publishPlayerState 从同一份观测刷新，两者不会分叉。
	ui.Show(func() bool {
		a.pl().buffering.Get()
		return a.media.bufferingNow
	}, func() {
		ui.Row().Style(s.Position(s.Absolute), s.Left(16), s.Bottom(76), s.Height(30), s.Padding(0, 12, 0, 12), s.Gap(7), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Background(playerBarBg), s.BorderWidth(1), s.BorderColor(playerBarBorder)).Children(func() {
			spinner(14)
			ui.Text("缓冲中…").Style(s.FontSize(theme.TextXS), s.TextColor(playerIcon))
		})
	})
}

// noticePill 是降档一类临时提示：底部居中的小胶囊，几秒后自己消失。
// 不放在错误层里——画面还在正常播，只是平台的档位和点选的不一样。
func (a *App) noticePill() {
	// 到期判定和清理都在 publishPlayerState 里：它每帧问一次 noticeActive，
	// 过期的那一条当场清掉，界面这一侧只跟结论。
	ui.Show(func() bool { return a.pl().noticeOn.Get() }, func() {
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(76), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
			ui.Row().Style(s.Height(30), s.Padding(0, 14, 0, 14), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Background(playerBarBg), s.BorderWidth(1), s.BorderColor(playerBarBorder)).Children(func() {
				ui.Text(a.pl().notice.Get).Style(s.FontSize(theme.TextXS), s.TextColor(playerIcon))
			})
		})
	})
}

// currentCover 返回当前播放项对应卡片的封面。
func (a *App) currentCover() string { return a.current().CoverURL }

// current 返回焦点那一间。没有焦点时给一个空的占位，播放页各层按"没有房间"
// 处理（取流、弹幕、状态层都会早退）。
func (a *App) current() Streamer {
	if a.focus != nil {
		return a.focus.room
	}
	return Streamer{Name: "未选择直播间", Title: "", Category: ""}
}

// playerTopbar 是播放页自己的顶栏：只剩一颗「收起」。
//
// 这一间是谁、关注、结束这一路都不在这里了：岛在播放页上也显示这一路
// （见 islandFormOf），头像、标题、关注和那颗 X 全在岛上，顶栏再排一遍
// 就是同一份信息隔着 40px 说两遍。
//
// 留下的这颗是收起，不是关闭：岛上的 X 才是结束这一路（closeFocus），
// 这里和 Esc 一样只离开画面，声音、取流、弹幕都留着，点岛就回来。
//
// 它和其余浮层一样随 chrome 淡出，窗口模式也不例外：以前这边常驻、控制条
// 自己计时，同一屏画面里两套规矩。收起的入口还在——动一下指针它就回来，
// Esc 也一直有效（shell_keys.go），不必为它留一块常驻的浮层。
//
// 这条 Row 只是布局容器，自己不该吃指针：它整条压在画面顶部，不让穿透的话，
// 按钮旁边那段空白会吃掉「双击画面切全屏」的点击（全屏时还会连拖窗条
// 一起挡死）。按钮是子元素，照常命中。
func (a *App) playerTopbar() {
	// Key 不是装饰，见 chromeFade 的说明：窗口全屏时排在它前面的拖窗区是
	// 条件建的，让位那一帧正好消失，身份一挪这条顶栏就一帧到位。
	row := ui.Row().Key("player-topbar").Style(s.Position(s.Absolute), s.Top(14), s.Left(14), s.Right(14), s.Gap(10)).PassThrough(true)
	// 淡出的同时整条往上让 10px，和控制条往下让 10px 对称。
	fade := a.chromeFade(row)
	row.Style(s.Y(func() float32 { return -(1 - fade.Get()) * 10 }))
	row.Children(func() {
		// ------------------------------ 收起：44 圆钮
		//
		// 胶囊底走 hoverSurfaceRest 传常态色：先 Background(MediaCapsuleBg)
		// 再 Background(hoverSurface(...)) 会让常态变成透明，画面亮的时候
		// 这颗键就只剩一根白描边。
		back := ui.Box().Style(s.Width(44), s.Height(44), s.Radius(999), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label("收起播放页")
		back.Style(hoverFillRest(theme.MediaCapsuleBg, theme.MediaCapsuleBgHover)).Style(hoverBorder(theme.MediaTrack, theme.MediaHairStrong))
		back.OnClick(func() {
			a.collapsePlayer()
		})
		back.Children(func() {
			ui.Icon(iconPlayerCollapse).Style(s.FontSize(19), s.TextColor(theme.MediaText))
		})
	})
}

// playerControls 是底部控制台。
//
// 控制条是一条半透明毛玻璃长条，左边播放/刷新/音量，
// 右边依次是清晰度 + 线路 + 弹幕组 + 小窗 + 两种全屏（清晰度和线路排在弹幕组
// 左侧，是这里有意选的顺序）。按钮本身没有底色和圆角，
// 只在 hover 时变白、激活时变强调色——之前给每个按钮加方块底是错的。
func (a *App) playerControls() {
	// 控制条尺寸只有三档：跨过断点时整条重排，平时只比较一个结构体。
	ui.DynamicOn(func() controlMetrics {
		return metricsFor(ui.Current().Size().Get().Width)
	}, func(m controlMetrics) {
		a.playerControlsBody(m)
	})
}

// playerControlsBody 按算好的尺寸画底部控制台。
func (a *App) playerControlsBody(m controlMetrics) {
	c := ui.Current()
	// 身份用 Key 给，不用位置（见 chromeFade）：排在它前面的拖窗区会在
	// 让位那一帧消失，按位置算的身份跟着挪，淡出就变成一帧到位。
	dock := ui.Box().Key("player-dock").Style(s.Position(s.Absolute), s.Left(14), s.Right(14), s.Bottom(12))
	// 淡出的同时整个控制条往下让 10px
	fade := a.chromeFade(dock)
	dock.Style(s.Y(func() float32 { return (1 - fade.Get()) * 10 }))
	dock.Children(func() {
		bar := ui.Row().Style(s.Height(44), s.Padding(7, 14, 7, 14), s.Radius(16), s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(playerBarBorder), s.Align(s.Center))
		// 整条控制条下面是真的画面，用真玻璃让它透上来。
		// 系统要求减少透明时退回原来的实色——这不是建议。
		if ui.Untrack(c.Preferences).ReduceTransparency {
			bar.Style(s.Background(playerBarBg))
		} else {
			bar.Material(glass.Glass{Style: glass.Regular, Tint: playerBarBg})
		}
		// 外层阴影和内侧高光是同一条 s.Shadow 的两次取值：一条元素只有一份
		// 阴影表，后写的补进同一张表里。
		bar.Style(s.Shadow(func() []s.BoxShadow {
			return []s.BoxShadow{
				{X: 0, Y: 18, Blur: 44, Spread: -20, Color: theme.MediaShadowStrong},
				{X: 0, Y: 0, Blur: 0, Spread: 1, Color: colorNow(theme.TopLight), Inset: true},
			}
		}))

		bar.Children(func() {
			// ------------------------------ 左：播放 / 刷新 / 音量
			ui.Row().Style(s.Gap(m.leftGap), s.Align(s.Center)).Children(func() {
				// 这三颗是同一档：30×30 热区 + playerIconSize。原来播放/暂停是 22、
				// 刷新 19、音量又套了个 24 的框，三个排在一起大小不齐。
				//
				// 图标和名字都跟着播放状态走，所以给的是函数：1.0 的视图只
				// 建一次，写死的 iconPlay 永远不会翻成暂停。
				// 播放键在错误态交给 togglePlayback 走显式重试，避免出现
				// 「图标翻了、画面不动」的死键。
				a.playerIconLive(func() *ui.SVG {
					if a.pl().playing.Get() {
						return iconPause
					}
					return iconPlay
				}, playerIconSize, nil, func() string {
					if a.pl().playing.Get() {
						return "暂停"
					}
					return "播放"
				}, a.togglePlayback)
				a.playerIconBtn(iconSync, playerIconSize, false, "重新加载", a.retryStream)

				a.volumeControl(m)
			})

			ui.Box().Style(s.Grow(1))

			// ------------------------------ 右：清晰度 / 线路 / 弹幕组 / 小窗 / 两种全屏
			ui.Row().Style(s.Gap(m.rightGap), s.Align(s.Center)).Children(func() {
				// 清晰度 / 线路：选项全部来自平台返回值，还没取到流时整块
				// 不出现。摆一个本平台根本不存在的档位，只是先骗一下眼睛。
				// 这两个是「看什么流」的选择，排在弹幕那组前面更顺手。
				//
				// 显示的值读当前这一路自己的房间记录，不读全局：同一个
				// 控件在切房间后必须立刻换成那一间的档位名。
				// 选项为空时整块不出现：按键在平台返回档位/线路之前只是
				// 一个带箭头的空壳。选项信号来自每帧投影，到了才建。
				ui.Show(func() bool { return a.pl().qOpts.Get() != "" }, func() {
					a.playerDropdown("清晰度", a.pl().qOpts.Get, a.pl().quality.Get,
						a.qualityFlag(), &a.QualityHover, a.PickQuality)
				})
				// 线路只列平台真实给出的节点：抖音这类没有多线路概念的平台
				// 整块不出现——网页端也没有「自动线路」这一项。
				ui.Show(func() bool { return a.pl().lOpts.Get() != "" }, func() {
					a.playerDropdown("线路", a.pl().lOpts.Get, a.pl().line.Get,
						a.lineFlag(), &a.LineHover, a.pickLine)
				})

				// 弹幕组：开关 / 设置 / 屏蔽词；三颗和外层用同一个 gap，
				// 整条控制条只有一个节奏（12，窄屏 8）。
				ui.Row().Style(s.Gap(m.rightGap), s.Align(s.Center)).Children(func() {
					a.danmuToggleButton()
					a.danmuSettingsButton()
					a.danmuFilterButton()
				})

				// 小窗播放：真开一个独立的置顶小窗，不是换张图标了事
				a.playerIconLive(func() *ui.SVG { return iconPip }, playerIconSize, func() bool { return a.pl().mini.Get() }, func() string {
					if a.pl().mini.Get() {
						return "退出小窗"
					}
					return "小窗播放"
				}, a.togglePip)

				// 窗口全屏：铺满应用窗口、任务栏仍可见。
				// 和右边的系统全屏是两件事，但两者互斥：进来一个就退掉另一个，
				// 收尾统一走 toggleWinFull / toggleFullscreen。
				//
				// 图标是成对的：进 Maximize（四角外扩）、退 Minimize（四角收拢）。
				// 原来退出态借用了系统全屏的 Minimize2，两颗按钮全屏时长得一样。
				a.playerIconLive(func() *ui.SVG {
					if a.pl().winFull.Get() {
						return iconWinShrink
					}
					return iconWinFull
				}, playerIconSize, func() bool { return a.pl().winFull.Get() }, func() string {
					if a.pl().winFull.Get() {
						return "退出窗口全屏"
					}
					return "窗口全屏"
				}, a.toggleWinFull)

				a.playerIconLive(func() *ui.SVG {
					if a.pl().sysFull.Get() {
						return iconMinimize2
					}
					return iconFullscreen
				}, playerIconSize, func() bool { return a.pl().sysFull.Get() }, func() string {
					if a.pl().sysFull.Get() {
						return "退出全屏"
					}
					return "全屏"
				}, a.toggleFullscreen)
			})
		})
	})
}

// 控制条图标按「墨迹高度」对齐，不是按字号。
//
// playerIconSize 是控制条图标的字号，只有这一档。
//
// 字形之间的墨迹差异已经在图标层解决了（见 icons.go 的 fitIcon）：每颗
// 都归一到同一个墨迹高度和同一个描边粗细，所以这里给同一个字号就够。
// 以前这里是 24 / 26 两档，靠给矮字形放大字号来补齐墨迹——代价是描边
// 跟着粗 10%，一排里粗细不齐，而且换图标就得重量一次。
//
// 24 → 21：描边在 icons.go 已经压到光栅器的下限（1.7，再往下画出来一样），
// 想让这一排轻一点只能动绝对尺寸。
const playerIconSize float32 = 21

// playerIconHit 是控制条图标按钮的点击热区；观测墙用同一套按钮但缩到 24。
const playerIconHit float32 = 30

// controlMetrics 是控制条在当前窗口宽度下的尺寸。
//
// 控制条的尺寸分 @media (max-width: 1100px) / (max-width: 980px) 两档：
// 窄一档间距 12 收到 8、滑条 96 收 90；再窄一档滑条 72，
// 并且百分比整个让位，免得控制条被挤到换行。
type controlMetrics struct {
	leftGap, rightGap float32
	volumeW           float32
	iconSize          float32
	iconHit           float32
	showPercent       bool
}

func metricsFor(winW float32) controlMetrics {
	m := controlMetrics{
		leftGap: 12, rightGap: 12, volumeW: 96,
		iconSize: playerIconSize, iconHit: playerIconHit,
		showPercent: true,
	}
	switch {
	case winW <= 980:
		m.leftGap, m.rightGap = 8, 8
		m.volumeW, m.showPercent = 72, false
	case winW <= 1100:
		m.leftGap, m.rightGap = 8, 8
		m.volumeW = 90
	}
	return m
}

// volumeControl 是「静音键 + 滑条 + 百分比」这一组。
//
// 滑条没有拖动手柄：整条 18 高的热区都能按，按下即跳到该位置并开始拖动。
// 关键在于拖动不能靠 Pressed 判断——它要求指针仍在热区矩形内，一拖出去就断。
// Dragged 是 press 级的状态，指针离开元素后仍然为 true，用它判断「还按着」。
func (a *App) volumeControl(m controlMetrics) {
	a.volumeControlFor(m, "")
}

// volumeControlFor 是带名字的音量组：墙上 12 格各有一个，必须能分辨。
//
// 无障碍名同屏不能重名（AGENTS.md）。播放页只有一组，名字就用「静音」「音量」；
// 墙上要带上房间名，读屏和 mygo-automation 才点得准是哪一格。
func (a *App) volumeControlFor(m controlMetrics, name string) {
	suffix := ""
	if name != "" {
		suffix = " " + name
	}
	// 音量条这一组的值全部来自信号：静音键图标、滑条宽度、百分比数字
	// 都跟着同一个 volume 走，键盘、滚轮、拖动三条路改的都是它。
	volume := a.pl().volume
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(0, 0, 0, 6)).Children(func() {
		a.iconBtnSizedLive(func() *ui.SVG {
			switch {
			case volume.Get() <= 0:
				return iconVolumeMute
			case volume.Get() > 0.5:
				return iconVolumeHigh
			}
			return iconVolumeLow
		}, m.iconSize, m.iconHit, nil, func() string {
			if volume.Get() <= 0 {
				return "取消静音" + suffix
			}
			return "静音" + suffix
		}, a.toggleMute)

		// 音量条是**滑块**，不是一块会发光的装饰：读屏要念得出当前值，
		// 也要知道方向键可以调。只挂 Label 的话，无障碍树里 role 是普通
		// 分组、value 是空字符串——读屏只会说「音量」，念不出 60%，
		// 而得靠屏幕上那个 "60%" 文本去猜。MyGo 的写法是
		// Role(RoleSlider) + Range，后者进 aria-valuemin/valuemax/valuenow
		// （third_party/mygo/ui/access.go:998）。
		hot := ui.Box().Style(s.Width(m.volumeW), s.Height(18), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label("音量"+suffix).
			Role(ui.RoleSlider).
			Range(0, 100, func() float64 { return math.Round(float64(volume.Get()) * 100) }).
			Step(volumeKeyStep * 100).
			Focusable()
		// 读屏的「增大/减小」（AccessIncrement/Decrement）在 MyGo 里被换成
		// 方向键交给这个元素（third_party/mygo/ui/access.go:1240），Tab 也能
		// 停在这儿。两条路都得有人接，否则滑块只是"读得出、调不动"。
		hot.OnShortcut(0, ui.KeyLeft, func() {
			a.setVolume(max(0, a.focusVolume()-volumeKeyStep))
		})
		hot.OnShortcut(0, ui.KeyRight, func() {
			a.setVolume(min(1, a.focusVolume()+volumeKeyStep))
		})
		// 悬停在音量条上滚轮调音量。挂在这条热区上而不是控制条或画面：
		// MyGo 的滚轮按指针位置找接收者，只有指针真在这 18px 高的一条上
		// 才收得到，所以「悬停才生效」是结构保证的。
		hot.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY == 0 {
				return false
			}
			a.wheelVolume(ev.DY)
			return true
		})
		// 拖动：按下即跳到该位置并开始跟手，直到松开或系统取消。1.0 的
		// OnPointer 把按下后的移动都送到被按的那个元素上（X 是盒子内坐标，
		// 拖出热区也照样收得到），所以这里不需要「还按着吗」的额外判据。
		drag := a.ensureVolumeDrag()
		hot.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 && ev.Kind != ui.PointerCancel {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				drag.Set(true)
				// 拖动是按位置取绝对值，攒下的滚轮余量再留着就会在松手后
				// 突然多跳 1%，这里清掉
				a.volumeWheelAccum = 0
				a.setVolumeFromX(ev.X, m.volumeW)
			case ui.PointerMove:
				if drag.Get() {
					a.setVolumeFromX(ev.X, m.volumeW)
				}
			case ui.PointerRelease, ui.PointerCancel:
				drag.Set(false)
			}
		})

		// .slider.active .rail：hover 或拖动时轨道 4 → 6、底色 18% → 26%
		hot.Group()
		hot.Children(func() {
			track := ui.Box().Style(s.Width(m.volumeW), s.Height(4), s.Radius(999), s.Background(theme.MediaTrack))
			// 拖动是状态（信号），悬停是样式层（GroupHover）：两个来源、
			// 同一个结果。轨道比 hot 的 18 高热区矮得多，用 GroupHover 跟
			// 整个热区，指针落在轨道上下也算经过。
			track.Style(s.When(func() bool { return drag.Get() }, s.Height(6), s.Background(theme.MediaTrackFill)))
			track.Style(s.GroupHover(s.Height(6), s.Background(theme.MediaTrackFill)))
			track.Children(func() {
				// 填充用强调色，而且必须是**墨面那一支**（AccentOnInk）。
				//
				// 控制条是恒定暗面：直接放 theme.Accent，浅色主题里那条就是
				// 墨白·日 / 纸·日 的近黑强调色，压在墨玻璃上等于没画。
				// AccentOnInk 是 palette.go 对 IslandInk 推导的同族强调色——
				// 深色主题下它就是 Accent 本身，浅色主题下翻成亮的那一支。
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0),
					s.Width(func() float32 { return m.volumeW * volume.Get() }), s.Radius(999), s.Background(theme.AccentOnInk))
			})
		})

		if m.showPercent {
			ui.Text(func() string { return fmt.Sprintf("%d%%", int(volume.Get()*100+0.5)) }).
				Style(s.FontSize(theme.TextXS), s.TextColor(theme.MediaTextDim), s.FontFeatures("tnum"), s.Width(36), s.TextAlign(s.End))
		}
	})
}

// setVolumeFromX 把热区里的 X 折算成音量：取整到 1%，既不抖、百分比数字
// 也稳。
func (a *App) setVolumeFromX(x, width float32) {
	if width <= 0 {
		return
	}
	v := min(1, max(0, x/width))
	v = float32(math.Round(float64(v)*100)) / 100
	if v != a.focusVolume() {
		a.setVolume(v)
	}
}

// playerDropdown 是控制台里的清晰度 / 线路下拉。
//
// 下拉面板：触发条 30 高，菜单在按钮**上方**（bottom 44），
// 圆角 14、玻璃底 rgba(16,19,28,.82)、1px 白 12% 描边，
// 选项 8×12 padding、13px，选中项 accent 字 + accent 24% 底 + 勾。
// hoverClose 是 hover 触发浮层的关门计时。
//
// 清晰度和线路两个下拉是 onMouseEnter 打开、
// onMouseLeave 排一个 220ms 的定时器关闭，指针从按钮移到面板上会 cancelClose。
// MyGo 没有可取消的定时器，就记「最后一次确认离开」的时刻：按钮和面板
// 都不 hover 时开始计时，到点后的第一帧关门。
//
// suppress 处理「点一下关掉」：指针还停在按钮上时，每帧的 hover 会立刻
// 又把它打开，所以关掉之后要等指针先离开才允许 hover 再开。
type hoverClose struct {
	hovering bool // 指针此刻在触发条或它的面板上
	suppress bool // 刚点一下关掉：指针还在上面，别让 hover 立刻又开
}

// 关门计时是 window.setTimeout(..., 220)。
const hoverCloseDelay = 220 * time.Millisecond

// enter 是指针进来的那一半：压着的话（刚点关）就先不响。
//
// open 统一走 openFlag.Set，同值不写且不建视图的读者读同一枚信号。
func (h *hoverClose) enter(open *openFlag) {
	h.hovering = true
	if !h.suppress {
		open.Set(true)
	}
}

// leave 是指针离开：排一个 hoverCloseDelay 后的关门。
//
// 到点再确认一次 hovering——指针可能已经绕回来了，那时候不能关。
// 计时走 c.After，Tester 的 Advance 会把它推到点上，测试推得动时间。
func (h *hoverClose) leave(open *openFlag) {
	h.hovering, h.suppress = false, false
	if !open.Value() {
		return
	}
	ui.Current().After(hoverCloseDelay, func() {
		if !h.hovering {
			open.Set(false)
		}
	})
}

// click 是触发条被点下的处理：开着就关（并压住 hover 重开），
// 关着就开——点一下就是 toggle。
func (h *hoverClose) click(open *openFlag) {
	if open.Value() {
		open.Set(false)
		h.suppress = true
		return
	}
	open.Set(true)
}

// playerDropdown 是控制条上的清晰度 / 线路下拉。
//
// options 是一列选项（"\x00" 连接的可比较键），value 是当前选中的名字：
// 两个都给函数，因为选项要到平台的流信息回来才有，而选中的值会随切房间变。
//
// onPick 在选中一项之后调用：值和菜单的关闭在本函数里完成，但「选中之后
// 要做什么」是调用方的事（换清晰度要重起一路流，换线路要重新取流）。
func (a *App) playerDropdown(label string, options func() string, value func() string, open *openFlag, h *hoverClose, onPick func(string)) {
	sig := open.Signal()
	// 触发条：gap 6、左右各 6 的 padding、12px 白字，
	// 没有底色也没有圆角，hover / 展开时只是把字提亮到纯白。
	btn := ui.Row().Style(s.Height(30), s.Padding(0, 6, 0, 6), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer)).Label(label)
	btn.OnClick(func() { h.click(open) })
	// hover 打开、离开排一个 220ms 关门：原来靠每帧问 btn.Hovered()，
	// 1.0 里指针状态是样式层的事，视图读不到，所以由事件写进信号。
	btn.OnHover(func(in bool) {
		if in {
			h.enter(open)
		} else {
			h.leave(open)
		}
	})
	// 展开或悬停时字提到纯白：展开是信号，悬停是样式层，两档先后合并。
	ink := func() s.Color {
		if sig.Get() {
			return playerIconOn
		}
		return playerIcon
	}
	inkAttrs := s.Of(s.TextColor(ink), s.Hover(s.TextColor(playerIconOn)), inkFade())
	btn.Style(inkAttrs)
	// 箭头跟着展开转 180°。
	caret := ui.AnimateTo(func() float32 {
		if sig.Get() {
			return 180
		}
		return 0
	}, theme.Chrome())
	btn.Children(func() {
		// 颜色继承按钮的 TextColor / Hover：子元素另设 TextColor 会把
		// 父级的 hover 提亮盖掉。
		ui.Text(value).Style(s.FontSize(theme.TextXS))
		ui.Icon(iconChevron).Style(s.FontSize(12), s.Rotate(caret.Get))
	})

	ui.PopoverBase(btn, sig, func(panel ui.Element) {
		// 下拉面板是 min-width: 130px，不是固定宽：档位名带「1080P 原画」
		// 这种前缀，写死 130 会把「自动（720P 超清）」挤成两行。
		panel.Style(s.MinWidth(130), s.Padding(10, 12, 10, 12), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(theme.MediaHair),
			s.Shadow(s.BoxShadow{X: 0, Y: 18, Blur: 36, Spread: 0, Color: theme.MediaShadow}),
			s.Margin(0, 0, 8, 0))
		panel = mediaPanel(panel)
		// 指针从按钮滑进面板时要撑住开关，否则菜单会从手底下消失。
		panel.OnHover(func(in bool) {
			if in {
				h.enter(open)
			} else {
				h.leave(open)
			}
		})
		// 面板内容的读法：打开的那一刻取一次选项和选中的值。面板每次打开
		// 都重建，所以「换房间之后打开的是新那一间的档位」是结构保证的。
		opts := optList(options())
		cur := value()
		panel.Children(func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				for _, opt := range opts {
					a.playerDropdownItem(opt, cur, open, onPick)
				}
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 8})
}

func (a *App) playerDropdownItem(opt string, value string, open *openFlag, onPick func(string)) {
	active := opt == value
	// --player-accent-strong = color-mix(in srgb, accent 24%, transparent)
	// 注意用 Alpha 而不是 Mix(Transparent)：后者逐通道插值，会把 RGB 一起
	// 压到 24%，选中底色变成一块发黑的东西。
	strong := func() s.Color { return colorNow(theme.Accent).Alpha(0.24) }

	row := ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12, 8, 12), s.Gap(12), s.Radius(8), s.Align(s.Center), s.Cursor(s.CursorPointer)).Label("选项:" + opt)
	// 选中和悬停用同一块底，但都要过渡：瞬间跳会和面板的淡入不同步。
	if active {
		row.Style(s.Background(strong))
	} else {
		row.Style(hoverFill(strong))
	}
	row.OnClick(func() {
		// 选中值写进房间记录（由 onPick 完成），这里只负责收起面板：
		// 组件不再持有一份自己的值，免得和模型里的那一份对不上。
		open.Set(false)
		if onPick != nil {
			onPick(opt)
		}
	})
	row.Children(func() {
		col := func() s.Color { return theme.MediaTextBody }
		if active {
			col = theme.Accent
		}
		ui.Text(opt).Style(s.FontSize(theme.TextSM), s.TextColor(col), s.NoWrap(true))
		// 弹性空间交给空 Box，不能让文本自己 Grow：MyGo 的 Grow 从 0
		// 尺寸起步、允许缩到内容宽度以下，最宽的那项（「自动（720P 超清）」）
		// 会被压成两行。
		ui.Box().Style(s.Grow(1))
		if active {
			ui.Icon(iconCheck).Style(s.FontSize(12), s.TextColor(theme.Accent))
		}
	})
}

// playerIconBtn 是控制台里的一枚图标按钮：30×30 热区，没有底色也没有圆角，
// 只靠颜色变化表达 hover / 激活——加方块底会让控制条看起来碎。
//
// size 是图标字号。label 就是 aria-label：既是无障碍名，也让自动化
// 能按名字点到这颗按钮——自绘 Box 不进无障碍树，没有 Label 就只能靠坐标猜。
func (a *App) playerIconBtn(ico *ui.SVG, size float32, active bool, label string, on func()) {
	a.playerIconLive(func() *ui.SVG { return ico }, size, nil, func() string { return label }, on)
}

// playerIconLive 是同一颗按钮的「跟着状态变」版本：图标、激活态、无障碍名
// 都可以是函数，界面每次读都拿到当前值。
//
// active 为 nil 表示这颗按钮没有激活态（图标只随 hover 变白）。
func (a *App) playerIconLive(ico func() *ui.SVG, size float32, active func() bool, label func() string, on func()) {
	a.iconBtnSizedLive(ico, size, playerIconHit, active, label, on)
}

// iconBtnSized 是同一颗图标按钮的可缩放版本（固定图标）。
//
// 热区和字号一起给：观测墙的一格只有三百来像素宽，播放页的 30 热区 +
// 24 图标会把整格塞满，那边按 24 / 16 画。
func (a *App) iconBtnSized(ico *ui.SVG, size, hit float32, active bool, label string, on func()) {
	a.iconBtnSizedLive(func() *ui.SVG { return ico }, size, hit, nil, func() string { return label }, on)
}

// iconBtnSizedLive 是上面两条的唯一实现。
func (a *App) iconBtnSizedLive(ico func() *ui.SVG, size, hit float32, active func() bool, label func() string, on func()) {
	btn := ui.Box().Style(s.Width(hit), s.Height(hit), s.Radius(hit/2), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label(label)
	btn.OnClick(func() {
		on()
	})
	btn.Group()
	// 三态颜色：激活走主题色、hover 纯白、其余常态。颜色挂在按钮上、
	// 图标继承——指针落在按钮热区的 3px 边上同样算经过；激活态压过悬停，
	// hover 不提亮（和升级前 playerIconColor 一致）。
	if active != nil {
		btn.Style(s.Dynamic(func() s.Attr {
			if active() {
				return s.TextColor(colorNow(theme.Accent))
			}
			return s.Of(s.TextColor(playerIcon), s.Hover(s.TextColor(playerIconOn)), inkFade())
		}))
	} else {
		btn.Style(s.Of(s.TextColor(playerIcon), s.Hover(s.TextColor(playerIconOn)), inkFade()))
	}
	btn.Children(func() {
		ui.Icon(ico).Style(s.FontSize(size))
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Radius(hit/2), s.Background(s.Transparent),
			s.GroupPressed(s.Background(theme.Black.Alpha(pressDimAlpha)))).PassThrough(true)
	})
}

// 滚轮调音量的灵敏度：一格滚轮（Windows 默认 3 行 × 33 DIP ≈ 100 DIP）5%，
// 触控板的精确滚动按同一比例折算成更细的步进。
const volumeWheelPerDIP = 0.0005

// volumeKeyStep 是方向键和读屏「增大/减小」跨一步的音量：和滚轮一格一致（5%）。
// 滑块的无障碍步长（aria-valuetext 的 step）也用它，读屏念的步进和实际步进
// 必须是同一个数，否则读屏说"涨了 1%"而实际涨了 5%。
const volumeKeyStep = 0.05

// wheelVolume 把滚轮位移折算成音量，余量攒着下一次用。
//
// 上滚（DY 为负）变大、下滚变小；1% 取整和拖动那条路径一致，
// 这样百分比数字不会在滑行的每一帧乱跳。取整会丢掉不足 1% 的部分，
// 而触控板一次只推几 DIP，直接丢就永远不动——所以余量记在
// volumeWheelAccum 上，攒够一档才落到 Volume。
func (a *App) wheelVolume(dy float32) {
	target := min(1, max(0, a.focusVolume()+a.volumeWheelAccum-dy*volumeWheelPerDIP))
	next := float32(math.Round(float64(target)*100)) / 100
	a.volumeWheelAccum = target - next
	if next == a.focusVolume() {
		return
	}
	a.setVolume(next)
}
