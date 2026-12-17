package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 通知进场从下方滑入，同时必须淡入：1.0 的 s.Enter 不隐含透明度，只写
// Pose 的话出现首帧 alpha 就是 255。这里量同一点：首帧比目标态浅（还没到
// 不透明），之后逐步靠近，最终到目标色。
func TestToastEntersWithFade(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.Shell, 1280, 800)
	for range 4 {
		tt.Frame()
	}
	a.toastTone("测试通知", toastSuccess)
	tt.Frame()
	r, ok := tt.Find("测试通知")
	if !ok {
		t.Fatalf("通知没出现：%q", tt.Texts())
	}
	// 取首帧与终态矩形都盖得住的右内边距点，量的是通知底色随透明度的变化。
	x, y := int(r.X+r.W-10), int(r.Y+24)
	pFirst := pixelTriple(tt.Image(), x, y)
	tt.Advance(48 * time.Millisecond)
	rMid, ok := tt.Find("测试通知")
	if !ok {
		t.Fatal("通知中途消失了")
	}
	pMid := pixelTriple(tt.Image(), int(rMid.X+rMid.W-10), int(rMid.Y+24))
	tt.Advance(500 * time.Millisecond)
	rFull, ok := tt.Find("测试通知")
	if !ok {
		t.Fatal("通知停稳前消失了")
	}
	pFull := pixelTriple(tt.Image(), int(rFull.X+rFull.W-10), int(rFull.Y+24))
	t.Logf("首帧 %v 中途 %v 终态 %v", pFirst, pMid, pFull)
	dist := func(a, b [3]uint8) int {
		d := 0
		for i := range 3 {
			if a[i] > b[i] {
				d += int(a[i] - b[i])
			} else {
				d += int(b[i] - a[i])
			}
		}
		return d
	}
	dFirst, dMid := dist(pFirst, pFull), dist(pMid, pFull)
	if dFirst == 0 {
		t.Fatalf("出现首帧已经和终态同色 %v：没有淡入", pFirst)
	}
	if dMid >= dFirst || dMid == 0 {
		t.Fatalf("中途 %v 离终态 %v 的距离 %d，应介于首帧距离 %d 和 0 之间", pMid, pFull, dMid, dFirst)
	}
}

// 弹幕面板开合与宽度是硬切：基线没有宽度过渡，移植时多挂的 Width 动画已去掉。
func TestDanmuPanelWidthSnaps(t *testing.T) {
	a := newApp()
	a.setDanmuPanelOn(true)
	a.setDanmuPanelW(196)
	tt := ui.NewTester(func() { a.danmuPanel() }, 400, 600)
	tt.Frame()
	want := func(w float32, when string) {
		t.Helper()
		r, ok := tt.Find("弹幕列表")
		if !ok {
			t.Fatalf("%s：找不到弹幕面板", when)
		}
		if r.W != w {
			t.Fatalf("%s：面板宽 %.1f，应为 %.1f（宽度不能有过渡）", when, r.W, w)
		}
	}
	want(196, "初始")
	a.setPanelWidth(240)
	tt.Frame()
	want(240, "拖宽那一帧")
	a.setPanelOpen(false)
	tt.Frame()
	want(0, "收起那一帧")
	a.setPanelOpen(true)
	tt.Frame()
	want(240, "展开那一帧")
}

// 音量轨道 4↔6 是瞬时切换：基线 if active 直接改高度，移植时多挂的 Height
// 过渡已去掉。悬停那一帧轨道外沿就多出一行像素。
func TestVolumeTrackHeightSnaps(t *testing.T) {
	a := newPlayingPlayerApp(t, true)
	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.MoveTo(ui.Point{X: 640, Y: 420})
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find("音量")
	if !ok {
		t.Fatalf("播放页上没有音量滑条：%q", tt.Texts())
	}
	x := int(r.X + 4)
	y := int(r.Y + r.H/2 + 2) // 常态 4 高够不到的那一行，展开到 6 才盖住
	before := pixelTriple(tt.Image(), x, y)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	after := pixelTriple(tt.Image(), x, y)
	if before == after {
		t.Fatalf("悬停那一帧轨道外沿 %v 没变：高度还在过渡", after)
	}
}
