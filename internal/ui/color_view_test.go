package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 拖到平面的底边（v=0）再拖回来，色相和饱和度必须还在。
//
// 8 位 RGB 在 v=0 时是纯黑，色相和饱和度都没地方存。以前 set() 每次都拿刚
// 写进去的 RGB 反推 HSV，于是拖到底边这一下把 h/s 抹成 0，拖回中间就成了
// 红色，色相条也跟着跳回红色。拖动期间 HSV 才是权威。
func TestColorPlaneKeepsHSVAtZeroValue(t *testing.T) {
	value := ui.NewSignal(hsvColor{h: 210, s: 1, v: 1}.color(255))
	want := rgbToHSV(value.Peek()).h

	// 元素不必挂到树上：控件在构造时就建好了子树，tester 找得到。
	view := func() { danmuColorView(value, func() {}) }
	tt := ui.NewTesterWith(view, 420, 620,
		ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})

	plane, ok := tt.Find("饱和度与明度")
	if !ok {
		t.Fatal("找不到饱和度/明度平面")
	}
	cx := plane.X + plane.W*.5

	// 拖到底边：v 掉到 0，颜色变成黑。
	tt.Press(ui.Point{X: cx, Y: plane.Y + plane.H - 1}, 0)
	tt.Frame()
	tt.Release(ui.Point{X: cx, Y: plane.Y + plane.H - 1})
	if got := rgbToHSV(value.Peek()).v; got > .02 {
		t.Fatalf("拖到底边之后明度 = %.2f，应为 0", got)
	}

	// 拖回中间：色相还是原来那一支，不是 0（红）。
	tt.Press(ui.Point{X: cx, Y: plane.Y + plane.H*.5}, 0)
	tt.Frame()
	tt.Release(ui.Point{X: cx, Y: plane.Y + plane.H*.5})
	tt.Frame()

	if c := value.Peek(); c.R == 0 && c.G == 0 && c.B == 0 {
		t.Fatal("拖回中间颜色还是黑的：这次拖动没生效，判据什么也没验到")
	}
	if got := rgbToHSV(value.Peek()).h; math.Abs(got-want) > 2 {
		t.Fatalf("拖回来之后色相 = %.1f°，应为 %.1f°", got, want)
	}
}
