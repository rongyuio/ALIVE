package ui

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// spinner 是一个不确定进度的转圈指示器：整圈用主题边框色打底，一段 90° 的
// accent 弧绕圈转，1.4 秒一圈。缩到 14px 也还是同一套比例。
//
// MyGo 自带的 Spinner 是十二根辐条那种（AppKit 风格），和这个不是一套，
// 所以这里自己画。Path 没有弧线原语，用每象限一段三次贝塞尔逼近。
func spinner(size float32) ui.Element {
	return spinnerTint(size, theme.Accent)
}

// spinPeriod 是一圈的时间。
const spinPeriod = 1400 * time.Millisecond

// spinnerTint 是指定弧色的圆环，用于需要更安静的地方（比如封面占位）。
//
// base 可以是常量也可以是主题色令牌（读配色的函数）。
func spinnerTint[B s.ColorValue](size float32, base B) ui.Element {
	c := ui.Current()
	el := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Role(ui.RoleProgress).Range(0, 1, -1)
	// ui.Loop 在视图建一次，之后每帧由它自己推进；0→1 就是一圈的进度。
	spin := ui.Loop(spinPeriod, ui.Linear)
	// 读一次：转不转是当下那档设置，设置变了外壳整棵树会重建。
	reduce := ui.Untrack(c.Preferences).ReduceMotion

	el.Draw(func(p *ui.Painter, r ui.Rect) {
		d := min(r.W, r.H)
		if d <= 0 {
			return
		}
		stroke := min(float32(3), d/4)
		rad := (d - stroke) / 2
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		var track ui.Path
		track.Circle(cx, cy, rad)
		p.StrokePath(&track, stroke, colorNow(theme.Border))

		// Peek：Draw 不是绑定，每帧画完自己再要下一帧。
		start := float32(-math.Pi/2) + spin.Peek()*2*math.Pi
		if reduce {
			start = float32(-math.Pi/2) + 0.25*2*math.Pi
		}
		var arc ui.Path
		arcTo(&arc, cx, cy, rad, float64(start), math.Pi/2)
		p.StrokePath(&arc, stroke, colorNow(base))
		// 相位只在这里读：Draw 不是绑定，读一个 Animated 不会自己重画。
		// 每帧画完再要下一帧，环才真的转起来（减动效下相位是定的，不要）。
		if !reduce {
			p.RepaintNext()
		}
	})
	return el
}

// arcTo 把一段圆弧加进 path，用每象限一段的三次贝塞尔逼近。
func arcTo(path *ui.Path, cx, cy, rad float32, start, sweep float64) {
	point := func(a float64) (float32, float32) {
		return cx + rad*float32(math.Cos(a)), cy + rad*float32(math.Sin(a))
	}
	x, y := point(start)
	path.MoveTo(x, y)
	steps := int(math.Ceil(sweep / (math.Pi / 2)))
	delta := sweep / float64(steps)
	k := float32(4.0/3*math.Tan(delta/4)) * rad
	for i := 0; i < steps; i++ {
		a, b := start+float64(i)*delta, start+float64(i+1)*delta
		x0, y0 := point(a)
		x1, y1 := point(b)
		path.CubeTo(
			x0-k*float32(math.Sin(a)), y0+k*float32(math.Cos(a)),
			x1+k*float32(math.Sin(b)), y1-k*float32(math.Cos(b)),
			x1, y1,
		)
	}
}
