package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 没有窗口时不该开始一个收不了尾的同步动作。
//
// SyncBusy 一旦立起来，所有同步按钮都进不去（连"停止剖析"都点不动），
// 而收尾只能靠 win.Update——没有窗口就没有那个入口。
func TestSyncActionsRefuseWithoutWindow(t *testing.T) {
	a := newApp()
	if a.Win != nil {
		t.Skip("这个 App 带着窗口，跳过")
	}
	a.exportDiagnostics()
	if a.SyncBusy {
		t.Error("没有窗口时 exportDiagnostics 把 SyncBusy 立起来了：面板会永久锁死")
	}
	a.profileCPU()
	if a.SyncBusy {
		t.Error("没有窗口时 profileCPU 把 SyncBusy 立起来了")
	}
}

// 剖析按钮上的倒计时按**挂钟**走，和 ProfStarted 是同一个时基，且向上取整。
//
// 原来构建帧读 c.Now()：Tester 里两个时钟差几十年，left 恒被夹到 0，按钮永远
// 显示「停止剖析 · 0s」。这一半在 Tester 里就能复现——摆一个「剖析中」的面板，
// 断按钮上写的是 30s；用构建帧时钟的写法当场红。
//
// 向上取整那一半是纯函数，直接钉两端（离结束 1ms 要显示 1s，到点才是 0s）。
func TestProfileStopLabelCountsDownInWallClock(t *testing.T) {
	start := time.Now()
	if got := profileStopLabel(start, start); got != "停止剖析 · 30s" {
		t.Errorf("刚开始应显示 30s，得到 %q", got)
	}
	if got := profileStopLabel(start, start.Add(profileWindow-time.Millisecond)); got != "停止剖析 · 1s" {
		t.Errorf("最后一刻应向上取整成 1s，得到 %q（0s 意味着已经停了）", got)
	}
	if got := profileStopLabel(start, start.Add(profileWindow)); got != "停止剖析 · 0s" {
		t.Errorf("到点应显示 0s，得到 %q", got)
	}

	// 渲染层：剖析中（SyncBusy + 这个动作 + onBusy 非空）按钮要写 30s。
	//
	// 先把 Tester 的帧钟推一小时再画：Tester 的钟和挂钟不是一回事，这正是
	// 原来那个 bug 的现场——用 c.Now() 时 left 被夹到 0，按钮恒显示「0s」。
	a := newApp()
	a.SyncBusy = true
	a.SyncBusyAction = syncActProfile
	a.ProfStarted = time.Now()
	tt := ui.NewTester(func(c *ui.Context) {
		a.syncButton(c, syncActProfile, iconActivity, "30 秒性能剖析", false, func() {}, func() {})
	}, 400, 120)
	tt.Advance(time.Hour)
	tt.Frame()
	if !tt.HasText("停止剖析 · 30s") {
		t.Fatalf("剖析中的按钮上没有 30s 倒计时：%q（用构建帧时钟就会恒显示 0s）", tt.Texts())
	}
}
