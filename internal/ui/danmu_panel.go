package ui

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/images"
	"alive/internal/theme"
)

// 右侧弹幕列表的尺寸：默认 196 宽（可拖 168–320），列表 padding 12 10 16、
// 行 gap 3、每条 6×9 padding、圆角 8、13px / line-height 1.5。
const (
	danmuPanelMinW     float32 = 168
	danmuPanelMaxW     float32 = 320
	danmuPanelMaxLines         = 200
	danmuPanelRowGap   float32 = 3
	danmuPanelPadV     float32 = 6
	danmuPanelPadH     float32 = 9
	danmuPanelListGap  float32 = 3
)

// panelWidth 是钳制到 168–320 之后的面板宽度。
func (a *App) panelWidth() float32 {
	w := a.DanmuPanelW
	if w < danmuPanelMinW {
		w = danmuPanelMinW
	}
	if w > danmuPanelMaxW {
		w = danmuPanelMaxW
	}
	return w
}

// danmuPanel 是播放页右侧的弹幕列表。
//
// 收起时它仍然占一个零宽的位置——面板本身不渲染，但边缘把手始终在，
// 鼠标移到右边缘才浮出小舌。1.0 的视图只建一次，所以「开着吗」和
// 「多宽」都活在信号里：把手只写信号，宽度、内容、把手方向都跟着它走。
func (a *App) danmuPanel() {
	open := a.ensurePanelOpen()
	width := a.ensurePanelWidth()

	panel := ui.Column().
		Style(style.Width(func() float32 {
			if !open.Get() {
				return 0
			}
			return width.Get()
		})).
		Style(ui.Animate(&ui.Transition{Animation: theme.Chrome(), Width: true})).
		Style(style.When(open.Get, style.Background(theme.BgSecondary))).
		Label("弹幕列表")

	panel.Children(func() {
		ui.Show(open.Get, func() {
			// 左侧 1px 分隔线
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0),
				style.Bottom(0), style.Width(1), style.Background(theme.Separator))
			a.danmuResizer()
			a.danmuPanelList()
		})
		a.danmuPanelHandle(open)
	})
}

// ensurePanelOpen / ensurePanelWidth 是面板两个状态的可观察版本：
// 字段给不建视图的路径读（落盘、画面裁切），信号给界面跟。
func (a *App) ensurePanelOpen() *ui.Signal[bool] {
	if a.panelOpenSig == nil {
		a.panelOpenSig = ui.NewSignal(a.DanmuPanelOn)
	}
	return a.panelOpenSig
}

func (a *App) setPanelOpen(on bool) {
	a.DanmuPanelOn = on
	if a.panelOpenSig != nil {
		a.panelOpenSig.Set(on)
	}
	a.markDirty()
}

func (a *App) ensurePanelWidth() *ui.Signal[float32] {
	if a.panelWidthSig == nil {
		a.panelWidthSig = ui.NewSignal(a.panelWidth())
	}
	return a.panelWidthSig
}

func (a *App) setPanelWidth(w float32) {
	if w < danmuPanelMinW {
		w = danmuPanelMinW
	}
	if w > danmuPanelMaxW {
		w = danmuPanelMaxW
	}
	if w == a.DanmuPanelW {
		return
	}
	a.DanmuPanelW = w
	if a.panelWidthSig != nil {
		a.panelWidthSig.Set(w)
	}
	a.markDirty()
}

