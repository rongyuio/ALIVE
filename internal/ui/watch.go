package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/images"
	"alive/internal/theme"
	"alive/internal/watch"
)

// 激活绿点的几何。直径 10 和灵动岛上那颗保持一致；离格子边 12——间距
// 令牌里的一档，也正好落在 12 的格子圆角内侧，不贴视频井的裁切边。
const (
	watchLiveDotSize  float32 = 10
	watchLiveDotInset float32 = 12

	// 观测墙控制条的紧凑尺寸。一格只有三百来像素宽，播放页那套
	// 44 高玻璃条 + 30 热区 + 24 图标会占掉近半格，压在画面上很重。
	watchBarRowH   float32 = 34
	watchBarRadius float32 = 12
	watchIconSize  float32 = 16
	watchIconHit   float32 = 24
	watchVolumeW   float32 = 64
)

// watchWall 是「悲鸣观测」的内容层：把观测墙里的房间按 1–12 间铺满这一屏。
//
// 它不滚动，也不显示弹幕。每一格都是一个无弹幕的单直播间缩小版：全档取流、
// 静音、按格子物理像素呈现；单击切音频焦点，双击或点岛进播放页。
func (a *App) watchWall() {
	// 格子的矩形是**量出来的**：容器尺寸和「墙上有哪几间」都得先知道。
	// 两样都不能在建视图那一刻读死——
	//
	//   · 尺寸：第一帧的 Bounds 是零（布局还没跑），写死在这里就是一面空墙；
	//   · 房间表：信号（加、删、换位、导入都写 setWatchRooms），写死就是一面
	//     停在第一次进墙时的墙。
	//
	// 所以身份 = 尺寸 + 房间表代次（见 ensureWatchVer / bumpWatchRooms），
	// 宽度从信号读。尺寸落地那一帧墙就建出来，加一间房也当场生效。
	//
	// 容器就是被量的那一块：它必须在树里，才量得到尺寸、也才有地方挂瓦片。
	// 瓦片建在容器里的 DynamicOn 里（每次重跑只换这一层 group 的内容），
	// 空态也在同一层——建在回调外会一面墙叠一面墙，清空后也撤不掉。
	box := ui.Box().Key("watch-wall").Style(style.Grow(1), style.Overflow(style.Clip))
	size := box.Size()
	box.Children(func() {
		ui.DynamicOn(func() watchWallKey {
			s := size.Get()
			// 尺寸不进键：第一帧量到尺寸之后（sized 翻真）建一次格子；之后
			// 改窗口只重算矩形、位置尺寸走绑定，格子里的 Video 不拆不闪黑。
			return watchWallKey{
				n:     len(a.getWatchRooms()),
				ver:   a.watchVerNow(),
				sized: s.Width > 0 && s.Height > 0,
			}
		}, func(k watchWallKey) {
			// 键里带着房间数与房间表代次（watchWallKey），这里取当下值建一次。
			rooms := ui.Untrack(a.getWatchRooms)
			if len(rooms) == 0 {
				a.watchEmpty()
				return
			}
			if !k.sized {
				return
			}
			items := make([]watch.Item, len(rooms))
			for i, room := range rooms {
				items[i] = watch.Item{Key: watchKey(room), Aspect: watch.DefaultAspect}
			}
			layout := ui.NewMemoFunc(func() []watch.Rect {
				sz := size.Get()
				if sz.Width <= 0 || sz.Height <= 0 {
					return nil
				}
				return watch.Layout(items, sz.Width, sz.Height, theme.GridGap)
			}, func(x, y []watch.Rect) bool { return slices.Equal(x, y) })
			rectAt := func(i int) watch.Rect {
				rs := layout.Get()
				if i < len(rs) {
					return rs[i]
				}
				return watch.Rect{}
			}
			ui.WatchFunc(layout.Get, func(rs []watch.Rect, _ []watch.Rect) {
				if len(rs) != len(rooms) {
					return
				}
				rm := make(map[string]watch.Rect, len(rs))
				for i, r := range rs {
					rm[watchKey(rooms[i])] = r
				}
				a.watchShow(rm)
			}, func(x, y []watch.Rect) bool { return slices.Equal(x, y) })
			for i, room := range rooms {
				a.watchTile(room, func() watch.Rect { return rectAt(i) })
			}
			ui.Show(func() bool { return a.ensureWatchDragKey().Get() != "" }, func() {
				// 指针在哪一格是信号：这一层跟着它换编号，编号变了整层重画。
				ui.DynamicOn(a.ensureWatchOverKey().Get, func(overKey string) {
					for i, room := range rooms {
						a.watchDropZone(func() watch.Rect { return rectAt(i) }, i+1, watchKey(room) == overKey)
					}
				})
			})
		})
	})
}

// watchWallKey 是观测墙的身份：房间表代次 + 尺寸是否已经量到。
type watchWallKey struct {
	n     int
	ver   int64
	sized bool
}

