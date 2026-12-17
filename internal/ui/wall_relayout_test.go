package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWallTileContentLaysOutAfterReturningFromPlayer(t *testing.T) {
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true}
	other := Streamer{Platform: "bilibili", RoomID: "43", Name: "乙", Title: "标题2"}

	a := newApp()
	a.setPlatform(room.Platform)
	a.setFollowsSection(followsSectionWatch)
	a.Router = ui.NewRouter(routeFollows)
	a.setWatchRooms([]Streamer{room, other})

	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()

	a.openRoom(room)
	for range 3 {
		tt.Frame()
	}
	if a.Router.Path() != routePlayer {
		t.Fatalf("前提：应当进了播放页，在 %s", a.Router.Path())
	}
	a.collapsePlayer()
	for range 3 {
		tt.Frame()
	}
	if a.Router.Path() != routeFollows {
		t.Fatalf("前提：应当回到观测墙，在 %s", a.Router.Path())
	}
	// 回墙后焦点收掉（真流程里死焦点会被 tickActivity 清掉）：active 翻转，
	// 格子里「在墙上听 / 音量」那一支是回墙之后才建出来的。
	a.closeFocus()
	for range 3 {
		tt.Frame()
	}
	r, ok := tt.Find("在墙上听 甲")
	if !ok {
		t.Fatal("找不到「在墙上听 甲」")
	}
	if r.W <= 0 || r.H <= 0 {
		t.Fatalf("回墙后新建的控件没有排过版：%vx%v", r.W, r.H)
	}
}