// danmuResizer 是面板左沿 5px 的可拉伸热区。
//
// 参考系拿面板**右沿**：拖动中右沿不动（面板是 Row 的定宽尾元素，只会往
// 左长），指针坐标因此稳定。1.0 的 OnPointer 给的 X 本来就是这个元素盒子
// 里的坐标，所以贴右沿那层 1px 锚点可以省掉。
func (a *App) danmuResizer() {
	rz := ui.Box().
		Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0),
			style.Width(5), style.Cursor(style.CursorResizeEW)).
		Style(style.Background(style.Transparent),
			// .resizer:hover { background: color-mix(in srgb, var(--accent) 46%, transparent) }
			//
			// 必须是 Alpha 而不是 Mix(Transparent, …)：Mix 是逐通道不预乘
			// 插值，混透明色会把 RGB 一起乘到 46%，拖出来是一条几乎看不见的
			// 暗线。
			style.Hover(style.Background(theme.Accent.Alpha(0.46)))).
		Label("拖动调整弹幕面板宽度")

	// 拖动状态：按下那一帧记下起点宽度与起点 X，之后按位移改宽度。
	dragFrom, startX := float32(0), float32(0)
	rz.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			dragFrom, startX = a.panelWidth(), ev.X
		case ui.PointerMove:
			if dragFrom == 0 {
				return
			}
			// 指针左移（X 变小）→ 宽度变大
			a.setPanelWidth(dragFrom - (ev.X - startX))
		case ui.PointerRelease, ui.PointerCancel:
			dragFrom = 0
		}
	})
}

// danmuPanelHandle 是面板左沿那个收起 / 展开小舌。
//
// 面板左沿的把手：20×168 的透明热区垂直居中，里面 20×64 的
// 强调色标签，border-radius 只有靠面板外侧的两个角是圆的，图标 14px /
// 2.8 描边——展开时指向面板里，收起时指回来。
//
// 外层铺满整列并 Center，把固定高度的热区摆到正中，这样不用自己算
// 面板高度（顶栏在不在、是不是全屏都会变）。
func (a *App) danmuPanelHandle(open *ui.Signal[bool]) {
	wrap := ui.Box().
		Style(style.Position(style.Absolute), style.Left(-20), style.Top(0), style.Bottom(0),
			style.Width(20), style.Align(style.Center), style.Justify(style.Center))
	wrap.Children(func() {
		hot := ui.Box().
			Style(style.Width(20), style.Height(168), style.Align(style.Center),
				style.Justify(style.Center), style.Cursor(style.CursorPointer)).
			Label(func() string {
				if open.Get() {
					return "收起弹幕"
				}
				return "展开弹幕"
			})
		hot.OnClick(func() { a.setPanelOpen(!open.Peek()) })
		hot.Children(func() {
			// border-radius: 10px 0 0 10px —— 只有靠面板外侧的两个角是圆的
			tab := ui.Box().
				Style(style.Width(20), style.Height(64), style.Background(theme.Accent),
					style.Align(style.Center), style.Justify(style.Center),
					style.Radius(10, 0, 0, 10),
					style.Shadow(style.BoxShadow{Y: 8, Blur: 20, Spread: -10, Color: theme.MediaShadowStrong}),
					// .panelHandleTab { opacity: 0; transition: opacity var(--dur-2) }
					style.Opacity(0),
					style.Hover(style.Opacity(1)),
					ui.Animate(&ui.Transition{Animation: theme.Chrome(), Opacity: true}))
			tab.Children(func() {
				ui.Icon(iconChevronLeftBold).
					Style(style.FontSize(14), style.TextColor(theme.AccentText),
						style.Rotate(func() float32 {
							if open.Get() {
								return 180
							}
							return 0
						}),
						ui.Animate(&ui.Transition{Animation: theme.Chrome(), Pose: true}))
			})
		})
	})
}