// 观测墙统一 16:9 的格子比例。
//
// 墙上不按每一路源比例排版：平台声明值并不可靠（同一批 B 站房间会给出
// 4:3，实际是 16:9），混排会把一面墙切成高低不齐的几条。统一 16:9，视频
// 用 Contain 放进去：16:9 的流正好铺满，竖屏/4:3 左右留黑，不裁剪。
// 比例只有一个值，所以直接用 watch.DefaultAspect，没有 per-room 的入口——
// 留一个收 key 却忽略它的函数，只会让人以为"墙上按房间算比例"。

func watchTileLabel(s Streamer) string {
	return "观测:" + platformLabel(s.Platform) + " " + s.Name + " " + s.RoomID
}

// ensureWatchDragKey / ensureWatchOverKey 是墙上拖拽的两枚状态：
// 前者是正在拖的那一格身份，后者是「指针压在哪一格」。格子写，落点层读；
// 压暗只认自己的 key，不连累整面墙。
func (a *App) ensureWatchDragKey() *ui.Signal[string] {
	if a.watchDragKeySig == nil {
		a.watchDragKeySig = ui.NewSignal("")
	}
	return a.watchDragKeySig
}

func (a *App) ensureWatchOverKey() *ui.Signal[string] {
	if a.watchOverKeySig == nil {
		a.watchOverKeySig = ui.NewSignal("")
	}
	return a.watchOverKeySig
}

