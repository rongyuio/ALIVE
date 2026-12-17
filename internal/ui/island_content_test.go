package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 岛挂在外壳根上、不在路由视图里：换台、收起播放页之后它也得跟着换。
//
// 岛的内容（标题、主播、头像、收藏星、热区文案）是 islandBody 建出来的一棵
// 子树，建的时候把「这一路是谁、在哪一页」读走；读的是普通字段，键里又只有
// 开关和窗口宽，这两样一变它就停在第一次展开时的那一份——从岛上看到的还是
// 上一间，星标点的也是上一间的关注。
func TestIslandContentFollowsRoomSwitch(t *testing.T) {
	roomA := Streamer{Platform: "bilibili", RoomID: "1", Name: "甲", Title: "甲的房间", Live: true}
	roomB := Streamer{Platform: "bilibili", RoomID: "2", Name: "乙", Title: "乙的房间", Live: true}

	a := newApp()
	a.setPlatform(roomA.Platform)
	a.setFollows([]FollowRecord{{Platform: roomA.Platform, RoomID: roomA.RoomID, Name: roomA.Name}})

	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()

	a.openRoom(roomA)
	for range 3 {
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
	}
	if !tt.HasText("甲的房间") {
		t.Fatal("打开甲之后岛上没有显示甲的标题")
	}
	if _, ok := tt.Find("取消关注"); !ok {
		t.Fatal("打开已关注的甲之后岛上没有「取消关注」")
	}

	a.openRoom(roomB)
	for range 3 {
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
	}
	if tt.HasText("甲的房间") || tt.HasText("ID:1") {
		t.Error("换到乙之后岛上还挂着甲的标题 / 房间号")
	}
	if !tt.HasText("乙的房间") || !tt.HasText("ID:2") {
		t.Error("换到乙之后岛上没跟上乙的标题 / 房间号")
	}
	// 星标读的也是建岛那一刻捕获的那一间：甲的关注态会留在乙的岛上。
	if _, ok := tt.Find("取消关注"); ok {
		t.Error("换台之后岛上的星还按上一间的关注状态画")
	}
	if _, ok := tt.Find("关注"); !ok {
		t.Error("换到未关注的乙之后岛上没有「关注」")
	}
}

// 岛的热区文案按「点这一下会得到什么」走：播放页是「收起到后台」，后台是
// 「打开直播间」。路由换了岛不重建，文案就反着来——按下去做的和写的不是
// 一回事。
func TestIslandHitLabelFollowsRoute(t *testing.T) {
	room := Streamer{Platform: "bilibili", RoomID: "1", Name: "甲", Title: "标题", Live: true}

	a := newApp()
	a.setPlatform(room.Platform)
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()

	a.openRoom(room)
	for range 3 {
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
	}
	if _, ok := tt.Find("收起到后台"); !ok {
		t.Fatal("播放页上岛的热区没有写「收起到后台」")
	}

	a.collapsePlayer()
	for range 3 {
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
	}
	if _, ok := tt.Find("收起到后台"); ok {
		t.Error("收起回上一页之后岛的热区还写着「收起到后台」")
	}
	if _, ok := tt.Find("打开直播间"); !ok {
		t.Error("收起回上一页之后岛的热区没有变成「打开直播间」")
	}
}