func (a *App) danmuPanelList() {
	// 行的身份是 Seq，不是位置：日志被截断、前面的行挤掉时，剩下每行的
	// 身份不会跟着漂。列表自己按身份对齐，滚动位置也由它保持。
	//
	// 项目给的是**读得出来的东西**：1.0 的视图只建一次，直接把切片传进去
	// 等于把建它的那一帧的历史定死，之后新弹幕照进，面板再也不长。版本号
	// 每长一条推一格，列表才重新取一次切片。
	//
	// 空列表不画占位文案：连接状态在后台，界面根本拿不到「正在连接」
	// 这个事实——连上了只是没人在说话，也会一直挂着那行字。
	a.panelList = ui.List(a.panelLines, func(d danmuLine) uint64 { return d.Seq }, func(d danmuLine, _ ui.ListRow) {
		a.danmuPanelItem(d)
	}).
		// 贴底：新弹幕把底推上来，用户上滑就脱离、滑回底部又跟上，
		// 视口变高变矮也不用谁来重新钉 Y。
		FollowEnd().
		Style(style.Grow(1), style.Padding(12, 10, 16, 10), style.Gap(danmuPanelListGap))

	// 「N 条新弹幕」：计数本身仍是普通字段（同一个真相），信号是它给界面
	// 的那一面——tickDanmuPanel 每帧把字段写进去。
	pending := a.ensurePanelPending()
	ui.Show(func() bool { return pending.Get() > 0 }, func() {
		pill := ui.Row().Style(style.Height(28), style.Padding(0, 12, 0, 12), style.Gap(5), style.Radius(theme.RadiusFull), style.Background(theme.Accent), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Attach(

			style.AnchorBottom, style.AnchorBottom), style.Bottom(12)).Label("回到最新弹幕")

		pill.OnClick(func() {
			if a.panelList != nil {
				a.panelList.ScrollToEnd()
			}
			a.panelPending = 0
			pending.Set(0)
		})
		pill.Children(func() {
			// 胶囊前面有一枚 ArrowDown（12px / 2.6）
			ui.Icon(iconArrowDown).Style(style.FontSize(12), style.TextColor(theme.AccentText))
			ui.Textf("%d 条新弹幕", pending).
				Style(style.FontSize(theme.TextXS), style.FontWeight(600), style.TextColor(theme.AccentText))
		})
	})
}

// panelLines 是面板要显示的那一段历史，尾部截断到 danmuPanelMaxLines。
//
// 先读一下版本号：ui.List 的项目就是绑在这个读数上的，日志每长一条，
// 版本号推一格，列表才重新取一次切片。
func (a *App) panelLines() []danmuLine {
	a.danmuLogVersion().Get()
	list := a.DanmuLog
	if len(list) > danmuPanelMaxLines {
		list = list[len(list)-danmuPanelMaxLines:]
	}
	return list
}

// danmuLogVersion 是弹幕历史的版本号。
//
// 1.0 的视图只建一次，切片是值不是读口：换了切片没有任何人会醒来。
// 增删历史的两条路（appendDanmuLog / clearDanmuLog）都从这里推一格。
func (a *App) danmuLogVersion() *ui.Signal[int] {
	if a.danmuLogSeq == nil {
		a.danmuLogSeq = ui.NewSignal(0)
	}
	return a.danmuLogSeq
}

// appendDanmuLog 记一条历史，并推一格版本号。
func (a *App) appendDanmuLog(d danmuLine) {
	a.DanmuLog = append(a.DanmuLog, d)
	if len(a.DanmuLog) > danmuLogMax {
		a.DanmuLog = a.DanmuLog[len(a.DanmuLog)-danmuLogMax:]
	}
	a.danmuLogVersion().Update(func(v int) int { return v + 1 })
}

// clearDanmuLog 清空历史（换台、离开播放页），同样推一格版本号。
func (a *App) clearDanmuLog() {
	a.DanmuLog = nil
	a.danmuLogVersion().Update(func(v int) int { return v + 1 })
}

// ensurePanelPending 是「N 条新弹幕」给界面的那一面。
func (a *App) ensurePanelPending() *ui.Signal[int] {
	if a.panelPendingSig == nil {
		a.panelPendingSig = ui.NewSignal(0)
	}
	return a.panelPendingSig
}