// watchTile 画一格。它是不是拖动源、指针压在哪一格，写进墙上那两枚信号。
func (a *App) watchTile(room Streamer, r func() watch.Rect) {
	key := watchKey(room)
	// 哪一格在出声住在焦点上，墙只建一次：读每帧投影的 wallActive，切焦点
	// 当场换绿点和 AccessSelected，不用重建整面墙。
	active := func() bool { return key == a.ensureSel().Get().wallActive }
	tile := ui.Box().Style(style.Position(style.Absolute),
		style.Left(func() float32 { return r().X }), style.Top(func() float32 { return r().Y }),
		style.Width(func() float32 { return r().W }), style.Height(func() float32 { return r().H }),
		style.Radius(theme.RadiusMD), style.Overflow(style.Clip), style.Background(theme.BgSecondary), style.Cursor(style.CursorPointer)).Focusable().
		// Role + AccessSelected：读屏要听得出「哪一格在响」。只靠那颗绿点，
		// 视觉用户在墙上一眼看见，读屏用户什么也拿不到。AccessSelected 只
		// 上报状态、不改外观（Selected 会把格子染成强调色）。
		Role(ui.RoleListItem).AccessSelected(active).
		Label(watchTileLabel(room))
	tile.Style(style.Shadow(func() style.BoxShadow {
		return style.BoxShadow{Y: 1, Color: colorNow(theme.TopLight), Inset: true}
	}))
	// 底栏的显隐：指针与键盘焦点各写一枚信号，读的地方只有一处。
	shown := ui.NewSignal(false)
	tile.OnHover(func(in bool) { shown.Set(in) })
	tile.OnFocus(func(in bool) {
		if in {
			shown.Set(true)
		}
	})
	tile.OnFocusLeave(func() { shown.Set(false) })
	// 这一格是"同一间房"在墙上的那一份：播放页的外壳凭同一个身份飞过来，
	// 画面从这块矩形长到整屏，而不是硬切（见 surface_motion.go）。
	//
	// 墙上的手势分两档：单击激活（换声音焦点，留在墙上），双击进播放页。
	//
	// 激活就是 watchActivate：绿点亮起、岛换成这一间、声音切过来，画面不动。
	// 双击走 watchOpenPlayer，它先保证这一间是焦点再打开播放页——两次单击
	// 落在两帧里时，第一下已经把焦点换好了，第二下只是打开。
	//
	// 键盘和读屏没有双击：Enter 与单击同义（激活），打开播放页走底栏的
	// 「放大观测」。双击是鼠标的快捷方式，不是唯一入口。
	// 单击 / 双击是同一个指针事件的点击数：一次按下只判一档。
	tile.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerRelease || ev.Button != 0 {
			return
		}
		if ev.Clicks >= 2 {
			a.watchOpenPlayer(room)
			return
		}
		a.watchActivate(room)
	})
	// 拖动与拖入写进墙的两枚信号：编号层读它们。
	dragKey := a.ensureWatchDragKey()
	over := a.ensureWatchOverKey()
	tile.Drag(key)
	tile.OnDragging(func(on bool) {
		if on {
			dragKey.Set(key)
			return
		}
		if dragKey.Peek() == key {
			dragKey.Set("")
		}
		over.Set("")
	})
	tile.OnDragOver(func(_ string, in bool) {
		if in {
			over.Set(key)
			return
		}
		// 离开这一格：只有压着的是自己才清，别把后面格子的高亮清掉。
		if over.Peek() == key {
			over.Set("")
		}
	})
	tile.OnDrop(func(v string, _ ui.Point) {
		if v != "" && v != key {
			a.watchSwap(v, key)
		}
	})
	// 拖起来的那一格让位：透明度压到 0.35，副本跟着指针走。
	tile.Style(style.When(func() bool { return dragKey.Get() == key }, style.Opacity(0.35)))
	// 同一个播放器一帧只有一处画它（videoOwnerOf）。过渡中「去的那一侧」
	// 才是 owner：进播放页时是舞台，回墙上时是格子。
	// 两边都画等于飞行元素是空的，舞台那边同时出现两份画面。
	//
	// 画面层只认身份：引擎 / 播放器指针、这一帧画面归不归格子。
	//
	// 加载、未开播、重连、缓冲这些**会话状态**不能进这个键：12 格真实取流
	// 时它们会连续变化，键一变 DynamicOn 就把整棵画面层拆掉重建，连
	// ui.Video 一起换新——每格每秒重建几次，画面和主线程都会被拖死。
	// 状态只进下面 watchState 自己的键。
	type tileMediaKey struct {
		owns           bool
		engine, player *ui.VideoPlayer
	}
	mediaKey := func() tileMediaKey {
		// 这枚信号只管“什么时候该重新算键”，不直接进键：会话每次重试都会
		// 换代，但引擎/播放器指针没变时画面层不该拆掉重建。
		a.ensureWatchSessVer().Get()
		owner := a.videoOwnerOf(key)
		owns := owner == videoTile
		engine := a.watchPlayer(key)
		var player *ui.VideoPlayer
		if owns {
			player = engine
		}
		return tileMediaKey{owns: owns, engine: engine, player: player}
	}
	// 状态层可以跟着会话对象换代：它只重建文字/封面提示，不碰 Video。
	type tileStateKey struct {
		owns   bool
		player *ui.VideoPlayer
		sess   *roomSession
	}
	stateKey := func() tileStateKey {
		a.ensureWatchSessVer().Get()
		owner := a.videoOwnerOf(key)
		owns := owner == videoTile
		engine := a.watchPlayer(key)
		var player *ui.VideoPlayer
		if owns {
			player = engine
		}
		return tileStateKey{owns: owns, player: player, sess: a.watch.sessions[key]}
	}
	tile.Children(func() {
		// 视频井、视频、封面都是绝对定位的图层，不参与流式布局。
		// 原来它们是三个 Fill 兄弟，MyGo 的 flex 收缩会把 100% 高度
		// 平分：井占上半截、封面只在下半截，未加载态就是黑+占位色两块。
		// 播放页的 stageFrame 也是绝对四边贴死，同一个理由。
		ui.DynamicOn(mediaKey, func(k tileMediaKey) {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(theme.IslandInk))
			if k.player != nil {
				ui.Video(k.player).
					Fit(ui.Contain).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
			}
			// 封面盖到首帧为止：Ready 是播放器的状态信号，Show 跟着它撤。
			ui.Show(func() bool { return k.player == nil || !k.player.Ready() }, func() {
				// connecting 看的是"这一格有没有引擎"，不是"这一格画不画它"：
				// 过渡中被舞台接管的格子仍然在接通中，只是那一帧的画面归舞台。
				a.watchCover(room, ui.Untrack(r), k.engine != nil)
			})
		})
		// 激活标记必须画在视频井之后：格子自己的 InsetShadow 在填充层里，
		// 被铺满整格的井盖住，屏幕上看不见。绿点按信号开关，切焦点当场来去。
		ui.Show(active, func() {
			a.watchLiveDot(key)
		})
		// 信息与控件收成一条底栏，遮罩就是它本身；常态不可见，hover 或
		// 键盘聚焦才露出来。墙上因此只剩画面和 active 那颗绿点。
		//
		// **常驻构建，不随 hover 增删**：底栏里有播放、重新加载、音量、「在墙上听」、
		// 放大、移出六个可点控件。只在 hover 时建，读屏用户就永远拿不到它们；
		// 指针扫过的那一瞬间元素树变化也会吞掉一次点击。MyGo 的写法是常驻 +
		// 透明 + `IgnoreInput(!可见)`（docs/ui/input.md「A button that shows while
		// its row is hovered」）。
		// 指针进来或这一格拿到焦点就露出来：两者共用同一条「有人在看」。
		// 键盘聚焦是引擎自己的状态，s.Hover 管不到，所以另立一枚信号，
		// tile.OnFocus 与根元素的 OnHover 都往里写。
		bar := a.watchBar(room, active, func() float32 { return r().W })
		bar.IgnoreInput(func() bool { return !shown.Get() })
		bar.Style(style.Opacity(func() float32 { return boolF(shown.Get()) }),
			ui.Animate(&ui.Transition{Animation: theme.Micro(), Opacity: true}))
		ui.DynamicOn(stateKey, func(k tileStateKey) {
			a.watchState(room, k.sess, k.player, k.owns)
		})
	})
}

