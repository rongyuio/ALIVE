package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// danmuColorView 是弹幕设置里的取色面板：饱和度/明度平面、色相条、
// 不透明度条、RGBA/HSBA/HSLA 切换、复制菜单，以及 R/G/B（或 H/S/B、H/S/L）、
// 十六进制、A 五格输入。
//
// 1.0 的视图只建一次，所以拖动、格式、每个输入格的草稿全都活在信号里：
// 平面用 OnPointer 收按下/移动/抬起，画的部分读信号；输入格改完调 onChange
// 让调用方标脏落盘。
//
// HSV 才是拖动期间的权威，RGB 只是它的投影：平面拖到底边（v=0）或左上角
// （s=0）时 8 位 RGB 里既没有色相也没有饱和度，每次 set 都反推一遍会把它们
// 抹成 0，拖回来就变成红色、色相条跟着跳。见 TestColorPlaneKeepsHSVAtZeroValue。
func danmuColorView(value *ui.Signal[style.Color], onChange func()) ui.Element {
	c := ui.Current()
	// 读一次：尺寸按当前窗口主题的度量算。
	t := ui.Untrack(c.Theme)

	hsv := ui.NewSignal(rgbToHSV(value.Peek()))
	format := ui.NewSignal(0)

	out := ui.Column().
		Style(style.Width(t.Space(64)), style.MaxWidth(style.Percent(100)),
			style.MinWidth(0), style.Gap(t.Space(2))).
		Role(ui.RoleGroup)

	// 颜色一变就推进版本号：滑杆的绘制闭包读的是 *value 指针，不盯信号，
	// 不靠它通知就只会重画圆钮，色带停在旧颜色上（改动前不透明度条一直
	// 画着初始白色）。
	colorVer := ui.NewSignal(0)

	// 五格输入各一枚草稿：聚焦期间草稿归用户，失焦后回到颜色本身。
	// 初值直接给：建视图期间写信号会被告警，首帧的草稿该按初始格式算好。
	var drafts [5]*ui.Signal[string]
	for i := range drafts {
		drafts[i] = ui.NewSignal(colorFieldText(value.Peek(), 0, i))
	}
	syncDrafts := func() {
		f := format.Peek()
		for i := range drafts {
			drafts[i].Set(colorFieldText(value.Peek(), f, i))
		}
	}

	set := func(next style.Color) {
		if next != value.Peek() {
			value.Set(next)
			colorVer.Update(func(v int) int { return v + 1 })
			onChange()
		}
		syncDrafts()
	}

	out.Children(func() {
		// ---- 饱和度 / 明度平面 ----
		plane := ui.Box().
			Style(style.Width(style.Fill), style.Height(t.Space(40)), style.Radius(t.Radius),
				style.Cursor(style.CursorCrosshair), style.Overflow(style.Clip)).
			Focusable().FocusRing(false).Role(ui.RoleSlider).Label("饱和度与明度")

		held := ui.NewSignal(false)
		// 按下即定位，移动即跟随；X/Y 是元素自己盒子里的坐标，不用再问布局。
		apply := func(ev ui.PointerEvent) {
			box := plane.LayoutBounds()
			if box.W <= 0 || box.H <= 0 {
				return
			}
			x := hsv.Peek()
			x.s = max(0, min(1, float64(ev.X/box.W)))
			x.v = max(0, min(1, 1-float64(ev.Y/box.H)))
			if x == hsv.Peek() {
				return
			}
			hsv.Set(x)
			set(x.color(value.Peek().A))
		}
		plane.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				held.Set(true)
				plane.Focus()
				apply(ev)
			case ui.PointerMove:
				if held.Peek() && ev.Button == 0 {
					apply(ev)
				}
			case ui.PointerRelease, ui.PointerCancel:
				held.Set(false)
			}
		})
		// 方向键微调：0.01 一格，按住 Shift 不变（和原来一致）。
		nudge := func(ds, dv float64) func() {
			return func() {
				x := hsv.Peek()
				x.s = max(0, min(1, x.s+ds))
				x.v = max(0, min(1, x.v+dv))
				hsv.Set(x)
				set(x.color(value.Peek().A))
			}
		}
		plane.OnShortcut(0, ui.KeyRight, nudge(.01, 0))
		plane.OnShortcut(0, ui.KeyLeft, nudge(-.01, 0))
		plane.OnShortcut(0, ui.KeyUp, nudge(0, .01))
		plane.OnShortcut(0, ui.KeyDown, nudge(0, -.01))

		// 按下的那一下光圈放大 15%：从 0 走到 1，150ms。
		press := ui.AnimateTo(func() float32 {
			if held.Get() {
				return 1
			}
			return 0
		}, ui.Animation{Duration: 150 * time.Millisecond})

		plane.Range(0, 100, func() float64 { return hsv.Get().s * 100 }).Step(1).
			Value(func() string {
				x := hsv.Get()
				return fmt.Sprintf("%.0f%% 饱和度, %.0f%% 明度", x.s*100, x.v*100)
			})
		plane.Draw(func(p *ui.Painter, r ui.Rect) {
			x := hsv.Peek()
			g := press.Peek()
			diameter := t.Space(4.5) * (1 + .15*g)
			hue := hsvColor{h: x.h, s: 1, v: 1}.color(255)
			p.FillGradient(r, ui.LinearGradient{From: style.RGB(255, 255, 255), To: hue, Angle: 90}, t.Radius)
			p.FillGradient(r, ui.LinearGradient{From: style.RGBA(0, 0, 0, 0), To: style.RGB(0, 0, 0), Angle: 180}, t.Radius)
			cx := r.X + r.W*float32(x.s)
			cy := r.Y + r.H*float32(1-x.v)
			k := ui.Rect{X: cx - diameter/2, Y: cy - diameter/2, W: diameter, H: diameter}
			rad := k.H / 2
			p.Border(k, style.RGBA(0, 0, 0, .4), 3-g, rad)
			p.Border(k, style.RGBA(255, 255, 255, 1-.15*g), 2-g, rad)
		})
		// 画的内容读的是信号与焦点，变了得让引擎重画这一块。
		ui.Effect(func() {
			hsv.Get()
			press.Get()
			if plane.FocusVisible() {
				plane.DrawOver(func(p *ui.Painter, r ui.Rect) { p.FocusRing(r, t.Radius) })
			} else {
				// DrawOver 不会自己消失：失焦后必须显式清掉，否则焦点环留在元素上。
				plane.DrawOver(nil)
			}
			plane.Repaint()
		})

		// ---- 色相条 ----
		h := ui.NewSignal(hsv.Peek().h)
		ui.Watch(h.Get, func(v, _ float64) {
			x := hsv.Peek()
			if x.h == v {
				return
			}
			x.h = v
			hsv.Set(x)
			set(x.color(value.Peek().A))
		})
		colorChannel(h, colorVer, 360, "色相", func(p *ui.Painter, r ui.Rect) {
			for i := 0; i < 6; i++ {
				a := hsvColor{h: float64(i) * 60, s: 1, v: 1}.color(255)
				b := hsvColor{h: float64(i+1) * 60, s: 1, v: 1}.color(255)
				p.FillGradient(ui.Rect{X: r.X + r.W*float32(i)/6, Y: r.Y, W: r.W/6 + .5, H: r.H},
					ui.LinearGradient{From: a, To: b, Angle: 90}, 0)
			}
		})

		// ---- 不透明度条 ----
		alpha := ui.NewSignal(float64(value.Peek().A) / 255)
		ui.Watch(alpha.Get, func(v, _ float64) {
			next := value.Peek()
			next.A = uint8(math.Round(max(0, min(1, v)) * 255))
			set(next)
		})
		colorChannel(alpha, colorVer, 1, "不透明度", func(p *ui.Painter, r ui.Rect) {
			paintChecks(p, r, t.Space(1.5))
			p.FillGradient(r, ui.LinearGradient{From: value.Peek().Alpha(0), To: value.Peek().Alpha(1), Angle: 90}, 0)
		})

		// ---- 格式与复制 ----
		labels := [...]string{"RGBA", "HSBA", "HSLA"}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			fbtn := ui.ButtonBase().Style(style.Padding(0)).Label("颜色格式")
			fbtn.Menu(func(m *ui.Menu) {
				for i, label := range labels {
					i := i
					m.Item(label).Checked(format.Peek() == i).OnClick(func() {
						format.Set(i)
						syncDrafts()
					})
				}
			})
			fbtn.Children(func() {
				ui.Text(func() string { return labels[format.Get()] }).Style(style.SingleLine(true))
				ui.Icon(iconChevron).
					Style(style.Width(t.Space(3)), style.Height(t.Space(3)), style.TextColor(style.Palette.TextMuted))
			})
			ui.Box().Style(style.Grow(1))
			copyBtn := ui.ButtonBase().Label("复制颜色").
				Style(style.Width(t.Space(6)), style.Height(t.Space(6)), style.Padding(t.Space(1.5)))
			copyBtn.Children(func() {
				ui.Icon(iconCopy).
					Style(style.Width(t.Space(3)), style.Height(t.Space(3)), style.TextColor(style.Palette.TextMuted))
			})
			copyBtn.Menu(func(m *ui.Menu) {
				for _, f := range []string{"RGBA", "HSBA", "HSLA", "HEX"} {
					f := f
					m.Item(f).OnClick(func() { c.WriteClipboard(colorCopyText(value.Peek(), f)) })
				}
			})
		})

		// ---- 五格输入 ----
		field := func(i int, label string) {
			colorField(drafts[i], label, func() string {
				return colorFieldText(value.Peek(), format.Peek(), i)
			}, func(text string) {
				next, ok := parseColorField(text, value.Peek(), format.Peek(), i)
				if !ok {
					return
				}
				set(next)
				// 输入格说了算：HSV 跟着 RGB 走，否则平面和色相条停在旧色上。
				hsv.Set(rgbToHSV(next))
				h.Set(hsv.Peek().h)
				alpha.Set(float64(next.A) / 255)
			})
		}
		// 三格/两格的标签与字段随格式换代：格式从 RGBA 切到 HSBA/HSLA 时，
		// 三个分量名和草稿单位都换，不能停在建视图那一刻的 R/G/B。
		ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
			ui.DynamicOn(format.Get, func(f int) {
				names := [3]string{"R", "G", "B"}
				switch f {
				case 1:
					names = [3]string{"H", "S", "B"}
				case 2:
					names = [3]string{"H", "S", "L"}
				}
				for i, label := range names {
					field(i, label)
				}
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
			ui.DynamicOn(format.Get, func(int) {
				field(3, "#")
				field(4, "A")
			})
		})
	})
	return out
}