// tickDanmuPanel 每帧结算一次面板的未读计数，由播放页的帧循环调用。
//
// 结算本身（panelNewDanmu）读的是普通字段，所以必须有地方每帧调一次：
// 1.0 的视图只建一次，把它写在视图里等于只算建视图那一帧。
func (a *App) tickDanmuPanel() {
	if !a.ensurePanelOpen().Peek() {
		return
	}
	n := a.panelNewDanmu()
	atEnd := a.panelList == nil || ui.Untrack(func() bool { return a.panelList.AtEnd() })
	if atEnd {
		a.panelPending = 0
	} else if n > 0 {
		a.panelPending += n
	}
	a.ensurePanelPending().Set(a.panelPending)
}

// panelLineMark 是「上次结算时最后看到的那一条」的身份。
//
// danmuLine 带 Emotes 切片，不能整体比较；只取随每条消息变化、又足够
// 区分相邻几条的标量。同一毫秒收到两条完全相同的弹幕时可能少记一条，
// 但对「N 条新弹幕」这个提示没有可见影响。
type panelLineMark struct {
	text, nick string
	born       time.Time
	track      int
}

func panelMarkOf(d danmuLine) panelLineMark {
	return panelLineMark{text: d.Text, nick: d.Nick, born: d.Born, track: d.Track}
}

// panelNewDanmu 返回自上次结算以来新收到的弹幕条数，并把结算点挪到末尾。
//
// 不能用 len(DanmuLog) - panelSeen 算：DanmuLog 到 danmuLogMax（300）后
// 长度恒定，差值永远是 0，新弹幕照进，面板却既不跟随也不累计未读。
// 这里记住上次看到的最后一条，从尾部往前找它：它后面都是新的；找不到
// 说明它已经被挤出窗口，或者整份日志被清空换台，就把当前窗口全算新。
func (a *App) panelNewDanmu() int {
	log := a.DanmuLog
	if len(log) == 0 {
		a.panelSeen, a.panelMark = 0, panelLineMark{}
		return 0
	}

	n := 0
	switch {
	case a.panelSeen == 0 || len(log) < a.panelSeen:
		// 还没有基准，或日志短于上次结算（被清空过）：窗口里全部是新的。
		n = len(log)
	default:
		found := -1
		for i := len(log) - 1; i >= 0; i-- {
			if panelMarkOf(log[i]) == a.panelMark {
				found = i
				break
			}
		}
		if found >= 0 {
			n = len(log) - 1 - found
		} else {
			n = len(log)
		}
	}

	a.panelSeen = len(log)
	a.panelMark = panelMarkOf(log[len(log)-1])
	return n
}