// watchDropZone 是拖动格子时的落点提示：整格一层强调色底、居中一个大号序号。
//
// 每个候选格都画，编号就是松手后的位置——拖拽是交换，目标格拿到拖动项，
// 源格拿到目标项。这一层画在墙的层级上、所有格子之后：格子内部的标记会被
// 视频井盖住，墙层的兄弟节点才轮得到画在最上面。
//
// 指针下的目标格只把底色加重，不另加描边：MyGo 会把被拖格子的副本跟着
// 指针画在最上层，描边不是被副本盖掉，就是变成一圈游离在格子外的框。
func (a *App) watchDropZone(r func() watch.Rect, n int, over bool) {
	alpha := float32(0.16)
	if over {
		alpha = 0.34
	}
	zone := ui.Box().Style(style.Position(style.Absolute),
		style.Left(func() float32 { return r().X }), style.Top(func() float32 { return r().Y }),
		style.Width(func() float32 { return r().W }), style.Height(func() float32 { return r().H }),
		style.Radius(theme.RadiusMD), style.Background(func() style.Color { return colorNow(theme.Accent).Mix(style.Transparent, alpha) })).
		Label(fmt.Sprintf("第 %d 格", n)).
		IgnoreInput(true)
	zone.Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		// 序号本身就是名字，别让读屏把数字再读一遍。
		ui.Text(strconv.Itoa(n)).
			Style(style.FontSize(theme.Text2XL), style.FontWeight(700), style.TextColor(theme.MediaText), ui.TextShadow(0, 2, 8, theme.MediaShadowStrong)).
			AccessHidden(true)
	})
}

// watchLiveDot 是激活格的标记：左上角一颗会脉冲的绿点。
//
// 视觉语言照抄关注页和灵动岛：2px 绿环从 scale 0.75 扩到 1.85、透明度
// 0.9 → 0，2 秒一循环（livePulse），点本身常亮。墙上因此不需要第三种
// 「正在出声」的表达。
//
// 两个元素都 PassThrough：它们只是装饰，压在格子上不能吞掉激活/进播放页
// 的点击——否则左上角十几个像素会变成死区。
func (a *App) watchLiveDot(key string) {
	c := ui.Current()
	dotKey := "watch-live-" + key
	ringSize := watchLiveDotSize + 4
	// 环比点宽 2，保持同心：两边各外扩 2。
	ringInset := watchLiveDotInset - (ringSize-watchLiveDotSize)/2

	ring := ui.Box().Key(dotKey+"-ring").Style(style.Position(style.Absolute), style.Left(ringInset), style.Top(ringInset), style.Width(ringSize), style.Height(ringSize), style.Radius(theme.RadiusFull), style.BorderWidth(2), style.BorderColor(theme.StatusOnline)).PassThrough(true)
	if ui.Untrack(c.Preferences).ReduceMotion {
		// reduced motion 下不脉冲，只留静态绿点
		ring.Style(style.Opacity(0))
	} else {
		// 相位仍由 Loop 推进，值在样式闭包里取：scale 与 alpha 同一支循环。
		pulse := ui.Loop(2*time.Second, ui.Linear)
		ring.Style(style.Origin(.5, .5),
			style.ScaleX(func() float32 { sc, _ := livePulse(pulse.Get()); return sc }),
			style.ScaleY(func() float32 { sc, _ := livePulse(pulse.Get()); return sc }),
			style.Opacity(func() float32 { _, al := livePulse(pulse.Get()); return al }))
	}

	// 深色描边把绿点从亮画面上「抠」出来，和关注页那颗是同一套做法。
	ui.Box().Key(dotKey).Style(style.Position(style.Absolute), style.Left(watchLiveDotInset), style.Top(watchLiveDotInset), style.Width(watchLiveDotSize), style.Height(watchLiveDotSize), style.Radius(watchLiveDotSize/2), style.Background(theme.StatusOnline), style.BorderWidth(2), style.BorderColor(theme.OverlayInk)).
		PassThrough(true)
}

// watchCover 是没有画面时的底：真封面（可裁）或首页卡片同款占位。
//
// 每层都绝对铺满整格：和视频井一样不能走流式 Fill，否则会被平分。
func (a *App) watchCover(room Streamer, r watch.Rect, connecting bool) {
	if src := images.Image(room.CoverURL, r.W); src != nil {
		ui.Image(images.At(src)).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	} else {
		// 和首页卡片同一套占位（coverArt）：中性底 + 中心柔光。
		// 原来按房间色相画色块，冷启动缓存里还没有封面时整面墙先亮一片绿，
		// 和真封面的质感完全对不上。
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
			coverArt(r.W, r.H)
		})
	}
	if connecting {
		// 有播放器但还没首帧：只压一层很淡的暗，不挡住“正在接通”的提示。
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(theme.MediaScrimSoft))
	}
}

