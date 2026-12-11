package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// danmuColorView 是弹幕设置里的取色面板：饱和度/明度平面、色相条、
// 不透明度条、RGBA/HSBA/HSLA 切换、复制菜单，以及 R/G/B（或 H/S/B、H/S/L）、
// 十六进制、A 五格输入。返回元素和本帧的变更标记。
func danmuColorView(c *ui.Context, value *ui.Color) (ui.Element, *bool) {
	changed := new(bool)
	t := c.Theme()
	out := ui.Column(c).Width(t.Space(64)).MaxWidthPercent(100).
		MinWidth(0).Gap(t.Space(2)).Role(ui.RoleGroup)
	st := ui.Local(out, "danmu-color-view", func() colorViewState {
		return colorViewState{hsv: rgbToHSV(*value), last: *value}
	})
	if st.last != *value {
		st.hsv = rgbToHSV(*value)
		st.last = *value
	}
	// set 只写颜色，不回头重算 HSV：平面拖到底边（v=0）或左上角（s=0）时
	// 8 位 RGB 里既没有色相也没有饱和度，重算会把它们抹成 0，拖回来就变成
	// 红色、色相条跟着跳回红色。拖动期间 HSV 才是权威，RGB 只是它的投影。
	// 颜色从外面变（输入格、父级状态）时由下面两处重新喂：
	//   - st.last != *value：外部改的值，构建开头重算；
	//   - 输入格自己调 set：那是 RGB/HEX 说了算，见下面的 field。
	set := func(next ui.Color) {
		if next != *value {
			*value = next
			*changed = true
		}
		st.last = *value
	}

	out.Children(func() {
		// 饱和度 / 明度平面。
		plane := ui.Box(c).FillWidth().Height(t.Space(40)).Radius(t.Radius).
			Focusable().FocusRing(false).Role(ui.RoleSlider).Label("饱和度与明度").
			Cursor(ui.CursorCrosshair)
		_, _, held := plane.Dragged()
		var knob ui.Element
		plane.Children(func() {
			knob = ui.Box(c).Key("thumb").Absolute()
			_, _, knobHeld := knob.Dragged()
			held = held || knobHeld
		})
		target := float32(0)
		if held && !plane.IsDisabled() {
			target = 1
		}
		press := plane.Animate(0, target, 150*time.Millisecond)
		diameter := t.Space(4.5) * (1 + .15*press)
		x := st.hsv
		if !plane.IsDisabled() {
			if held {
				px, py, _ := plane.PointerPosition()
				r := plane.LayoutBounds()
				if r.W > 0 && r.H > 0 {
					x.s = float64(px / r.W)
					x.v = 1 - float64(py/r.H)
					plane.Focus()
				}
			}
			if plane.Shortcut(0, ui.KeyRight) {
				x.s += .01
			}
			if plane.Shortcut(0, ui.KeyLeft) {
				x.s -= .01
			}
			if plane.Shortcut(0, ui.KeyUp) {
				x.v += .01
			}
			if plane.Shortcut(0, ui.KeyDown) {
				x.v -= .01
			}
			x.s = max(0, min(1, x.s))
			x.v = max(0, min(1, x.v))
			if x != st.hsv {
				st.hsv = x
				set(x.color(value.A))
			}
		}
		knob.Size(diameter, diameter).LeftPercent(float32(x.s)*100).
			TopPercent(float32(1-x.v)*100).Margin(-diameter/2, 0, 0, -diameter/2)
		plane.Range(0, 100, x.s*100).Step(1).
			Value(fmt.Sprintf("%.0f%% 饱和度, %.0f%% 明度", x.s*100, x.v*100))
		focus := plane.FocusVisible()
		plane.Draw(func(p *ui.Painter, r ui.Rect) {
			hue := hsvColor{h: st.hsv.h, s: 1, v: 1}.color(255)
			p.FillGradient(r, ui.LinearGradient{From: ui.RGB(255, 255, 255), To: hue, Angle: 90}, t.Radius)
			p.FillGradient(r, ui.LinearGradient{From: ui.RGBA(0, 0, 0, 0), To: ui.RGB(0, 0, 0), Angle: 180}, t.Radius)
			cx := r.X + r.W*float32(st.hsv.s)
			cy := r.Y + r.H*float32(1-st.hsv.v)
			k := ui.Rect{X: cx - diameter/2, Y: cy - diameter/2, W: diameter, H: diameter}
			rad := k.H / 2
			p.Stroke(k, ui.RGBA(0, 0, 0, .4), rad, 3-press)
			p.Stroke(k, ui.RGBA(255, 255, 255, 1-.15*press), rad, 2-press)
			if focus {
				p.FocusRing(r, [4]float32{t.Radius, t.Radius, t.Radius, t.Radius})
			}
		})

		// 色相条。
		h := st.hsv.h
		hs := colorChannel(c, &h, 360, "色相", func(p *ui.Painter, r ui.Rect) {
			for i := 0; i < 6; i++ {
				a := hsvColor{h: float64(i) * 60, s: 1, v: 1}.color(255)
				b := hsvColor{h: float64(i+1) * 60, s: 1, v: 1}.color(255)
				p.FillGradient(ui.Rect{X: r.X + r.W*float32(i)/6, Y: r.Y, W: r.W/6 + .5, H: r.H},
					ui.LinearGradient{From: a, To: b, Angle: 90}, 0)
			}
		})
		if hs.Changed() {
			st.hsv.h = h
			set(st.hsv.color(value.A))
		}
		// 不透明度条。
		a := float64(value.A) / 255
		as := colorChannel(c, &a, 1, "不透明度", func(p *ui.Painter, r ui.Rect) {
			paintChecks(p, r, t.Space(1.5))
			p.FillGradient(r, ui.LinearGradient{From: value.Alpha(0), To: value.Alpha(1), Angle: 90}, 0)
		})
		if as.Changed() {
			next := *value
			next.A = uint8(math.Round(a * 255))
			set(next)
		}

		// 格式与复制。
		labels := [...]string{"RGBA", "HSBA", "HSLA"}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			format := ui.ButtonBase(c).Padding(0).Label("颜色格式")
			format.Menu(func(m *ui.Menu) {
				for i, label := range labels {
					if m.Item(label).Checked(st.format == i).Chosen() {
						st.format = i
					}
				}
			})
			format.Children(func() {
				ui.Text(c, labels[st.format]).SingleLine()
				ui.Icon(c, iconChevron).Size(t.Space(3), t.Space(3)).TextColor(t.TextMuted)
			})
			ui.Box(c).Grow(1)
			copyBtn := ui.ButtonBase(c).Label("复制颜色").Size(t.Space(6), t.Space(6)).Padding(t.Space(1.5))
			copyBtn.Children(func() {
				ui.Icon(c, iconCopy).Size(t.Space(3), t.Space(3)).TextColor(t.TextMuted)
			})
			copyBtn.Menu(func(m *ui.Menu) {
				for _, f := range []string{"RGBA", "HSBA", "HSLA", "HEX"} {
					if m.Item(f).Chosen() {
						c.WriteClipboard(colorCopyText(*value, f))
					}
				}
			})
		})

		// 输入格。这里给的颜色是外部输入（RGB / HEX / HSV 都先落成 RGB），
		// HSV 得跟着它走，否则平面和色相条停在旧色上。
		field := func(i int, label string) {
			colorField(c, st, value, i, label, func(next ui.Color) {
				if next == *value {
					return
				}
				set(next)
				st.hsv = rgbToHSV(next)
			})
		}
		var names [3]string
		switch st.format {
		case 1:
			names = [3]string{"H", "S", "B"}
		case 2:
			names = [3]string{"H", "S", "L"}
		default:
			names = [3]string{"R", "G", "B"}
		}
		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			for i, label := range names {
				field(i, label)
			}
		})
		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			field(3, "#")
			field(4, "A")
		})
	})
	return out, changed
}

