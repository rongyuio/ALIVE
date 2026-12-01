package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 弹幕面板的 Key 不能捕获某一帧的局部切片。
//
// Key 存进长期 ListState：面板收起后 danmuPanelList 不再执行，闭包一直是旧
// 快照；别处调 Key 会拿到过期切片并越界。现在它每次现读 a.DanmuLog 并自己
// clamp，日志变长之后照样安全。
func TestPanelListKeySurvivesLogGrowth(t *testing.T) {
	a := newApp()
	a.DanmuLog = nil
	tt := ui.NewTester(func(c *ui.Context) { a.danmuPanelList(c) }, 400, 600)
	tt.Frame() // 面板建一帧，装好 Key

	// 面板不再重建的情况下日志变长：Key 必须读到新的那份，且不许越界。
	for i := 0; i < 5; i++ {
		a.DanmuLog = append(a.DanmuLog, danmuLine{Seq: uint64(100 + i)})
	}
	if got := a.PanelList.Key(4); got != uint64(104) {
		t.Fatalf("Key(4) = %v，应为 104：闭包还在读旧快照", got)
	}
	// 越界下标不许和真行撞身份。ListState 拿 Key 区分行，撞上就是两行共用一份
	// 状态（MyGo 在 Tester 里会直接 panic）。现在越界返回下标本身。
	for i := 0; i < 5; i++ {
		if a.PanelList.Key(999) == a.PanelList.Key(i) {
			t.Fatalf("越界下标 999 和第 %d 行撞了身份 %v", i, a.PanelList.Key(999))
		}
	}
}
