package ui

import (
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 屏蔽词输入框聚焦要有强调色描边，而且是 160ms 过渡，不是一帧跳到位；
// 失焦和悬停同样走颜色过渡。
func TestTagInputBorderTransitionsOnFocusAndHover(t *testing.T) {
	tags := ui.NewSignalFunc([]string(nil), slices.Equal)
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.MediaPanel)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(10), s.Top(10), s.Width(200)).Children(func() {
				danmuTagInput(tags, "弹幕屏蔽词", "", func() {})
			})
			ui.Box().Style(s.Position(s.Absolute), s.Left(10), s.Top(100), s.Width(20), s.Height(20)).Focusable().Label("别处")
		})
	}, 300, 160)
	tt.Frame()

	input, ok := tt.Find("弹幕屏蔽词")
	if !ok {
		t.Fatalf("找不到屏蔽词输入框：%q", tt.Texts())
	}
	// 外框左边线竖直到中点，量中段那一个像素。
	sample := func() [3]uint8 {
		r, g, b := pixelAt(tt.Image(), 10, int(input.Y+input.H/2))
		return [3]uint8{r, g, b}
	}
	same := func(a, b [3]uint8) bool { return a == b }

	base := sample()
	if err := tt.Focus("弹幕屏蔽词"); err != nil {
		t.Fatalf("聚焦屏蔽词输入框：%v", err)
	}
	focusMid := sample()
	if same(focusMid, base) {
		t.Fatal("聚焦后描边没有变化")
	}
	tt.Advance(300 * time.Millisecond)
	focusEnd := sample()
	if same(focusEnd, base) {
		t.Fatal("聚焦后描边没有变成强调色")
	}
	if same(focusMid, focusEnd) {
		t.Fatal("聚焦首帧就已经是强调色：颜色过渡没生效")
	}

	if err := tt.Focus("别处"); err != nil {
		t.Fatalf("聚焦别处：%v", err)
	}
	blurMid := sample()
	if same(blurMid, focusEnd) {
		t.Fatal("失焦首帧描边还是强调色：回落没有过渡")
	}
	tt.Advance(300 * time.Millisecond)
	if got := sample(); !same(got, base) {
		t.Fatalf("失焦后描边没回到常态：%v，应为 %v", got, base)
	}

	tt.MoveTo(ui.Point{X: input.X + input.W/2, Y: input.Y + input.H/2})
	hoverMid := sample()
	if same(hoverMid, base) {
		t.Fatal("悬停后描边没有变化")
	}
	tt.Advance(300 * time.Millisecond)
	hoverEnd := sample()
	if same(hoverEnd, base) {
		t.Fatal("悬停后描边没有变化")
	}
	if same(hoverMid, hoverEnd) {
		t.Fatal("悬停首帧已经是悬停色：颜色过渡没生效")
	}
}