// danmuPanelItem 是面板里的一条弹幕。
//
// 弹幕行分两种：
//   - chat：两行，上面 Lv 胶囊 + 昵称，下面正文；
//   - 其它（礼物 / 系统）：一行，`·` + 正文，11px、text-tertiary，上下 padding 压到 4。
//
// 正文的 line-height 是 1.5（继承自 .item），Meta 行也一样——不写的话
// MyGo 的默认行高会把每条弹幕撑得高出一截。
func (a *App) danmuPanelItem(d danmuLine) {
	if d.Kind == danmuSuperChat {
		a.danmuPanelSuperChat(d)
		return
	}

	item := ui.Column().Style(style.Gap(danmuPanelRowGap), style.Width(style.Fill), style.Padding(danmuPanelPadV, danmuPanelPadH, danmuPanelPadV, danmuPanelPadH), style.Radius(theme.RadiusXS))
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	item.Style(hoverFill(theme.FillQuaternary))

	item.Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Baseline)).Children(func() {
			if d.Level > 0 {
				a.danmuChip(fmt.Sprintf("Lv.%d", d.Level), levelChipColor(d.Platform, d.Level), style.Color{})
			}
			// 粉丝牌：名称 + 牌子等级。名称过长时截断——牌子名可以很长，
			// 不能把昵称挤没。
			if d.Medal.Name != "" {
				bg, bgEnd := medalChipColors(d)
				a.danmuChip(fmt.Sprintf("%s %d", d.Medal.Name, d.Medal.Level), bg, bgEnd)
			}
			// .user { nowrap; overflow: hidden; text-overflow: ellipsis }
			// 靠一层 Grow 的盒子给昵称一个上界，长昵称才不会顶出面板。
			ui.Box().Style(style.Grow(1)).Children(func() {
				ui.Text(d.Nick).Style(style.FontSize(theme.Text2XS), style.FontWeight(600), style.SingleLine(true), style.LineHeight(1.5), style.TextColor(theme.TextPrimary))
			})
		})

		// 纯图弹幕：整条就是一张表情，正文是空串。
		if d.imageOnly() {
			w, h := emoteSize(d.Emotes[0], theme.TextSM*danmuStickerScale)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if src := images.Image(d.Emotes[0].URL, w); src != nil {
				// TODO(mygo 1.0): .Size(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Image(images.At(src)).Style(style.Width(w), style.Height(h))
			} else {
				// 图还在路上：留一块同尺寸的空位，别让这一行塌掉再回弹
				// TODO(mygo 1.0): .Size(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(w), style.Height(h))
			}
			return
		}

		// 正文里的 [表情名] 换成图。没有可渲染的表情时还是普通文本，
		// 不为了一个 U+FFFC 走富文本。
		//
		// 正文颜色跟「彩色弹幕」开关走：开了用平台下发的原生字色（白映射回
		// 主题正文色，浅色主题下才是白字压白底），关了统一用主题正文色。
		fg := danmuColor(d, a.DanmuColorful, theme.TextPrimary)
		if rs := buildDanmuSpans(d.Platform, d.Text, d.Emotes, theme.TextSM); rs.hasEmote {
			rs.richText(theme.TextSM, fg).Style(style.LineHeight(1.5))
			return
		}
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(d.Text).Style(style.FontSize(theme.TextSM), style.LineHeight(1.5), style.TextColor(fg))
	})
}

// danmuChip 是 meta 行里的小胶囊（用户等级、粉丝牌）。
//
// 名字最多占一行、宽度有上限：粉丝牌名可以很长，不能把昵称挤没；
// 数字用等宽字形，等级从 9 跳到 10 时胶囊不会忽宽忽窄。
//
// bg 是平台徽章底色，零值表示平台没有对应配色规则，用中性胶囊；
// bgEnd 非零且与 bg 不同时按平台的 45° 渐变画（B 站 v2 双色牌子）。
//
// 字色不按底色深浅变：有平台底色就是纯白，四个平台网页端都这么画。
// 之前按亮度给浅底白字加过一圈 1 DIP、黑 45% 的描边，在 11px 中文上
// 直接糊成黑框，浅橙 / 浅金牌子的字看着像被圈了一圈。
//
// 上下内边距不相等，这是有意的：行盒的字垂直位置由字体度量决定，字面
// 并不在行盒正中（见 chipOpticalLift），对称的内边距会让字看着压在下沿。
func (a *App) danmuChip(text string, bg, bgEnd style.Color) {
	lift := chipOpticalLift()
	// TODO(mygo 1.0): .Padding(danmuChipPadV - lift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	chip := ui.Box().Style(style.Padding(danmuChipPadV-lift, 5, danmuChipPadV+lift, 5), style.Radius(theme.RadiusFull), style.NoShrink(true), style.MaxWidth(96))
	fg := chipTextColor(bg)
	switch {
	case bg.A == 0:
		chip.Style(style.Background(theme.FillTertiary))
	case bgEnd.A != 0 && bgEnd != bg:
		// 两段色：从左下到右上 45°，和 CSS 的 linear-gradient 同一方向。
		chip.Style(ui.GradientFill(ui.LinearGradient{From: bg, To: bgEnd, Angle: 45}))
	default:
		chip.Style(style.Background(bg))
	}
	chip.Children(func() {
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(theme.Text2XS), style.FontWeight(600), style.SingleLine(true), style.LineHeight(1.5), style.TextColor(fg), style.FontFeatures("tnum"))
	})
}