// watchBar 是格子唯一的叠层：底栏、遮罩、信息、控件是一块。
//
// 第一行：品牌色平台胶囊 + 主播名 + 标题。
// 第二行：直接复用播放页控制台的结构——44 高玻璃条、左侧播放/刷新/音量，
// 右侧放大/移出。弹幕、清晰度、线路、小窗、两种全屏都精简掉。
// 只有 hover / 键盘聚焦时构建。
func (a *App) watchBar(room Streamer, active func() bool, w func() float32) ui.Element {
	bar := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(84), style.Background(theme.MediaScrimTile), style.Padding(6, 10, 6, 10))
	bar.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(4), style.Justify(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Box().Style(style.Height(20), style.Padding(0, 8, 0, 8), style.Radius(theme.RadiusFull), style.Background(platformBrand(room.Platform)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text(platformLabel(room.Platform)).
						Style(style.FontSize(theme.Text2XS), style.FontWeight(600), style.TextColor(theme.IslandInk), style.SingleLine(true))
				})
				ui.Text(room.Name).Style(style.FontSize(theme.TextSM), style.FontWeight(600), style.TextColor(theme.MediaText), style.SingleLine(true))
				title := room.Title
				if title == "" {
					title = "暂无直播标题"
				}
				ui.Box().Style(style.Grow(1), style.Overflow(style.Clip)).Children(func() {
					ui.Text(title).Style(style.FontSize(theme.Text2XS), style.TextColor(theme.MediaTextDim), style.SingleLine(true))
				})
			})
			a.watchControlBar(room, active, w)
		})
	})
	return bar
}

// watchControlBar 是播放页 playerControls 的精简版。
//
// 玻璃条比播放页小一档：34 高、12 圆角、24 热区 + 16 图标、音量条 64。
// 结构和左右两组不变，只是去掉弹幕组、清晰度/线路下拉、小窗和两种全屏，
// 右边只留放大和移出。
func (a *App) watchControlBar(room Streamer, active func() bool, w func() float32) {
	// 格子宽度随窗口变，底栏只在跨过尺寸档位时重建（宽/中/窄三档），
	// 同档内不重挂，拖动窗口时按钮和音量滑条不闪。
	ui.DynamicOn(func() int { return watchBarTier(w()) }, func(int) {
		a.watchControlBarBody(room, active, watchBarSizeFor(ui.Untrack(w)))
	})
}

func watchBarTier(w float32) int {
	switch {
	case w >= 520:
		return 2
	case w >= 300:
		return 1
	default:
		return 0
	}
}

func (a *App) watchControlBarBody(room Streamer, active func() bool, s watchBarSize) {
	c := ui.Current()
	m := s.controls
	bar := ui.Row().Style(style.Height(s.rowH), style.Padding(s.padY, s.padX, s.padY, s.padX), style.Radius(s.radius), style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(playerBarBorder), style.Align(style.Center))
	if ui.Untrack(c.Preferences).ReduceTransparency {
		bar.Style(style.Background(playerBarBg))
	} else {
		bar.Material(glass.Glass{Style: glass.Regular, Tint: playerBarBg})
	}
	bar.Style(style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -20, Color: theme.MediaShadowStrong})).Style(style.Shadow(func() style.BoxShadow {
		return style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1, Color: colorNow(theme.TopLight), Inset: true}
	}))

	bar.Children(func() {
		// 左：播放 / 重新加载 / 音量（音量带滑条和百分比）。
		// 播放/暂停切的是这一格自己的播放状态，不改变 active、不换台。
		// 音量仍是单直播间那条全局音量；刷新只重载这一格。
		ui.Row().Style(style.Gap(m.leftGap), style.Align(style.Center)).Children(func() {
			key := watchKey(room)
			// 播放态是活的：焦点切换或播放器起停，图标与文案都跟着换。
			// 聚焦格读每帧投影的 pl().playing；其余格读墙上播放态指纹。
			playing := func() bool {
				if active() {
					return a.pl().playing.Get()
				}
				_ = a.ensureSel().Get().wallPlaying
				if s := a.watch.sessions[key]; s != nil && s.player != nil {
					return s.player.Playing()
				}
				return false
			}
			a.iconBtnSizedLive(func() *ui.SVG {
				if playing() {
					return iconPause
				}
				return iconPlay
			}, m.iconSize, m.iconHit, nil, func() string {
				if playing() {
					return "暂停"
				}
				return "播放"
			}, func() {
				if active() {
					a.togglePlayback()
					return
				}
				s := a.watch.sessions[key]
				if s == nil || s.player == nil {
					return
				}
				if s.player.Playing() {
					s.player.Pause()
				} else {
					s.player.Play()
				}
			})
			a.iconBtnSized(iconSync, m.iconSize, m.iconHit, false, "重新加载", func() {
				// active 不一定在播放页上：取流中 / 未开播的 active 只有墙上
				// 这一份会话。watchReload 自己分播放页和墙上两条路。
				a.watchReload(room)
			})
			ui.Show(active, func() {
				a.volumeControlFor(m, room.Name)
			}, func() {
				a.watchTileAudio(m, room)
			})
		})

		ui.Box().Style(style.Grow(1))

		// 右：放大 / 移出。放大就是进播放页，移出就是离开观测墙。
		ui.Row().Style(style.Gap(m.rightGap), style.Align(style.Center)).Children(func() {
			a.iconBtnSized(iconFullscreen, m.iconSize, m.iconHit, false, "放大观测 "+room.Name, func() {
				a.watchOpenPlayer(room)
			})
			a.iconBtnSized(iconX, m.iconSize, m.iconHit, false, "移出观测 "+room.Name, func() {
				a.watchRemove(room)
			})
		})
	})
}

