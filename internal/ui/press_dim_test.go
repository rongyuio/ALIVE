package ui

import (
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// dim 是按下压暗盖在底色上的合成结果：黑 16% 叠在 base 上。
func dim(p [3]uint8) [3]uint8 {
	a := 1 - pressDimAlpha
	mix := func(x uint8) uint8 { return uint8(float32(x)*a + 0.5) }
	return [3]uint8{mix(p[0]), mix(p[1]), mix(p[2])}
}

func pixelTriple(img *image.RGBA, x, y int) [3]uint8 {
	r, g, b := pixelAt(img, x, y)
	return [3]uint8{r, g, b}
}

// 播放页状态层的主按钮带着 hoverFillRest 的颜色过渡：按下压暗必须走覆盖层的
// GroupPressed，同元素 s.Pressed 会被那段过渡拖慢，按下那一帧不变暗。
func TestPressDimSnapsOnInkFadeButton(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.White), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			a.overlayButton("重试", func() {})
		})
	}, 240, 120)
	tt.Frame()
	r, ok := tt.Find("重试")
	if !ok {
		t.Fatal("找不到重试按钮")
	}
	pt := ui.Point{X: r.X + 8, Y: r.Y + r.H/2}
	tt.MoveTo(pt)
	tt.Advance(time.Second) // 等悬停色停稳，之后量的只是按下那一层
	pBefore := pixelTriple(tt.Image(), int(pt.X), int(pt.Y))

	tt.PressButton(pt, 0, 1)
	pDown := pixelTriple(tt.Image(), int(pt.X), int(pt.Y))
	if want := dim(pBefore); pDown != want {
		t.Fatalf("按下的那一帧 %v，应为压暗值 %v（底色 %v）", pDown, want, pBefore)
	}
	tt.Advance(60 * time.Millisecond)
	if p := pixelTriple(tt.Image(), int(pt.X), int(pt.Y)); p != pDown {
		t.Fatalf("按住 60ms 后 %v，应为 %v", p, pDown)
	}
	tt.ReleaseButton(pt, 0)
	if p := pixelTriple(tt.Image(), int(pt.X), int(pt.Y)); p != pBefore {
		t.Fatalf("松开那一帧 %v，应恢复为 %v", p, pBefore)
	}
}

// 岛上的关注星标同样带 inkFade：按下那一帧也要立即压暗。
func TestPressDimSnapsOnIslandStar(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "89", Name: "丙主播", Title: "标题", Live: true}
	a.focus = &roomSession{key: watchKey(room), room: room, loading: true}
	tt := ui.NewTester(a.Island, 1280, 800)
	for range 10 {
		tt.Frame()
	}
	r, ok := tt.Find("关注")
	if !ok {
		t.Fatalf("岛上没有关注键：%q", tt.Texts())
	}
	pt := ui.Point{X: r.X + r.W*0.22, Y: r.Y + r.H/2}
	tt.MoveTo(pt)
	tt.Advance(time.Second)
	pBefore := pixelTriple(tt.Image(), int(pt.X), int(pt.Y))
	tt.PressButton(pt, 0, 1)
	pDown := pixelTriple(tt.Image(), int(pt.X), int(pt.Y))
	if want := dim(pBefore); pDown != want {
		t.Fatalf("岛上星标按下的那一帧 %v，应为压暗值 %v（底色 %v）", pDown, want, pBefore)
	}
	tt.Advance(60 * time.Millisecond)
	if p := pixelTriple(tt.Image(), int(pt.X), int(pt.Y)); p != pDown {
		t.Fatalf("按住 60ms 后 %v，应为 %v", p, pDown)
	}
}
