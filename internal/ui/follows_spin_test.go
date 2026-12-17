package ui

import (
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// spinProbeIcon 是不对称的 L 形指针：转动后形状明显不同，方便按像素判朝向。
var spinProbeIcon = ui.MustParseSVG([]byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" ` +
		`stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M12 12V3"/><path d="M12 12h7"/></svg>`))

// spinMask 是按钮中心半径内的图标墨迹遮罩（忽略 busy 时的透明度差）。
type spinMask struct {
	w, h int
	on   []bool
	n    int
}

func iconMask(img *image.RGBA, center ui.Point) spinMask {
	const radius = 9
	br, bg, bb := pixelAt(img, 2, 2)
	x0, y0 := int(center.X-radius), int(center.Y-radius)
	size := int(radius * 2)
	m := spinMask{w: size, h: size, on: make([]bool, size*size)}
	for y := range size {
		for x := range size {
			px, py := x0+x, y0+y
			dx, dy := float64(px)+.5-float64(center.X), float64(py)+.5-float64(center.Y)
			if dx*dx+dy*dy > radius*radius {
				continue
			}
			r, g, b := pixelAt(img, px, py)
			if absDiff(r, br) > 16 || absDiff(g, bg) > 16 || absDiff(b, bb) > 16 {
				m.on[y*size+x] = true
				m.n++
			}
		}
	}
	return m
}

func absDiff(a, b uint8) int {
	d := int(a) - int(b)
	if d < 0 {
		return -d
	}
	return d
}

// iou 是两张遮罩的交并比：同一角度接近 1，转过一大截就明显小。
func (m spinMask) iou(o spinMask) float32 {
	if m.w != o.w || m.h != o.h || m.n == 0 || o.n == 0 {
		return 0
	}
	inter := 0
	for i := range m.on {
		if m.on[i] && o.on[i] {
			inter++
		}
	}
	return float32(inter) / float32(m.n+o.n-inter)
}

// 刷新按钮停转要从当前角度接着滑回正位，而不是切回一棵新图标树硬跳回 0；
// busy 期间在转，停稳后不能还留着常驻帧循环。
func TestFollowsActionSpinStopsFromCurrentAngle(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.BgPrimary),
			s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			a.followsAction(spinProbeIcon, func() {})
		})
	}, 120, 120)

	btn, ok := tt.Find("刷新关注状态")
	if !ok {
		t.Fatalf("找不到刷新按钮：%q", tt.Texts())
	}
	center := ui.Point{X: btn.X + btn.W/2, Y: btn.Y + btn.H/2}
	idle := iconMask(tt.Image(), center)
	if idle.n == 0 {
		t.Fatal("空闲时按钮中心没有图标墨迹")
	}

	a.setfollowsBusy(true)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	mid := iconMask(tt.Image(), center)
	tt.Advance(50 * time.Millisecond)
	mid2 := iconMask(tt.Image(), center)
	if !tt.Animating() {
		t.Fatal("刷新中图标没有在转")
	}
	if mid.iou(mid2) > .95 {
		t.Fatalf("busy 中途两帧形状几乎一样（IoU %.2f）：图标没在转", mid.iou(mid2))
	}
	if mid.iou(idle) > .95 {
		t.Fatalf("busy 中途图标还停在正位（IoU %.2f）", mid.iou(idle))
	}

	tt.Advance(50 * time.Millisecond)
	preStop := iconMask(tt.Image(), center)

	a.setfollowsBusy(false)
	tt.Frame()
	afterStop := iconMask(tt.Image(), center)
	if afterStop.iou(idle) > .95 {
		t.Fatal("停转的下一帧直接回到了正位：硬切")
	}
	if afterStop.iou(preStop) <= afterStop.iou(idle) {
		t.Fatalf("停转的下一帧离停前角度太远：停前 IoU %.2f，正位 IoU %.2f",
			afterStop.iou(preStop), afterStop.iou(idle))
	}
	if !tt.Animating() {
		t.Fatal("停转过渡没有在跑")
	}

	tt.Advance(700 * time.Millisecond)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatal("停稳后还有帧循环在跑")
	}
	settled := iconMask(tt.Image(), center)
	if settled.iou(idle) < .9 {
		t.Fatalf("停转后没回到正位：与空闲形状 IoU %.2f", settled.iou(idle))
	}
}