// watchBarSize 是格子里控制条的一档尺寸。
//
// 播放页那套（44 高 / 30 热区 / 24 图标 / 96 滑条）只在格子够大时沿用；
// 12 格时一格只有三百来像素宽，同样的条子会占掉近半格，压得画面透不过气。
type watchBarSize struct {
	rowH, radius, padY, padX float32
	controls                 controlMetrics
}

func watchBarSizeFor(w float32) watchBarSize {
	switch {
	case w >= 520:
		return watchBarSize{
			rowH: 44, radius: 16, padY: 7, padX: 14,
			controls: controlMetrics{
				leftGap: 12, rightGap: 12, volumeW: 96, showPercent: true,
				iconSize: playerIconSize, iconHit: playerIconHit,
			},
		}
	case w >= 300:
		return watchBarSize{
			rowH: watchBarRowH, radius: watchBarRadius, padY: 4, padX: 8,
			controls: controlMetrics{
				leftGap: 6, rightGap: 6, volumeW: watchVolumeW, showPercent: true,
				iconSize: watchIconSize, iconHit: watchIconHit,
			},
		}
	default:
		// 再窄一档：百分比让位、滑条收到 40，否则左组会顶到右组，
		// 放大和移出被挤出格。
		return watchBarSize{
			rowH: watchBarRowH, radius: watchBarRadius, padY: 4, padX: 8,
			controls: controlMetrics{
				leftGap: 4, rightGap: 4, volumeW: 40, showPercent: false,
				iconSize: watchIconSize, iconHit: watchIconHit,
			},
		}
	}
}

// watchWheelStep 把一次滚轮位移折算成音量增量，取整到 1%。
//
// 和播放页那条 wheelVolume 同一个灵敏度，但没有跨帧余量：墙上每格各存一份
// 值，余量要么得按格存一份状态，要么就在一次事件里算完。触控板一次只推
// 几 DIP，取整之后会掉成 0——所以不足 1% 时按 1% 走，宁可稍快也不卡住。
func watchWheelStep(dy float32) float32 {
	step := -dy * volumeWheelPerDIP
	rounded := float32(math.Round(float64(step)*100)) / 100
	if rounded == 0 {
		if step > 0 {
			return 0.01
		}
		if step < 0 {
			return -0.01
		}
	}
	return rounded
}

