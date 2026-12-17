package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 卡片关注星标与岛上星标都必须在点完之后当场换文案：绑定的 followed()
// 读 getFollows()（版本信号），字段变了下一帧就重算。
func TestFollowStarUpdatesWithoutRebuild(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "77", Name: "甲主播", Title: "标题", Live: true, Viewers: 10}
	a.setPlatform(room.Platform)
	a.setStreamers([]Streamer{room})

	tt := ui.NewTester(a.Shell, 1280, 800)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if _, ok := tt.Find("关注:" + room.Name); !ok {
		t.Fatalf("卡片上没有关注键：%q", tt.Texts())
	}
	// 关注键悬停才可见可点：先把指针移进卡片。
	card, ok := tt.Find("直播间:" + room.Name)
	if !ok {
		t.Fatalf("找不到卡片：%q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: card.X + card.W/2, Y: card.Y + card.H/2})
	tt.Frame()
	if err := tt.Click("关注:" + room.Name); err != nil {
		t.Fatalf("点不到关注键：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("取消关注:" + room.Name); !ok {
		t.Fatalf("点完关注后卡片星标没刷新：%q", tt.Texts())
	}
}

// 岛上那颗星同样：焦点挂在房间上，点完要变「取消关注」。
func TestIslandFollowStarUpdates(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "88", Name: "乙主播", Title: "标题", Live: true}
	a.focus = &roomSession{key: watchKey(room), room: room, loading: true}

	tt := ui.NewTester(a.Island, 1280, 800)
	for i := 0; i < 10; i++ {
		tt.Frame()
	}
	if _, ok := tt.Find("关注"); !ok {
		t.Fatalf("岛上没有关注键：%q", tt.Texts())
	}
	if err := tt.Click("关注"); err != nil {
		t.Fatalf("点不到岛上关注键：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("取消关注"); !ok {
		t.Fatalf("点完关注后岛上星标没刷新：%q", tt.Texts())
	}
}
