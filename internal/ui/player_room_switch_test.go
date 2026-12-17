package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 在播放页上换台：搜索结果点另一间走 Router.Replace，路由还是 /player，
// 1.0 的播放页不会重建。
//
// 0.x 里 PlayerPage 每帧重建，起播（ensureFocusMedia）、连弹幕
// （ensureDanmaku）、弹幕推动器（ensureDanmuLoop）写在页面体里就是每帧问；
// 1.0 里它们留在页面体里，换台之后这一间就没有媒体轮次（地址不续、断流不
// 重连），新房间不连弹幕，弹幕开关重新打开推动器也不再回来。
func TestSwitchingRoomOnPlayerPageStartsNewRound(t *testing.T) {
	roomA := Streamer{Platform: "douyu", RoomID: "1", Name: "甲", Title: "甲的房间", Live: true}
	roomB := Streamer{Platform: "douyu", RoomID: "2", Name: "乙", Title: "乙的房间", Live: true}

	a := newApp()
	a.setPlatform("douyu")
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()

	a.openRoom(roomA)
	for range 3 {
		tt.Frame()
	}
	if a.media.ctx == nil {
		t.Fatal("进播放页没有起播（媒体轮次为空）")
	}

	// 同页换台。
	a.openRoom(roomB)
	for range 3 {
		tt.Frame()
	}
	if a.focusKey() != watchKey(roomB) {
		t.Fatalf("焦点没有换到乙：%s", a.focusKey())
	}
	if a.media.ctx == nil || !a.focus.loading {
		t.Error("在播放页换台之后没有起新一轮取流：没有媒体轮次 / 没进加载")
	}
	if a.media.roomCtx == nil {
		t.Error("在播放页换台之后新房间没有连弹幕")
	}
}