// watchTileAudio 是非 active 格音量组的全部内容：一个"在墙上听"的键，加一条
// 只改这格记住的值的滑条。
//
// 以前这里是一个"取消静音"的静音图标：点它等于激活这一格，也就是换掉整个
// 声音焦点。那是墙格上唯一能把语义说清楚的控件，却藏在 hover 里、名字还
// 指向了错误的东西（这一格从来没被静音过，它只是没在出声）。
//
// 现在它就叫"在墙上听"——唯一一个只换声音、不进播放页的入口。滑条和滚轮
// 不再激活这一格：调预览格的音量，改的就只是那一格记下的数。
func (a *App) watchTileAudio(m controlMetrics, room Streamer) {
	key := watchKey(room)
	// 这一格的音量是普通字段（滚轮 / 按下 / 导入只改数），界面跟它靠体积表
	// 的代次信号订阅。**不要把音量值放进 DynamicOn 的键**：值一变就整条
	// 重挂，按下正在拖动的滑条元素当场销毁，手就断了。值走样式绑定，
	// 元素身份不动。
	volVer := a.ensureWatchVolumes()
	volume := func() float32 {
		volVer.Get()
		return a.watchVolume(key)
	}
	ui.Row().Style(style.Gap(m.leftGap), style.Align(style.Center)).Children(func() {
		a.iconBtnSized(iconVolumeMute, m.iconSize, m.iconHit, false,
			"在墙上听 "+room.Name, func() {
				a.watchActivate(room)
			})
		hot := ui.Box().Style(style.Width(m.volumeW), style.Height(18), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("音量 " + room.Name)
		hot.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY == 0 {
				return false
			}
			// 滚轮走同一套 1% 取整，但只落在这一格自己的值上。
			// watchWheelStep 返回的是音量增量（上滚为负、下滚为正，与播放页
			// 的 `volume - dy*k` 同一套）；所以这里是「加增量」。以前写成
			// `volume - watchWheelStep` 等于取负两次，上滚变小、下滚变大。
			//
			// 读的是**此刻**的值，不是建这一帧时抓到的 volume：一帧里可能积了
			// 好几个滚轮事件，它们都从同一个快照起算的话，只有最后一个落地。
			a.setTileVolume(room, a.watchVolume(key)+watchWheelStep(ev.DY))
			return true
		})
		// 点哪儿就设到哪儿：按下事件里的 X 就是这个盒子里的坐标。
		hot.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress || ev.Button != 0 {
				return
			}
			v := min(1, max(0, ev.X/m.volumeW))
			a.setTileVolume(room, float32(math.Round(float64(v)*100))/100)
		})
		hot.Children(func() {
			track := ui.Box().Style(style.Width(m.volumeW), style.Height(4), style.Radius(999), style.Background(theme.MediaTrack))
			track.Children(func() {
				// 暗一档的 accent：这格设了这个音量，但现在没在响。音量 0
				// 时宽度就是 0，不用另外分支。
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(func() float32 { return m.volumeW * volume() }), style.Radius(999), style.Background(func() style.Color { return colorNow(theme.Accent).Mix(style.Transparent, 0.45) }))
			})
		})
		if m.showPercent {
			// 玻璃条是恒定暗面，不能用跟配色走的 TextSecondary：
			// 浅色主题里那是深墨，数字直接消失。
			ui.Text(func() string { return fmt.Sprintf("%d%%", int(volume()*100+0.5)) }).
				Style(style.FontSize(theme.TextXS), style.TextColor(theme.MediaTextDim), style.FontFeatures("tnum"), style.Width(36), style.TextAlign(style.End))
		}
	})
}

// platformBrand 是平台胶囊的底色；认不出来的平台退到中性填充。
func platformBrand(id string) func() style.Color {
	switch id {
	case "bilibili":
		return func() style.Color { return theme.BrandBilibili }
	case "douyu":
		return func() style.Color { return theme.BrandDouyu }
	case "huya":
		return func() style.Color { return theme.BrandHuya }
	case "douyin":
		return func() style.Color { return theme.BrandDouyin }
	}
	return theme.FillTertiary
}

// watchState 画格子的状态提示。
//
// 加载态直接复用播放页的整块遮罩、30px spinner 和同一句文案，不再自己画
// 小胶囊；未开播/失败才是顶部的小提示。
//
// ownsVideo 是「这一帧这一格自己画着画面」。过渡中画面归舞台时，
// player 是 nil 而 sess 还带着一个活的播放器——那时既不该报「正在拉取
// 直播流」，也不该报「缓冲中…」：那一格此刻没有在画，报任何一条都是假的。
func (a *App) watchState(room Streamer, sess *roomSession, player *ui.VideoPlayer, ownsVideo bool) {
	// 提示读的是播放器的两个活值（失败没、首帧到没），而这一块要跟着它们
	// 换：把判据放进 DynamicOn 的键里，键变就只重建这一条提示。
	type stateKey struct {
		failed, ready, blank  bool
		sess                  *roomSession
		loading, offline      bool
		reconnecting, stalled bool
		err                   string
	}
	ui.DynamicOn(func() stateKey {
		// 会话的 loading / offline / err 是普通字段：读一次每帧投影的版本信号，
		// 否则这里不会重算，格子会永远停在「正在拉取直播流…」。
		a.ensureWatchSessVer().Get()
		k := stateKey{sess: sess}
		if sess != nil {
			k.loading, k.offline = sess.loading, sess.offline
			k.reconnecting, k.stalled = sess.reconnecting, sess.stalled
			k.err = sess.err
		}
		if player == nil {
			k.blank = true
			return k
		}
		k.failed, k.ready = player.Err() != nil, player.Ready()
		return k
	}, func(k stateKey) {
		a.watchStateBody(sess, player, ownsVideo, k.failed, k.ready, k.blank)
	})
}

