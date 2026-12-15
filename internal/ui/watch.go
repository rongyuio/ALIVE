package ui

import (
	"fmt"
	"math"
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
	c := ui.Current()
	rooms := a.WatchRooms
	if len(rooms) == 0 {
		a.watchEmpty()
		return
	}
	box := ui.Box().Key("watch-wall").Style(style.Grow(1), style.Overflow(style.Clip))
	b := box.Bounds()
	if b.W <= 0 || b.H <= 0 {
		// Bounds 是上一帧的布局。第一帧先把容器交给布局，请下一帧再来。
		// 用 c.Invalidate 而不是 c.After(1ms)：要的是"再建一帧"，不是"等一毫秒"。
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
		return
	}

	items := make([]watch.Item, len(rooms))
	for i, room := range rooms {
		items[i] = watch.Item{Key: watchKey(room), Aspect: watch.DefaultAspect}
	}
	rects := watch.Layout(items, b.W, b.H, theme.GridGap)
	rm := make(map[string]watch.Rect, len(rects))
	for i, r := range rects {
		rm[watchKey(rooms[i])] = r
	}
	a.watchShow(rm)

	box.Children(func() {
		// 落点提示要等所有格子都建完才知道谁在拖：Dragging / DragOver 只有
		// 格子自己读得到。先画格子，收集这两个信号，再把编号层画在它们上面。
		dragging, overKey := false, ""
		for i, room := range rooms {
			drag, over := a.watchTile(room, rects[i])
			dragging = dragging || drag
			if over {
				overKey = watchKey(room)
			}
		}
		if !dragging {
			return
		}
		for i, room := range rooms {
			a.watchDropZone(rects[i], i+1, watchKey(room) == overKey)
		}
	})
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

// watchTile 画一格，并回报它是不是拖动源、是不是指针下的落点。这两个信号
// 只有格子自己读得到，watchWall 收集后再画落点提示。
func (a *App) watchTile(room Streamer, r watch.Rect) (dragging, dropOver bool) {
	key := watchKey(room)
	active := key == a.wallActiveKey()
	// TODO(mygo 1.0): .Left(r.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(r.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(r.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(r.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	tile := ui.Box().Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H), style.Radius(theme.RadiusMD), style.Overflow(style.Clip), style.Background(theme.BgSecondary), style.Cursor(style.CursorPointer)).Focusable().
		// Role + AccessSelected：读屏要听得出「哪一格在响」。只靠那颗绿点，
		// 视觉用户在墙上一眼看见，读屏用户什么也拿不到。AccessSelected 只
		// 上报状态、不改外观（Selected 会把格子染成强调色）。
		Role(ui.RoleListItem).AccessSelected(active).
		Label(watchTileLabel(room))
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	tile.Style(style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: theme.TopLight, Inset: true}))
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
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if tile.DoubleClicked() {
		a.watchOpenPlayer(room)
	} else if tile.Clicked() {
		a.watchActivate(room)
	}
	tile.Drag(key)
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	_, dropOver = ui.DragOver[string](tile)
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, dropped := ui.Drop[string](tile); dropped && dragged != key {
		a.watchSwap(dragged, key)
	}
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	dragging = tile.Dragging()
	if dragging {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		tile.Style(ui.LiveOpacity(0.35))
	}
	// 同一个播放器一帧只有一处画它（videoOwnerOf）。过渡中「去的那一侧」
	// 才是 owner：进播放页时是舞台，回墙上时是格子。
	// 两边都画等于飞行元素是空的，舞台那边同时出现两份画面。
	owner := a.videoOwnerOf(key)
	ownsVideo := owner == videoTile
	engine := a.watchPlayer(key)
	var player *ui.VideoPlayer
	if ownsVideo {
		player = engine
	}
	sess := a.watch.sessions[key]
	tile.Children(func() {
		// 视频井、视频、封面都是绝对定位的图层，不参与流式布局。
		// 原来它们是三个 Fill 兄弟，MyGo 的 flex 收缩会把 100% 高度
		// 平分：井占上半截、封面只在下半截，未加载态就是黑+占位色两块。
		// 播放页的 stageFrame 也是绝对四边贴死，同一个理由。
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(theme.IslandInk))
		if player != nil {
			ui.Video(player).
				Fit(ui.Contain).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))

		}
		if player == nil || !player.Ready() {
			// connecting 看的是"这一格有没有引擎"，不是"这一格画不画它"：
			// 过渡中被舞台接管的格子仍然在接通中，只是那一帧的画面归舞台。
			a.watchCover(room, r, engine != nil)
		}
		// 激活标记必须画在视频井之后：格子自己的 InsetShadow 在填充层里，
		// 被铺满整格的井盖住，屏幕上看不见。
		if active {
			a.watchLiveDot(key)
		}
		// 信息与控件收成一条底栏，遮罩就是它本身；常态不可见，hover 或
		// 键盘聚焦才露出来。墙上因此只剩画面和 active 那颗绿点。
		//
		// **常驻构建，不随 hover 增删**：底栏里有播放、重新加载、音量、「在墙上听」、
		// 放大、移出六个可点控件。只在 hover 时建，读屏用户就永远拿不到它们；
		// 指针扫过的那一瞬间元素树变化也会吞掉一次点击。MyGo 的写法是常驻 +
		// 透明 + `IgnoreInput(!可见)`（docs/ui/input.md「A button that shows while
		// its row is hovered」）。
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		shown := tile.Hovered() || tile.FocusVisible()
		bar := a.watchBar(room, active, r.W)
		bar.IgnoreInput(!shown)
		op := float32(1)
		if !shown {
			op = 0
		}
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		bar.Style(ui.LiveOpacity(bar.AnimateTo("watch-bar-op", op, theme.Micro())))
		a.watchState(room, sess, player, ownsVideo)
	})
	return dragging, dropOver
}

