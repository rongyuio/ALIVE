package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestWidthTransitionUsesFrameTime 盯住一帧只用一个时间。
//
// 真窗口按显示时间给帧，e.now 可以落在主机时钟后面；style 改宽的过渡
// 由 tick 推到 e.now，布局量出的宽度和子项占位都用这一时刻。若 sized
// 又按主机时钟推进轨道，同一个 frame 里位置取的是 e.now 的宽、arranged
// 的盒子却是主机时钟的宽，右对齐的横向子项会把右缘顶出去 4px 多，下一帧
// 再弹回来。Tester 的 host 时钟通常等于帧时间，才一直看不到它。
func TestWidthTransitionUsesFrameTime(t *testing.T) {
	open := NewSignal(false)
	var box Element
	tt := NewTester(func() {
		Row().Style(style.Width(300), style.Height(40), style.Align(style.Center)).Children(func() {
			Box().Style(style.Grow(1), style.Height(40))
			box = Box().Style(style.Width(func() float32 {
				if open.Get() {
					return 220
				}
				return 176
			}), style.Height(40), Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}, Width: true}))
		})
	}, 300, 60)
	tt.Frame()
	tt.Frame()
	base := tt.now
	open.Set(true)
	for i := 1; i <= 4; i++ {
		at := base.Add(time.Duration(i) * 50 * time.Millisecond)
		// Frame timestamps come behind the wall clock under display pacing.
		tt.h.clock = at.Add(20 * time.Millisecond)
		tt.e.now = at
		tt.e.frame(at)
		r := box.LayoutBounds()
		if d := r.X + r.W - 300; d > 0.01 || d < -0.01 {
			t.Errorf("frame %d: box right edge %v, want 300 (x %v, w %v)", i, r.X+r.W, r.X, r.W)
		}
	}
}
