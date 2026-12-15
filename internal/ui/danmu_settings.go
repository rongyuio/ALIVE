package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 弹幕设置面板的尺寸：
// 面板 232 宽、padding 14 16、圆角 16、玻璃底 rgba(17,20,28,.88)；
// 每行 8×10 padding、圆角 10、底色白 5%、描边白 8%。
const (
	danmuPanelW   float32 = 232
	danmuSliderW  float32 = 180 // 面板内容宽 200 − 行内 padding 20
	danmuRowPadH  float32 = 10
	danmuRowPadV  float32 = 8
	danmuRowGap   float32 = 6
	danmuRowRad   float32 = 10
	danmuLabelAlp float32 = 0.68 // rgba(255,255,255,.68)

	// 颜色 / 描边的色块就是胶囊本身：38×24、圆角 8，颜色铺到边上。
	// 不用 ui.ColorWell 的现成外观——它内部固定 36×20 的内芯，外面还带
	// 4px padding 和 1px 边，塞进 38×24 时内芯比内容盒还大，色块会被挤歪。
	danmuWellW       float32 = 38
	danmuWellH       float32 = 24
	danmuWellChecker float32 = 6
)

// danmuSettingsButton 是控制台里的弹幕设置入口。
//
// 只有点击才开：面板里有滑杆和取色器，指针路过就弹出来会打断正在拖动的
// 操作，也不像个能久留的面板。关闭交给 PopoverBase——点面板外面、按 Esc、
// 再点一次按钮都收得回去。清晰度 / 线路那两个是纯选项列表，仍然是 hover。
func (a *App) danmuSettingsButton() {
	// 面板关着时取色浮层也一起收掉：它挂在面板子树里，留着开关状态，
	// 下次打开面板会先莫名弹出一个取色器。
	if !a.DanmuSettingsOpen {
		a.DanmuColorOpen, a.DanmuStrokeOpen = false, false
	}
	open := a.danmuSettingsFlag().Signal()
	// 和其它控制条按钮同一套：30×30 无底色，只变色
	btn := ui.Box().
		Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer)).
		Label("弹幕设置")
	btn.OnClick(func() { a.danmuSettingsFlag().Toggle() })
	btn.Children(func() { danmuTVIconOn(iconDanmuBadgeSettings, open.Get) })

	ui.PopoverBase(btn, open, func(panel ui.Element) {
		panel.Style(s.Width(danmuPanelW), s.Padding(14, 16, 14, 16), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(theme.MediaHair),
			s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Color: theme.MediaShadow}))
		panel = mediaPanel(panel)
		panel.Children(func() {
			// 面板每开一次就重建一次，信号按当前字段起步；改动同时写回字段，
			// 落盘与飞屏层读的仍是 App 上那几个值。
			colorOpen := ui.NewSignal(a.DanmuColorOpen)
			strokeOpen := ui.NewSignal(a.DanmuStrokeOpen)
			colorful := ui.NewSignal(a.DanmuColorful)
			font := ui.NewSignal(float64(a.DanmuFont))
			rate := ui.NewSignal(float64(a.DanmuDur.Milliseconds()))
			area := ui.NewSignal(float64(a.DanmuArea))
			alpha := ui.NewSignal(float64(a.DanmuOpacity))

			ui.Watch(colorOpen.Get, func(v, _ bool) { a.DanmuColorOpen = v })
			ui.Watch(strokeOpen.Get, func(v, _ bool) { a.DanmuStrokeOpen = v })
			ui.Watch(colorful.Get, func(v, _ bool) {
				a.DanmuColorful = v
				a.markDirty()
			})
			ui.Watch(font.Get, func(v, _ float64) {
				a.DanmuFont = float32(v)
				a.markDirty()
			})
			ui.Watch(rate.Get, func(v, _ float64) {
				a.DanmuDur = millis(int(v))
				a.markDirty()
			})
			ui.Watch(area.Get, func(v, _ float64) {
				a.DanmuArea = float32(v)
				a.markDirty()
			})
			ui.Watch(alpha.Get, func(v, _ float64) {
				a.DanmuOpacity = float32(v)
				a.markDirty()
			})

			ui.Column().Style(s.Gap(12)).Children(func() {
				a.danmuColorRow("颜色", &a.DanmuColor, colorOpen)
				a.danmuColorRow("描边", &a.DanmuStroke, strokeOpen)
				a.danmuSwitchRow("彩色弹幕", colorful)
				a.danmuSliderRow("字体", func() string { return fmt.Sprintf("%.0fpx", font.Get()) },
					font, 14, 30, 2)
				a.danmuSliderRow("速度", func() string { return formatDanmuDuration(millis(int(rate.Get()))) },
					rate, 5000, 20000, 500)
				a.danmuSliderRow("显示区域", func() string { return formatDanmuArea(float32(area.Get())) },
					area, 0.25, 1, 0.25)
				a.danmuSliderRow("透明度", func() string { return fmt.Sprintf("%.0f%%", alpha.Get()*100) },
					alpha, 0.2, 1, 0.05)
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 10})
}

// danmuTVIconOn 是控制条上带状态的两层图标：常态一档、开着时强调色。
func danmuTVIconOn(badge *ui.SVG, on func() bool) ui.Element {
	box := ui.Box().Style(s.Width(danmuTVSize), s.Height(danmuTVSize))
	box.Children(func() {
		ink := func() s.Color {
			if on() {
				return theme.Accent
			}
			return playerIcon
		}
		ui.Icon(iconDanmuTV).Style(s.Width(danmuTVSize), s.Height(danmuTVSize), s.TextColor(ink))
		ui.Icon(badge).
			Style(s.Width(danmuTVSize), s.Height(danmuTVSize), s.TextColor(ink),
				s.Position(s.Absolute), s.Top(0), s.Left(0))
	})
	return box
}

// danmuRow 是一行的公共外观：8×10 padding、圆角 10、白 5% 底、白 8% 描边。
func danmuRow() ui.Element {
	return ui.Row().Style(s.Padding(danmuRowPadV, danmuRowPadH, danmuRowPadV, danmuRowPadH), s.Gap(12), s.Radius(danmuRowRad), s.Align(s.Center), s.Background(theme.MediaRow), s.BorderWidth(1), s.BorderColor(theme.MediaRowLine))
}

func danmuLabel(text string) ui.Element {
	// TODO(mygo 1.0): .TextColor(theme.White.Alpha(danmuLabelAlp)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(text).Style(s.FontSize(theme.TextXS), s.TextColor(theme.White.Alpha(danmuLabelAlp)))
}

func (a *App) danmuColorRow(label string, color *s.Color, open *ui.Signal[bool]) {
	row := danmuRow()
	row.Children(func() {
		danmuLabel(label).Style(s.Grow(1))
		a.danmuColorWell(label, color, open)
	})
}

// danmuColorWell 是「颜色」「描边」右侧的色块：38×24 的胶囊铺满颜色，
// 点一下在下方开 ui.ColorPicker。
//
// 外观自己画，只有取色器还用 MyGo 的 ui.ColorPicker：ColorWell 的内芯
// 写死 36×20，再加 4px padding 和 1px 边，比这里 38×24 的容器还大，
// 内芯会被顶出容器，颜色也填不满。
func (a *App) danmuColorWell(label string, color *s.Color, open *ui.Signal[bool]) {
	c := ui.Current()
	well := ui.Box().Style(s.Width(danmuWellW), s.Height(danmuWellH), s.Radius(theme.RadiusXS), s.Cursor(s.CursorPointer)).Focusable().
		Label(label).Role(ui.RoleColorWell)
	inner := c.Theme().Radius / 2
	well.Draw(func(p *ui.Painter, r ui.Rect) {
		// 棋盘格垫底：描边色可能带 alpha，没有它看不出深浅。不透明的颜色
		// 会把格子全盖住，那就不画。
		if color.A < 255 {
			danmuWellCheckers(p, r, inner)
		}
		p.Fill(r, *color, inner)
		// Stroke 本来就画在矩形内侧，必须用同一个 r 和同一个半径：
		// 手动内缩再减半径会让两条弧线对不齐，圆角上多出一圈错位的
		// 描边（高 DPI 下看着是一排小点）。
		p.Border(r, danmuWellRing(*color), 1, inner)
	})
	well.OnClick(func() { open.Set(!open.Peek()) })
	ui.PopoverBase(well, open, func(panel ui.Element) {
		t := c.Theme()
		// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Column is an attribute now: put s.Direction(s.Vertical) in the element's Style, given a signal or a function of the state
		panel.Style(s.Direction(s.Vertical), s.Padding(t.Space(4)), s.Gap(t.Space(3)), s.Margin(t.Space(1), 0, 0, 0), s.Radius(t.Radius*1.5)).
			Material(glass.Glass{Tint: s.Palette.Background.Alpha(.92)}).Style(s.TextColor(s.Palette.Text)).Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Style(s.Shadow(s.BoxShadow{X: 0, Y: t.Space(1), Blur: t.Space(4), Spread: 0, Color: s.RGBA(0, 0, 0, .14)})).Style(s.Padding(t.Space(3))).Style(s.MaxWidth(s.Percent(100)))
		danmuColorView(color, a.markDirty)
	})
}

// danmuWellRing 返回色块那圈 1px 描边。
//
// 不能固定用白色：白色色块上那圈白边根本看不见，只有黑色色块显得有框。
// 按色块实际亮度挑——亮色压暗环、暗色提亮环；半透明色先和底下的棋盘格
// 合成再算，不然 20% 的白会被当成暗色。
func danmuWellRing(c s.Color) s.Color {
	lum := 0.2126*float32(c.R) + 0.7152*float32(c.G) + 0.0722*float32(c.B)
	lum = lum*float32(c.A)/255 + 255*(1-float32(c.A)/255)
	if lum > 140 {
		return theme.Black.Alpha(0.30)
	}
	return theme.MediaTrackFill
}

// danmuWellCheckers 是色块底下的灰白棋盘格。
func danmuWellCheckers(p *ui.Painter, r ui.Rect, radius float32) {
	p.Fill(r, theme.White, radius)
	p.Clip(r, radius, func() {
		for y, row := r.Y, 0; y < r.Y+r.H; y, row = y+danmuWellChecker, row+1 {
			for x, col := r.X, 0; x < r.X+r.W; x, col = x+danmuWellChecker, col+1 {
				if (row+col)%2 == 0 {
					continue
				}
				p.Fill(ui.Rect{X: x, Y: y,
					W: min(danmuWellChecker, r.X+r.W-x),
					H: min(danmuWellChecker, r.Y+r.H-y)}, s.RGB(205, 205, 205), 0)
			}
		}
	})
}

func (a *App) danmuSwitchRow(label string, on *ui.Signal[bool]) {
	c := ui.Current()
	row := danmuRow()
	row.Children(func() {
		danmuLabel(label).Style(s.Grow(1))
		t := c.Theme()
		w, h := t.Space(10), t.Space(5)
		in := t.Space(0.5)
		kh := h - 2*in
		kw := 1.3 * kh
		travel := w - 2*in - kw

		off := t.Border.Mix(t.Text, 0.15)
		sw := ui.SwitchBase(on).
			Style(s.Width(w), s.Height(h), s.Radius(h/2), s.Cursor(s.CursorPointer),
				s.Background(off),
				// 打开时底色滑到强调色：颜色过渡由样式层做，0→1 的进度
				// 不再由键控动画喂。
				s.Checked(s.Background(t.Border.Mix(t.Accent, 1))),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut}, Colors: true})).
			Label(label)

		// 按住的那一下拇指放大 15%：进度来自信号，画的时候读。
		held := ui.NewSignal(false)
		sw.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				held.Set(true)
			case ui.PointerRelease, ui.PointerCancel:
				held.Set(false)
			}
		})
		grow := ui.AnimateTo(func() float32 {
			if held.Get() {
				return 1
			}
			return 0
		}, ui.Animation{Duration: 150 * time.Millisecond})
		// 滑块位置也是样式：打开走满 travel，关着停在内侧。
		pos := ui.AnimateTo(func() float32 {
			if on.Get() {
				return 1
			}
			return 0
		}, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut})

		sw.Draw(func(p *ui.Painter, r ui.Rect) {
			g, x := grow.Peek(), pos.Peek()
			cx := r.X + in + kw/2 + x*travel
			cy := r.Y + r.H/2
			k := ui.Rect{
				X: cx - kw*(1+0.15*g)/2, Y: cy - kh*(1+0.15*g)/2,
				W: kw * (1 + 0.15*g), H: kh * (1 + 0.15*g),
			}
			rad := min(k.W, k.H) / 2
			p.Shadow(k, rad, 0, 1.5, 7, 0, s.RGBA(0, 0, 0, .1))
			p.Fill(k, theme.White, rad)
		})
		ui.Effect(func() {
			on.Get()
			grow.Get()
			pos.Get()
			sw.Repaint()
		})
	})
}

