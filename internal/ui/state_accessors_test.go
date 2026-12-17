package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 状态一经改写（走信号 setter），读过它的绑定必须跟着重算。
func TestSignalSetterWakesReader(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(func() {
		ui.Text(func() string {
			if a.getListLoading() {
				return "加载中"
			}
			return "就绪"
		})
	}, 200, 100)
	tt.Frame()
	if !tt.HasText("就绪") {
		t.Fatalf("初始应显示就绪，实际 texts=%v", tt.Texts())
	}
	a.setListLoading(true)
	tt.Frame()
	if !tt.HasText("加载中") {
		t.Fatalf("字段改了但绑定没跟着重算，texts=%v", tt.Texts())
	}
}

// float32 的信号值必须按位/精确比较：弹幕不透明度、区域、字号这些小数变化要能唤醒读者。
func TestFloatSignalChangeWakesReader(t *testing.T) {
	a := newApp()
	a.setDanmuOpacity(0.2)
	tt := ui.NewTester(func() {
		ui.Text(func() string {
			if a.getDanmuOpacity() > 0.5 {
				return "亮"
			}
			return "暗"
		})
	}, 200, 100)
	tt.Frame()
	if !tt.HasText("暗") {
		t.Fatalf("初始应是暗：%v", tt.Texts())
	}
	a.setDanmuOpacity(0.8)
	tt.Frame()
	if !tt.HasText("亮") {
		t.Fatalf("0.5→0.8 的浮点变化没换代：%v", tt.Texts())
	}
}
