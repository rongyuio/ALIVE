package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 播放页的临时提示按帧钟计时，能被 tt.Advance 推到消失。
func TestNoticePillUsesFrameClock(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲"}
	a.Router = ui.NewRouter(routePlayer)
	a.focus = &roomSession{key: watchKey(room), room: room}

	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()

	a.notifyPlayback("该直播间没有「原画」，已切到「蓝光4M」")
	tt.Frame()
	if !tt.HasText("蓝光4M") {
		t.Fatal("提示没画出来")
	}

	// 推过停留时长：提示该自己消失。
	tt.Advance(noticeDuration + time.Second)
	tt.Frame()
	tt.Frame()
	if tt.HasText("蓝光4M") {
		t.Fatalf("tt.Advance 推过 %v 之后提示还在：判据读的不是帧钟", noticeDuration)
	}
}

// 缓冲观测不许在构建路径里做。
//
// bufferingPill 原来直接调 stalled(p)，而它写 m.lastPos / m.lastPosAt——构建
// 路径写状态。观测挪到 trackFirstFrame，绘制只读 m.bufferingNow。
func TestBufferingPillOnlyReadsObservation(t *testing.T) {
	a := newApp()
	sess := &roomSession{key: "p|1", room: Streamer{Platform: "p", RoomID: "1", Name: "房"}}
	sess.attachPlayer(testPlayer(t))
	a.focus = sess

	// 观测结果在，胶囊就画。
	a.media.bufferingNow = true
	tt := ui.NewTester(func(c *ui.Context) { a.bufferingPill(c) }, 400, 200)
	tt.Frame()
	if !tt.HasText("缓冲中") {
		t.Fatal("观测为真时没画胶囊")
	}

	// 观测结果不在，就不画。
	a.media.bufferingNow = false
	tt2 := ui.NewTester(func(c *ui.Context) { a.bufferingPill(c) }, 400, 200)
	tt2.Frame()
	if tt2.HasText("缓冲中") {
		t.Error("观测为假时还画胶囊")
	}

	// 构建本身不许改观测量。
	before := a.media.lastPos
	a.media.bufferingNow = true
	tt3 := ui.NewTester(func(c *ui.Context) { a.bufferingPill(c) }, 400, 200)
	tt3.Frame()
	if a.media.lastPos != before {
		t.Error("构建路径改了 lastPos：观测还在构建里")
	}
}
