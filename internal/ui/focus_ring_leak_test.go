package ui

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// assertFocusRingClears 量三帧：聚焦前、聚焦后、焦点移走后。
//
// Element.DrawOver 不会自己消失：旧写法只在 FocusVisible 时调 DrawOver，
// 失焦那一帧不显式 DrawOver(nil)，焦点环就留在元素上。聚焦后元素周围一带
// 必须有像素变化（环真的画出来了），焦点移走后的下一帧整带必须恢复成聚焦前
// 的样子（环真的清掉了）。
func assertFocusRingClears(t *testing.T, tt *ui.Tester, label, other string) {
	t.Helper()
	box, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %q：%q", label, tt.Texts())
	}
	region := image.Rect(int(box.X)-8, int(box.Y)-8, int(box.X+box.W)+8, int(box.Y+box.H)+8)
	before := tt.Image()
	region = region.Intersect(before.Bounds())

	if err := tt.Focus(label); err != nil {
		t.Fatalf("聚焦 %q：%v", label, err)
	}
	focused := tt.Image()
	appeared := 0
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			if !sameRGB(before, focused, x, y) {
				appeared++
			}
		}
	}
	if appeared == 0 {
		t.Fatalf("聚焦 %q 后焦点环没出现", label)
	}

	if err := tt.Focus(other); err != nil {
		t.Fatalf("聚焦 %q：%v", other, err)
	}
	after := tt.Image()
	leaked := 0
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			if !sameRGB(before, after, x, y) {
				leaked++
			}
		}
	}
	if leaked > 0 {
		t.Fatalf("焦点移走后 %q 周围还有 %d 像素没恢复：焦点环泄漏", label, leaked)
	}
}

func sameRGB(a, b *image.RGBA, x, y int) bool {
	ar, ag, ab, aa := a.RGBAAt(x, y).RGBA()
	br, bg, bb, ba := b.RGBAAt(x, y).RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

// 取色平面失焦后焦点环要消失。
func TestFocusRingClearsOnColorPlane(t *testing.T) {
	value := ui.NewSignal(hsvColor{h: 210, s: .8, v: .8}.color(255))
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(20)).Children(func() {
			danmuColorView(value, func() {})
			ui.Box().Style(s.Width(30), s.Height(30), s.Background(theme.BgPrimary)).Focusable().Label("别处")
		})
	}, 420, 760)
	assertFocusRingClears(t, tt, "饱和度与明度", "别处")
}

// 色相条的焦点环画在圆钮上，失焦后同样要消失。
func TestFocusRingClearsOnColorChannel(t *testing.T) {
	value := ui.NewSignal(hsvColor{h: 210, s: .8, v: .8}.color(255))
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(20)).Children(func() {
			danmuColorView(value, func() {})
			ui.Box().Style(s.Width(30), s.Height(30), s.Background(theme.BgPrimary)).Focusable().Label("别处")
		})
	}, 420, 760)
	assertFocusRingClears(t, tt, "色相", "别处")
}

// 弹幕设置滑杆的焦点环同样不能留。
func TestFocusRingClearsOnDanmuSlider(t *testing.T) {
	a := newApp()
	v := ui.NewSignal(.5)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(30), s.Background(theme.MediaPanel)).Children(func() {
			a.danmuSliderRow("滑杆甲", func() string { return "" }, v, 0, 1, 0)
			ui.Box().Style(s.Width(30), s.Height(30)).Focusable().Label("别处")
		})
	}, 320, 200)
	// 滑杆的标题文字和滑杆同名，Find 拿到的是文字；按 role 取滑杆自己的盒子，
	// 键盘 Tab 移焦点（指针点出来的焦点不显示焦点环）。
	info, ok := tt.AccessByRole(ui.RoleSlider, "滑杆甲")
	if !ok {
		t.Fatal("找不到滑杆")
	}
	box := info.Bounds
	region := image.Rect(int(box.X)-8, int(box.Y)-8, int(box.X+box.W)+8, int(box.Y+box.H)+8)
	before := tt.Image()
	region = region.Intersect(before.Bounds())

	tt.Key(0, ui.KeyTab)
	focused := tt.Image()
	if ringDiff(before, focused, region) == 0 {
		t.Fatal("聚焦滑杆后焦点环没出现")
	}
	tt.Key(0, ui.KeyTab)
	after := tt.Image()
	if leaked := ringDiff(before, after, region); leaked > 0 {
		t.Fatalf("焦点移走后滑杆周围还有 %d 像素没恢复：焦点环泄漏", leaked)
	}
}

func ringDiff(a, b *image.RGBA, region image.Rectangle) int {
	n := 0
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			if !sameRGB(a, b, x, y) {
				n++
			}
		}
	}
	return n
}