// watchDropZone 是拖动格子时的落点提示：整格一层强调色底、居中一个大号序号。
//
// 每个候选格都画，编号就是松手后的位置——拖拽是交换，目标格拿到拖动项，
// 源格拿到目标项。这一层画在墙的层级上、所有格子之后：格子内部的标记会被
// 视频井盖住，墙层的兄弟节点才轮得到画在最上面。
//
// 指针下的目标格只把底色加重，不另加描边：MyGo 会把被拖格子的副本跟着
// 指针画在最上层，描边不是被副本盖掉，就是变成一圈游离在格子外的框。
func (a *App) watchDropZone(r watch.Rect, n int, over bool) {
	alpha := float32(0.16)
	if over {
		alpha = 0.34
	}
	// TODO(mygo 1.0): .Left(r.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(r.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(r.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(r.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(theme.Accent.Mix(style.Transparent, alpha)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	zone := ui.Box().Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H), style.Radius(theme.RadiusMD), style.Background(theme.Accent.Mix(style.Transparent, alpha))).
		Label(fmt.Sprintf("第 %d 格", n)).
		IgnoreInput(true)
	// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
	zone.Style(style.Align(s.Center), style.Justify(s.Center)).Children(func() {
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

	// TODO(mygo 1.0): .Left(ringInset) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(ringInset) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ring := ui.Box().Key(dotKey+"-ring").Style(style.Position(style.Absolute), style.Left(ringInset), style.Top(ringInset), style.Width(ringSize), style.Height(ringSize), style.Radius(theme.RadiusFull), style.BorderWidth(2), style.BorderColor(theme.StatusOnline)).PassThrough(true)
	if c.Preferences().ReduceMotion {
		// reduced motion 下不脉冲，只留静态绿点
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		ring.Style(ui.LiveOpacity(0))
	} else {
		// 相位用 Loop 驱动，理由同关注页：这版 MyGo 的 Keyframes +
		// RepeatForever 播完一次就停在末值，环会扩满后透明。
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
		p := ring.Loop(dotKey+"-pulse", 2*time.Second, ui.Linear)
		scale, alpha := livePulse(p)
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ring.Style(style.Scale(scale, scale))
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		ring.Style(ui.LiveOpacity(alpha))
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
		ui.Image(src).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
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
func (a *App) watchBar(room Streamer, active bool, w float32) ui.Element {
	bar := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(84), style.Background(theme.MediaScrimTile), style.Padding(6, 10, 6, 10))
	bar.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(4), style.Justify(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .Background(platformBrand(room.Platform)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
func (a *App) watchControlBar(room Streamer, active bool, w float32) {
	c := ui.Current()
	s := watchBarSizeFor(w)
	m := s.controls
	// TODO(mygo 1.0): .Height(s.rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(s.padY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(s.radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(style.Height(s.rowH), style.Padding(s.padY, s.padX, s.padY, s.padX), style.Radius(s.radius), style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(playerBarBorder), style.Align(style.Center))
	if c.Preferences().ReduceTransparency {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		bar.Style(style.Background(playerBarBg))
	} else {
		bar.Material(glass.Glass{Style: glass.Regular, Tint: playerBarBg})
	}
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	bar.Style(style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -20, Color: theme.MediaShadowStrong})).Style(style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1, Color: theme.TopLight, Inset: true}))

	bar.Children(func() {
		// 左：播放 / 重新加载 / 音量（音量带滑条和百分比）。
		// 播放/暂停切的是这一格自己的播放状态，不改变 active、不换台。
		// 音量仍是单直播间那条全局音量；刷新只重载这一格。
		// TODO(mygo 1.0): .Gap(m.leftGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(m.leftGap), style.Align(style.Center)).Children(func() {
			key := watchKey(room)
			playing := active && a.focusPlaying()
			if !active {
				if s := a.watch.sessions[key]; s != nil && s.player != nil {
					playing = s.player.Playing()
				}
			}
			playIcon, playLabel := iconPlay, "播放"
			if playing {
				playIcon, playLabel = iconPause, "暂停"
			}
			a.iconBtnSized(playIcon, m.iconSize, m.iconHit, false, playLabel, func() {
				if active {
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
			if active {
				a.volumeControlFor(m, room.Name)
			} else {
				a.watchTileAudio(m, room)
			}
		})

		ui.Box().Style(style.Grow(1))

		// 右：放大 / 移出。放大就是进播放页，移出就是离开观测墙。
		// TODO(mygo 1.0): .Gap(m.rightGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	volume := a.watchVolume(key)
	// TODO(mygo 1.0): .Gap(m.leftGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Gap(m.leftGap), style.Align(style.Center)).Children(func() {
		a.iconBtnSized(iconVolumeMute, m.iconSize, m.iconHit, false,
			"在墙上听 "+room.Name, func() {
				a.watchActivate(room)
			})
		// TODO(mygo 1.0): .Width(m.volumeW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		hot := ui.Box().Style(style.Width(m.volumeW), style.Height(18), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label("音量 " + room.Name)
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		hot.HandleInput(func(ev ui.InputEvent) bool {
			// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
			if ev.Kind != ui.InputScroll || ev.DY == 0 {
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
		hot.OnClick(func() {
			// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
			x, _, _ := hot.PointerPosition()
			v := min(1, max(0, x/m.volumeW))
			a.setTileVolume(room, float32(math.Round(float64(v)*100))/100)
		})
		hot.Children(func() {
			// TODO(mygo 1.0): .Width(m.volumeW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			track := ui.Box().Style(style.Width(m.volumeW), style.Height(4), style.Radius(999), style.Background(theme.MediaTrack))
			track.Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if volume > 0 {
					// 暗一档的 accent：这格设了这个音量，但现在没在响。
					// TODO(mygo 1.0): .Width(m.volumeW * volume) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(theme.Accent.Mix(style.Transparent, 0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(m.volumeW*volume), style.Radius(999), style.Background(theme.Accent.Mix(style.Transparent, 0.45)))
				}
			})
		})
		if m.showPercent {
			// 玻璃条是恒定暗面，不能用跟配色走的 TextSecondary：
			// 浅色主题里那是深墨，数字直接消失。
			ui.Textf("%d%%", int(volume*100+0.5)).
				Style(style.FontSize(theme.TextXS), style.TextColor(theme.MediaTextDim), style.FontFeatures("tnum"), style.Width(36), style.TextAlign(style.End))
		}
	})
}

// platformBrand 是平台胶囊的底色；认不出来的平台退到中性填充。
func platformBrand(id string) style.Color {
	switch id {
	case "bilibili":
		return theme.BrandBilibili
	case "douyu":
		return theme.BrandDouyu
	case "huya":
		return theme.BrandHuya
	case "douyin":
		return theme.BrandDouyin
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
	case player != nil && player.Err() != nil:
		// 播放器自己失败（首片坏 / 编码不支持）：播放页有「播放失败」这一档，
		// 墙上以前一条都不画——要么一张封面、要么一直转着"正在拉取"，用户
		// 看不出这一格已经死了。失败是状态，和另外几条终态一起从顶上出来。
		msg = "播放失败，请重试或切换线路"
	case !ownsVideo && player == nil && sess != nil && !sess.loading:
		// 画面交给别的表面了（播放页的舞台）：这一格此刻不报状态。
	case sess != nil && player == nil && sess.loading:
		loading = true
	case player != nil && !player.Ready():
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
		ui.Box().Style(style.Height(22), style.Padding(0, 9, 0, 9), style.Radius(theme.RadiusFull), style.Background(theme.MediaScrimSoft), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text(msg).Style(style.FontSize(theme.Text2XS), style.TextColor(theme.MediaTextBody))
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
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	btn.Style(style.Background(hoverSurfaceRest(btn, "watch-empty-bg", btn.Hovered(),
		theme.FillTertiary, theme.FillQuaternary)))
	btn.OnClick(func() {
		on()
	})
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	down := btn.Pressed()
	btn.Children(func() {
		ui.Text(label).Style(style.FontSize(theme.TextSM), style.FontWeight(500), style.TextColor(theme.TextPrimary))
		pressDim(down, theme.RadiusMD)
	})
}