// danmuChipPadV 是胶囊上下内边距的基准值：胶囊高 = 行高 + 2×它。
const danmuChipPadV float32 = 1

// chipCapHeight 是系统界面字体的大写字高，单位 em。
// Segoe UI 的 OS/2 sCapHeight 是 1434/2048 ≈ 0.70，Segoe UI Variable 相同。
const chipCapHeight float32 = 0.70

// chipOpticalLift 是胶囊上那行字为了视觉居中要往上抬多少 DIP。
//
// 行盒把 ascent+descent 的留白上下平分，而 "Lv.33" 这类没有下伸部的字只
// 长到 cap 高，于是字面中心比行盒中心低 (ascent - descent - cap) / 2。本机
// 系统字体 11px 的度量是 ascent 11.87、descent 2.76，减掉 7.7 的 cap 高得
// 0.70 DIP——150% 缩放上就是一个整像素，看上去就是整行字被下沿压着。
//
// 行高改不动它：加行高是上下对称加留白，字面跟行盒一起走。能动的只有胶囊
// 自己的矩形，所以抬上内边距、同样的量补到下内边距。胶囊和昵称按基线对齐
// （meta 行是 AlignItems(Baseline)），改内边距不会把字抬离那条共享基线，
// 动的只是底色那块牌子。
//
// 只补一半：光栅把胶囊上沿和字的基线都吸到整设备像素上，抬的量只能落成
// 整像素。实测 150% 下抬满 0.70 反而高了一个像素（上下留白从 9/7 变成
// 7/9 的镜像），补一半是 8/8，正中间。
var chipOpticalLift = sync.OnceValue(func() float32 {
	m := ui.Font{Size: theme.Text2XS, Weight: 600}.Metrics()
	return (m.Ascent - m.Descent - chipCapHeight*theme.Text2XS) / 4
})

// chipTextColor 是胶囊上的字色。
//
// 有平台底色：纯白，不描边、不按亮度换深字——底色是平台定的，网页端
// 也是白字直铺，我们自己加描边只会在 11px 中文笔画间糊出黑框。
// 没有平台配色（中性胶囊）时退一档灰，不抢平台上真牌子的位置。
func chipTextColor(bg style.Color) style.Color {
	if bg.A == 0 {
		return theme.TextSecondary
	}
	return theme.White
}

