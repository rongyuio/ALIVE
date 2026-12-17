package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 弹幕开关必须在进播放页之后也能把飞屏层带出来：视图只建一次，旧代码在
// 构建体里 `if !getDanmuOn() { return }` 一次，关着进的播放页点开开关
// 屏幕上永远没有弹幕。判据看飞屏里的那条字真的出现在元素树上。
func TestDanmuLayerAppearsAfterToggledOn(t *testing.T) {
	a := newApp()
	a.setDanmuOn(false)
	a.clock = time.Now
	tt := ui.NewTesterWith(a.danmuLayer, 800, 600, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})

	born := time.Now()
	a.Danmu = []danmuLine{{Text: "开工", Born: born, Dur: a.getDanmuDur(), Track: 0}}
	// 开关现在是信号：Show 当场重建，不再等下一帧投影换代，
	// 所以这条弹幕要在拨开开关之前就在飞屏队列里。
	a.setDanmuOn(true)
	tt.Frame()
	if !tt.HasText("开工") {
		t.Fatalf("弹幕打开后飞屏层没出现：%v", tt.Texts())
	}
}