// colorChannel 是一条 20 高的色带滑杆。值放在信号里，滑杆自己收发。
func colorChannel(value *ui.Signal[float64], colorVer *ui.Signal[int], hi float64, label string, paint func(*ui.Painter, ui.Rect)) ui.Element {
	c := ui.Current()
	// 读一次：尺寸按当前窗口主题的度量算。
	t := ui.Untrack(c.Theme)
	d := t.Space(5)

	var e ui.Element
	ui.Box().Style(style.Width(style.Fill), style.Height(d)).Children(func() {
		e = ui.SliderBase(value, 0, hi).
			Style(style.Position(style.Absolute), style.Left(-d/2), style.Right(-d/2),
				style.Height(d), style.Padding(0, d/2, 0, d/2)).
			Label(label).FocusRing(false)
	})

	held := ui.NewSignal(false)
	e.OnPointer(func(ev ui.PointerEvent) {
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

	e.Draw(func(p *ui.Painter, r ui.Rect) {
		g := grow.Peek()
		fraction := float32(value.Peek() / hi)
		bar := ui.Rect{X: r.X + d/2, Y: r.Y + d*.2, W: max(0, r.W-d), H: d * .6}
		p.Clip(bar, bar.H/2, func() { paint(p, bar) })
		x, y := bar.X+bar.W*fraction, r.Y+d/2
		w, hh := t.Space(1.5)*(1+.35*g), t.Space(4)*(1+.35*g)
		k := ui.Rect{X: x - w/2, Y: y - hh/2, W: w, H: hh}
		rad := min(k.W, k.H) / 2
		p.Shadow(k, rad, 0, 1.5, 7, 0, style.RGBA(0, 0, 0, .1))
		p.Fill(k, theme.White, rad)
		if g > 0 {
			p.Border(k, style.RGBA(0, 0, 0, .4*g), 2, rad)
			p.Border(k, style.RGBA(255, 255, 255, .85*g), 1, rad)
		}
	})
	ui.Effect(func() {
		value.Get()
		colorVer.Get()
		grow.Get()
		if e.FocusVisible() {
			e.DrawOver(func(p *ui.Painter, r ui.Rect) {
				d := c.Theme().Space(5)
				// Peek：Draw 不是绑定，外面那条 Effect 读同一个信号并 Repaint。
				k := ui.Rect{X: r.X + d/2 + (r.W-d)*float32(value.Peek()/hi) - 4, Y: r.Y + d/2 - 4, W: 8, H: 8}
				p.FocusRing(k, 4)
			})
		} else {
			// DrawOver 不会自己消失：失焦后必须显式清掉。
			e.DrawOver(nil)
		}
		e.Repaint()
	})
	return e
}

func colorField(draft *ui.Signal[string], label string, reset func() string, commit func(string)) ui.Element {
	c := ui.Current()
	// 读一次：尺寸按当前窗口主题的度量算。
	t := ui.Untrack(c.Theme)
	weight := float32(1)
	if label == "#" {
		weight = 2
	}
	box := ui.Box().Style(style.MinWidth(0), style.Grow(weight), style.Width(0))
	box.Children(func() {
		row := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center),
			style.Gap(t.Space(2)), style.Padding(t.Space(1.5), t.Space(2.5)), style.Radius(t.Radius),
			style.Background(style.Palette.Surface.Alpha(0.5)),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Dynamic(func() style.Attr {
				return style.FocusWithin(style.BorderColor(colorNow(theme.Accent)))
			}),
			ui.Animate(&ui.Transition{Animation: theme.Chrome(), Colors: true}))
		row.Children(func() {
			ui.Text(label).Style(style.FontSize(t.FontSize), style.TextColor(style.Palette.TextMuted))
			in := ui.TextInputBase(draft).
				Style(style.Grow(1), style.MinWidth(0)).
				Label(label).FocusRing(false)
			// 键入即生效：值和草稿由输入框自己写，这里只把词换成颜色。
			in.OnChange(func() { commit(draft.Peek()) })
			// 失焦时把格子的显示恢复到当前值的合法文本：以前只认 OnChange，
			// 输一串非法字符、再把焦点移走，格子里就一直留着那句废词。
			in.OnFocusLeave(func() {
				want := reset()
				if draft.Peek() != want {
					draft.Set(want)
				}
			})
		})
	})
	return box
}