// colorChannel 是一条 20 高的色带滑杆。
func colorChannel(c *ui.Context, value *float64, hi float64, label string, paint func(*ui.Painter, ui.Rect)) ui.Element {
	t := c.Theme()
	d := t.Space(5)
	var e ui.Element
	ui.Box(c).FillWidth().Height(d).Children(func() {
		e = ui.SliderBase(c, value, 0, hi).Absolute().Left(-d / 2).Right(-d / 2).
			Height(d).PaddingX(d / 2).Label(label).FocusRing(false)
	})
	e.Changed()
	fraction := float32(*value / hi)
	_, _, held := e.Dragged()
	target := float32(0)
	if held && !e.IsDisabled() {
		target = 1
	}
	grow := e.Animate(0, target, 150*time.Millisecond)
	focus := e.FocusVisible()
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		bar := ui.Rect{X: r.X + d/2, Y: r.Y + d*.2, W: max(0, r.W-d), H: d * .6}
		p.Clip(bar, bar.H/2, func() { paint(p, bar) })
		x, y := bar.X+bar.W*fraction, r.Y+d/2
		w, hh := t.Space(1.5)*(1+.35*grow), t.Space(4)*(1+.35*grow)
		k := ui.Rect{X: x - w/2, Y: y - hh/2, W: w, H: hh}
		rad := min(k.W, k.H) / 2
		p.Shadow(k, rad, 0, 1.5, 7, 0, ui.RGBA(0, 0, 0, .1))
		p.Fill(k, theme.White, rad)
		if grow > 0 {
			p.Stroke(k, ui.RGBA(0, 0, 0, .4*grow), rad, 2)
			p.Stroke(k, ui.RGBA(255, 255, 255, .85*grow), rad, 1)
		}
		if focus {
			p.FocusRing(k, [4]float32{rad, rad, rad, rad})
		}
	})
	return e
}