func boolToFloat(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// danmuSliderRow 是一行滑杆：标题 + 右侧当前值 + 4px 轨道（accent 进度 + 白色拇指）。
//
// 滑杆本身用 MyGo 的 ui.SliderBase——「没有外观的滑杆」（third_party/mygo/ui/base.go:182）。
// 拖动、方向键、Home/End、Step 吸附、以及无障碍树里的 role=slider 和
// aria-valuemin/valuemax/valuenow 全由它提供，外观仍然自己画。
//
// 这里原来是手搓的 4px Box + Label：屏幕上看着一模一样，读屏只会念「字体」，
// 念不出 20px，方向键按了也没反应——和音量条当年那个坑是同一个。
func (a *App) danmuSliderRow(label string, value func() string, v *ui.Signal[float64], lo, hi, step float64) {
	c := ui.Current()
	t := c.Theme()
	row := ui.Column().
		Style(s.Padding(danmuRowPadV, danmuRowPadH, danmuRowPadV, danmuRowPadH),
			s.Gap(danmuRowGap), s.Radius(danmuRowRad),
			s.Background(theme.MediaRow), s.BorderWidth(1), s.BorderColor(theme.MediaRowLine))
	thumbW, thumbH := t.Space(5), t.Space(4)
	var track ui.Element
	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			danmuLabel(label).Style(s.Grow(1))
			ui.Text(value).Style(s.FontSize(theme.TextXS), s.TextColor(theme.Accent))
		})
		track = ui.SliderBase(v, lo, hi, ui.SliderOptions{Step: step}).
			Style(s.Width(danmuSliderW), s.Height(t.Space(7)),
				s.Padding(0, thumbW/2, 0, thumbW/2)).
			FocusRing(false).Label(label)
	})

	// 按住时拇指放大 35%：进度来自信号，画的时候读。
	held := ui.NewSignal(false)
	track.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			held.Set(true)
		case ui.PointerRelease, ui.PointerCancel:
			held.Set(false)
		}
	})
	grow := ui.AnimateTo(func() float32 {
		if held.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 150 * time.Millisecond})

	track.Draw(func(p *ui.Painter, r ui.Rect) {
		cur, g := v.Peek(), grow.Peek()
		frac := float32(0)
		if hi > lo {
			frac = float32(max(0, min(1, (cur-lo)/(hi-lo))))
		}
		h, cy := t.Space(1), r.Y+t.Space(2.5)
		tx, tw := r.X+thumbW/2, max(float32(0), r.W-thumbW)
		x1 := tx + tw*frac
		p.Fill(ui.Rect{X: tx, Y: cy - h/2, W: tw, H: h}, s.Palette.Border, h/2)
		if x1 > tx {
			p.Fill(ui.Rect{X: tx, Y: cy - h/2, W: x1 - tx, H: h}, s.Palette.Accent, h/2)
		}
		// 刻度：步数太多就不画点，吸附不变。
		if step > 0 && hi > lo {
			count := float64(int((hi - lo) / step))
			if count < 61 {
				for i := 0; i <= int(count); i++ {
					x := tx + tw*float32(float64(i)*step/(hi-lo))
					p.Fill(ui.Rect{
						X: x - t.Space(0.25), Y: cy + t.Space(3),
						W: t.Space(0.5), H: t.Space(0.5),
					}, s.Palette.Border, t.Space(0.25))
				}
			}
		}
		k := ui.Rect{
			X: x1 - thumbW*(1+0.35*g)/2, Y: cy - thumbH*(1+0.35*g)/2,
			W: thumbW * (1 + 0.35*g), H: thumbH * (1 + 0.35*g),
		}
		rad := min(k.W, k.H) / 2
		p.Shadow(k, rad, 0, 1.5, 7, 0, s.RGBA(0, 0, 0, .1))
		p.Fill(k, theme.White, rad)
	})
	// 值、按住进度、焦点都会改变画面，变化时让这一块重画。
	ui.Effect(func() {
		v.Get()
		grow.Get()
		if track.FocusVisible() {
			track.DrawOver(func(p *ui.Painter, r ui.Rect) {
				cur := v.Get()
				frac := float32(0)
				if hi > lo {
					frac = float32(max(0, min(1, (cur-lo)/(hi-lo))))
				}
				cy := r.Y + t.Space(2.5)
				tx, tw := r.X+thumbW/2, max(float32(0), r.W-thumbW)
				x1 := tx + tw*frac
				k := ui.Rect{X: x1 - thumbW/2, Y: cy - thumbH/2, W: thumbW, H: thumbH}
				p.FocusRing(k, min(k.W, k.H)/2)
			})
		}
		track.Repaint()
	})
}

// formatDanmuDuration / formatDanmuArea 是滑杆右侧那串档位文案：
// 时长分 5 档、显示区域按四等分，滑杆本身存的是原始值（毫秒 / 比例）。
func formatDanmuDuration(d time.Duration) string {
	switch ms := d.Milliseconds(); {
	case ms <= 4500:
		return "极快"
	case ms <= 7500:
		return "很快"
	case ms <= 10000:
		return "标准"
	case ms <= 14000:
		return "稍慢"
	default:
		return "慢速"
	}
}

func formatDanmuArea(area float32) string {
	switch {
	case area <= 0.25:
		return "上 1/4"
	case area <= 0.5:
		return "上 1/2"
	case area <= 0.75:
		return "上 3/4"
	default:
		return "全屏"
	}
}

func millis(ms int) time.Duration { return time.Duration(ms) * time.Millisecond }