func colorFieldText(c style.Color, format, i int) string {
	switch i {
	case 0:
		if format == 1 || format == 2 {
			return fmt.Sprintf("%.0f", rgbToHSV(c).h)
		}
		return strconv.Itoa(int(c.R))
	case 1:
		if format == 1 {
			return fmt.Sprintf("%.0f%%", rgbToHSV(c).s*100)
		}
		if format == 2 {
			return fmt.Sprintf("%.0f%%", hsvToHSL(rgbToHSV(c)).s*100)
		}
		return strconv.Itoa(int(c.G))
	case 2:
		if format == 1 {
			return fmt.Sprintf("%.0f%%", rgbToHSV(c).v*100)
		}
		if format == 2 {
			return fmt.Sprintf("%.0f%%", hsvToHSL(rgbToHSV(c)).l*100)
		}
		return strconv.Itoa(int(c.B))
	case 3:
		return fmt.Sprintf("%02X%02X%02X", c.R, c.G, c.B)
	default:
		return fmt.Sprintf("%.0f%%", float64(c.A)*100/255)
	}
}

func parseColorField(text string, cur style.Color, format, i int) (style.Color, bool) {
	text = strings.TrimSpace(text)
	num := func(s string) (float64, bool) {
		s = strings.TrimSuffix(strings.TrimSpace(s), "%")
		v, err := strconv.ParseFloat(s, 64)
		return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
	}
	if i == 3 {
		return parseHexColor(text, cur.A)
	}
	if i == 4 {
		v, ok := num(text)
		if !ok {
			return cur, false
		}
		next := cur
		next.A = uint8(math.Round(max(0, min(100, v)) * 255 / 100))
		return next, true
	}
	v, ok := num(text)
	if !ok {
		return cur, false
	}
	switch format {
	case 1:
		h := rgbToHSV(cur)
		switch i {
		case 0:
			h.h = math.Mod(max(0, min(360, v)), 360)
		case 1:
			h.s = max(0, min(100, v)) / 100
		case 2:
			h.v = max(0, min(100, v)) / 100
		}
		return h.color(cur.A), true
	case 2:
		l := hsvToHSL(rgbToHSV(cur))
		switch i {
		case 0:
			l.h = math.Mod(max(0, min(360, v)), 360)
		case 1:
			l.s = max(0, min(100, v)) / 100
		case 2:
			l.l = max(0, min(100, v)) / 100
		}
		return hslToRGB(l, cur.A), true
	default:
		next := cur
		ch := []*uint8{&next.R, &next.G, &next.B}[i]
		*ch = uint8(math.Round(max(0, min(255, v))))
		return next, true
	}
}