// watchStateBody 按这一帧的判据画一条状态提示。
func (a *App) watchStateBody(sess *roomSession, player *ui.VideoPlayer, ownsVideo, failed, ready, blank bool) {
	msg, loading := "", false
	switch {
	case sess != nil && sess.offline:
		msg = "主播暂时没有开播"
	case sess != nil && sess.err != "":
		// 线路都试过仍不稳定时会保留最后一帧；这条提示必须压在画面上，
		// 否则用户只看到一张冻住的图，不知道发生了什么。
		msg = sess.err
	case sess != nil && sess.reconnecting:
		// 重连中：给的是"正在重连"，不是内部原因（首帧超时 / 地址到期）。
		// 那是排障用的字眼，用户看到"地址到期"会以为这一路坏了。
		msg = "正在重连…"
	case failed:
		// 播放器自己失败（首片坏 / 编码不支持）：播放页有「播放失败」这一档，
		// 墙上以前一条都不画——要么一张封面、要么一直转着"正在拉取"，用户
		// 看不出这一格已经死了。失败是状态，和另外几条终态一起从顶上出来。
		msg = "播放失败，请重试或切换线路"
	case !ownsVideo && blank && sess != nil && !sess.loading:
		// 画面交给别的表面了（播放页的舞台）：这一格此刻不报状态。
	case sess != nil && blank && sess.loading:
		loading = true
	case !blank && !ready:
		loading = true
	case ownsVideo && sess != nil && sess.stalled:
		// 有画面、但时间轴停住了：这一格在缓冲。不报出来的话，用户看到的
		// 是一张冻住的图，会以为那是实时画面——比缓冲本身更糟。
		//
		// 只在格子真的自己画的时候报：过渡帧里 sess.stalled 仍然是它的
		// 历史值，照着报就会在缩小的格子上闪一次「缓冲中…」。
		msg = "缓冲中…"
	}
	if loading {
		a.overlayLayer(func() {
			spinner(30)
			a.overlayText("正在拉取直播流…")
		})
		return
	}
	if msg == "" {
		return
	}
	// 这里以前补一句「· 点击重试」。单击改成"进这一间"之后那句话不成立了：
	// 点下去会打开播放页，播放页里有「立即刷新」。真正的一步重试在 hover
	// 底栏的「重新加载」上，所以这里只报状态，不承诺动作。
	ui.Box().Style(style.Position(style.Absolute), style.Top(8), style.Left(0), style.Right(0), style.Height(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Box().Style(style.Height(22), style.Padding(0, 9, 0, 9), style.Radius(theme.RadiusFull), style.Background(theme.MediaScrimSoft), style.Align(style.Center), style.Justify(style.Center), style.Width(style.MaxContent), style.NoShrink(true)).Children(func() {
			// 这行字必须单行、按内容取宽：1.0 的 flex 收缩会把它压到
			// 一个字宽，汉字就竖着排成一条。状态提示没有换行的语义。
			ui.Text(msg).Style(style.FontSize(theme.Text2XS), style.TextColor(theme.MediaTextBody),
				style.SingleLine(true), style.Width(style.MaxContent), style.NoShrink(true))
		})
	})
}

// watchEmpty 是空墙：不放示例房间，只给两条去路。
func (a *App) watchEmpty() {
	ui.Box().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Column().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text("观测墙是空的").Style(style.FontSize(theme.TextLG), style.FontWeight(600), style.TextColor(theme.TextPrimary))
			ui.Text("从关注列表或首页把直播间收进来，这里会同时显示它们的实时画面。").
				Style(style.FontSize(theme.TextXS), style.TextColor(theme.TextTertiary))
			ui.Row().Style(style.Gap(8)).Children(func() {
				a.watchEmptyBtn("去关注列表", func() {
					a.selectFollowsSection(followsSectionStreamers)
				})
				a.watchEmptyBtn("去首页", func() {
					a.pushPage(routeHome)
				})
			})
		})
	})
}

// watchEmptyBtn 是空态里的次要按钮（「去关注列表」「去首页」这类）。
//
// 常态底色必须从 hoverSurfaceRest 传进去：Background 是赋值不是叠加，
// 先 Background(FillTertiary) 再 Background(hoverSurface(...)) 会把常态
// 抹成透明，按钮只剩一行字浮在墙上。
func (a *App) watchEmptyBtn(label string, on func()) {
	btn := ui.Box().Style(style.Height(32), style.Padding(0, 14, 0, 14), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(label)
	// 常态底色必须当场传进去：Background 是赋值不是叠加。按下压暗走
	// GroupPressed 覆盖层，同元素的 s.Pressed 会被颜色过渡拖慢。
	btn.Style(hoverFillRest(theme.FillTertiary, theme.FillQuaternary))
	btn.OnClick(func() { on() })
	btn.Group()
	btn.Children(func() {
		ui.Text(label).Style(style.FontSize(theme.TextSM), style.FontWeight(500), style.TextColor(theme.TextPrimary))
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Radius(theme.RadiusMD), style.Background(style.Transparent),
			style.GroupPressed(style.Background(theme.Black.Alpha(pressDimAlpha)))).PassThrough(true)
	})
}