// validHexRGB 检查平台下发的是不是合法的 #RRGGBB。
//
// s.Hex 遇到非十六进制字符直接 panic，而醒目留言的背景色是平台 JSON
// 里的任意字符串（B 站只校验过长度和 '#' 前缀）。不合法就退回档位配色，
// 不能让一条 '#ZZZZZZ' 打崩整个进程。
func validHexRGB(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// superChatTier 是醒目留言卡片的档位配色，一张卡三段色。
//
// 取的是 B 站自己下发的六档（/av/v1/SuperChat/config 的 price_configs），
// 不是我们调的色：每档都是同一色相的三层——头部近白、金额中间调、正文
// 最饱和。四个平台画同一张卡，平台只给一支色（斗鱼、虎牙）或者什么都没
// 给的时候，按金额落档查这张表。
//
// 这是平台品牌色，不属于设计令牌：换主题它不该动。和等级、粉丝牌配色
// （badgeTier）同一类，所以也放在 ui 层。
type superChatTier struct {
	upTo              int // 金额上限（元），最后一档吃掉所有更大的值
	head, price, body string
}

var superChatTiers = []superChatTier{
	{49, "#EDF5FF", "#7497CD", "#2A60B2"},          // ¥30
	{99, "#DBFFFD", "#7DA4BD", "#427D9E"},          // ¥50
	{499, "#FFF1C5", "#ECCF75", "#E2B52B"},         // ¥100
	{999, "#FFEAD2", "#E8AF79", "#E09443"},         // ¥500
	{1999, "#FFE7E4", "#EE8B8B", "#E54D4D"},        // ¥1000
	{math.MaxInt, "#FFD8D8", "#C86A7A", "#AB1A32"}, // ¥2000 起
}

// superChatTierFor 返回这个金额落的那一档。
//
// 金额和档位不是一回事：B 站的颜色跟着档位走，房间可以把最低档改成 ¥2，
// 那条 SC 照样拿 ¥30 档的三支色。所以边界取的是「档位下限」，不是最近的一档。
func superChatTierFor(price int) superChatTier {
	for _, t := range superChatTiers {
		if price <= t.upTo {
			return t
		}
	}
	return superChatTiers[len(superChatTiers)-1]
}

// superChatColors 返回一张 SC 卡片的三段色。
//
// 平台把卡拆成三段时（B 站）用平台给的那三支；缺任何一支就整张按金额落档
// 查表。斗鱼、虎牙只给一支头部色，混着用会做出三段同色的卡：金额胶囊压在
// 头部上，没有对比度就等于没有胶囊。
func superChatColors(d danmuLine) (head, amount, body style.Color) {
	if validHexRGB(d.Background) && validHexRGB(d.BackgroundPrice) && validHexRGB(d.BackgroundBottom) {
		return theme.HexColor(d.Background), theme.HexColor(d.BackgroundPrice), theme.HexColor(d.BackgroundBottom)
	}
	t := superChatTierFor(d.Price)
	return theme.HexColor(t.head), theme.HexColor(t.price), theme.HexColor(t.body)
}

// danmuPanelSuperChat 是醒目留言那张卡。
//
// 上段是头部色，摆金额胶囊和昵称；下段是正文色块。两段的底色由
// superChatColors 决定，字色按底色对比度取（theme.InkOn），不写死白：
// 这套底色从 #EDF5FF 的近白到 #AB1A32 的深红都有。
func (a *App) danmuPanelSuperChat(d danmuLine) {
	head, amount, body := superChatColors(d)

	// 上段：金额胶囊 + 昵称。只有上方两个角是圆的——它和下段拼成一张卡片。
	// TODO(mygo 1.0): .Background(head) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(danmuPanelPadV, danmuPanelPadH, danmuPanelPadV, danmuPanelPadH), style.Background(head), style.Radius(theme.RadiusXS, theme.RadiusXS, 0, 0)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Baseline)).Children(func() {
			lift := chipOpticalLift()
			// TODO(mygo 1.0): .Padding(danmuChipPadV - lift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(amount) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			badge := ui.Box().Style(style.Padding(danmuChipPadV-lift, 6, danmuChipPadV+lift, 6), style.Radius(theme.RadiusFull), style.Background(amount), style.NoShrink(true))
			badge.Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.InkOn(amount)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("¥%d", d.Price).
					Style(style.FontSize(theme.Text2XS), style.FontWeight(700), style.TextColor(theme.InkOn(amount)), style.FontFeatures("tnum"))
			})
			ui.Box().Style(style.Grow(1)).Children(func() {
				// TODO(mygo 1.0): .TextColor(theme.InkOn(head)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(d.Nick).Style(style.FontSize(theme.Text2XS), style.FontWeight(600), style.SingleLine(true), style.LineHeight(1.5), style.TextColor(theme.InkOn(head)))
			})
		})
	})

	// 下段：正文。
	// TODO(mygo 1.0): .Background(body) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Padding(danmuPanelPadV, danmuPanelPadH, danmuPanelPadV, danmuPanelPadH), style.Background(body), style.Radius(0, 0, theme.RadiusXS, theme.RadiusXS)).Children(func() {
		// TODO(mygo 1.0): .TextColor(theme.InkOn(body)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(d.Text).Style(style.FontSize(theme.TextSM), style.LineHeight(1.5), style.TextColor(theme.InkOn(body)))
	})
}