func parseHexColor(s string, alpha uint8) (style.Color, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 && len(s) != 8 {
		return style.Color{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return style.Color{}, false
	}
	if len(s) == 8 {
		alpha = uint8(v)
		v >>= 8
	}
	return colorFromBytes(uint8(v>>16), uint8(v>>8), uint8(v), alpha), true
}

func colorCopyText(c style.Color, format string) string {
	h := rgbToHSV(c)
	l := hsvToHSL(h)
	switch format {
	case "HSBA":
		return fmt.Sprintf("hsba(%.0f, %.0f%%, %.0f%%, %.0f%%)", h.h, h.s*100, h.v*100, float64(c.A)*100/255)
	case "HSLA":
		return fmt.Sprintf("hsla(%.0f, %.0f%%, %.0f%%, %.0f%%)", l.h, l.s*100, l.l*100, float64(c.A)*100/255)
	case "HEX":
		return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %.2f)", c.R, c.G, c.B, float64(c.A)/255)
}

func rgbToHSV(c style.Color) hsvColor {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	d := hi - lo
	x := hsvColor{v: hi}
	if hi > 0 {
		x.s = d / hi
	}
	if d == 0 {
		return x
	}
	switch hi {
	case r:
		x.h = math.Mod((g-b)/d+6, 6) * 60
	case g:
		x.h = ((b-r)/d + 2) * 60
	default:
		x.h = ((r-g)/d + 4) * 60
	}
	return x
}

func (x hsvColor) color(alpha uint8) style.Color {
	ch := func(n float64) uint8 {
		k := math.Mod(n+x.h/60, 6)
		v := x.v * (1 - x.s*max(0, min(k, 4-k, 1)))
		return uint8(math.Round(max(0, min(1, v)) * 255))
	}
	return colorFromBytes(ch(5), ch(3), ch(1), alpha)
}

// hsvColor 是色相 / 饱和度 / 明度三联，全在 0–1（色相 0–360）。
// 拖动期间它是权威：8 位 RGB 在 v=0 时存不下色相与饱和度。
type hsvColor struct{ h, s, v float64 }

type hslColor struct{ h, s, l float64 }

func hsvToHSL(x hsvColor) hslColor {
	l := x.v * (1 - x.s/2)
	s := 0.0
	if l > 0 && l < 1 {
		s = (x.v - l) / min(l, 1-l)
	}
	return hslColor{h: x.h, s: s, l: l}
}

func hslToRGB(x hslColor, alpha uint8) style.Color {
	k := func(n float64) float32 {
		t := math.Mod(n+x.h/30, 12)
		a := x.s * min(x.l, 1-x.l)
		return float32(x.l - a*max(-1, min(t-3, 9-t, 1)))
	}
	return colorFromBytes(
		uint8(math.Round(float64(k(0))*255)),
		uint8(math.Round(float64(k(8))*255)),
		uint8(math.Round(float64(k(4))*255)),
		alpha,
	)
}

// paintChecks 画透明色底下的白灰棋盘格。
func paintChecks(p *ui.Painter, r ui.Rect, size float32) {
	p.Fill(r, style.RGB(255, 255, 255), 0)
	for row, y := 0, r.Y; y < r.Y+r.H; row, y = row+1, y+size {
		for col, x := 0, r.X; x < r.X+r.W; col, x = col+1, x+size {
			if (row+col)%2 == 0 {
				continue
			}
			p.Fill(ui.Rect{
				X: x, Y: y,
				W: min(size, r.X+r.W-x),
				H: min(size, r.Y+r.H-y),
			}, style.RGB(205, 205, 205), 0)
		}
	}
}