func colorField(c *ui.Context, st *colorViewState, value *ui.Color, i int, label string, set func(ui.Color)) {
	t := c.Theme()
	weight := float32(1)
	if i == 3 {
		weight = 2
	}
	box := ui.Box(c).MinWidth(0).Grow(weight).Width(0)
	draft := ui.Local(box, "danmu-color-field", func() string { return colorFieldText(*value, st.format, i) })
	focused := ui.Local(box, "danmu-color-field-focus", func() bool { return false })
	box.Children(func() {
		row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).
			Padding(t.Space(1.5), t.Space(2.5)).Radius(t.Radius).
			Background(t.Surface.Alpha(0.5)).Border(1, t.Border)
		var in ui.Element
		row.Children(func() {
			ui.Text(c, label).FontSize(t.FontSize).TextColor(t.TextMuted)
			in = ui.TextInputBase(c, draft).Grow(1).MinWidth(0).Label(label).FocusRing(false)
		})
		if in.Focused() {
			row.BorderColor(t.Accent)
		}
		if *focused && !in.Focused() {
			*draft = colorFieldText(*value, st.format, i)
		}
		*focused = in.Focused()
		if !in.Focused() {
			if want := colorFieldText(*value, st.format, i); *draft != want {
				*draft = want
			}
		} else if in.Changed() {
			if next, ok := parseColorField(*draft, *value, st.format, i); ok {
				set(next)
			}
		}
	})
}

type colorViewState struct {
	hsv    hsvColor
	last   ui.Color
	format int
}

type hsvColor struct{ h, s, v float64 }

func colorFieldText(c ui.Color, format, i int) string {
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

func parseColorField(text string, cur ui.Color, format, i int) (ui.Color, bool) {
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

func parseHexColor(s string, alpha uint8) (ui.Color, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 && len(s) != 8 {
		return ui.Color{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return ui.Color{}, false
	}
	if len(s) == 8 {
		alpha = uint8(v)
		v >>= 8
	}
	return ui.Color{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: alpha}, true
}

func colorCopyText(c ui.Color, format string) string {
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

func rgbToHSV(c ui.Color) hsvColor {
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

func (x hsvColor) color(alpha uint8) ui.Color {
	ch := func(n float64) uint8 {
		k := math.Mod(n+x.h/60, 6)
		v := x.v * (1 - x.s*max(0, min(k, 4-k, 1)))
		return uint8(math.Round(max(0, min(1, v)) * 255))
	}
	return ui.Color{R: ch(5), G: ch(3), B: ch(1), A: alpha}
}

type hslColor struct{ h, s, l float64 }

func hsvToHSL(x hsvColor) hslColor {
	l := x.v * (1 - x.s/2)
	s := 0.0
	if l > 0 && l < 1 {
		s = (x.v - l) / min(l, 1-l)
	}
	return hslColor{h: x.h, s: s, l: l}
}

func hslToRGB(x hslColor, alpha uint8) ui.Color {
	k := func(n float64) float32 {
		t := math.Mod(n+x.h/30, 12)
		a := x.s * min(x.l, 1-x.l)
		return float32(x.l - a*max(-1, min(t-3, 9-t, 1)))
	}
	return ui.Color{
		R: uint8(math.Round(float64(k(0)) * 255)),
		G: uint8(math.Round(float64(k(8)) * 255)),
		B: uint8(math.Round(float64(k(4)) * 255)),
		A: alpha,
	}
}

// paintChecks 画透明色底下的白灰棋盘格。
func paintChecks(p *ui.Painter, r ui.Rect, size float32) {
	p.Fill(r, ui.RGB(255, 255, 255), 0)
	for row, y := 0, r.Y; y < r.Y+r.H; row, y = row+1, y+size {
		for col, x := 0, r.X; x < r.X+r.W; col, x = col+1, x+size {
			if (row+col)%2 == 0 {
				continue
			}
			p.Fill(ui.Rect{
				X: x, Y: y,
				W: min(size, r.X+r.W-x),
				H: min(size, r.Y+r.H-y),
			}, ui.RGB(205, 205, 205), 0)
		}
	}
}
