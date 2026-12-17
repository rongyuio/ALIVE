package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 事件日志：一处 async 快照。
func TestBackdropFollowsTheRoomsRecord(t *testing.T) {
	card := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true,
		CoverURL:    "https://example.invalid/cover.jpg",
		BackdropURL: "https://example.invalid/bg.jpg",
	}

	// ① 会话先由一份贫瘠的记录建起来：关注行 / 重启后的观测墙都只有封面。
	poor := followStreamer(FollowRecord{
		Platform: card.Platform, RoomID: card.RoomID, Name: card.Name,
		Title: card.Title, CoverURL: card.CoverURL,
	})
	if poor.BackdropURL != "" {
		t.Fatalf("前提不成立：这份记录的背景图应当为空，实际 %q", poor.BackdropURL)
	}

	a := newApp()
	a.setPlatform(card.Platform)
	s := a.sessionFor(watchKey(poor), poor)
	p, err := ui.NewVideoPlayer(&endlessDecoder{})
	if err != nil {
		t.Fatalf("造播放器失败：%v", err)
	}
	t.Cleanup(p.Close)
	s.attachPlayer(p)

	// ② 更完整的一份记录到了：首页卡片 / 平台刷新都带着背景图。
	a.openRoom(card)

	if got := a.focus.room.BackdropURL; got != card.BackdropURL {
		t.Errorf("会话里的背景图还是 %q：更完整的房间记录没有补进来\n"+
			"从墙上点开的同一间房，黑边底会一直退回封面——这就是「永远不会变」",
			got)
	}
}

// 反过来：一份贫瘠的记录不许把已经拿到的背景图抹掉。
//
// 搜索框「按房间号打开」造的就是这种记录：只有平台、房间号和一个占位昵称。
func TestPoorRecordDoesNotWipeBackdrop(t *testing.T) {
	card := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true,
		CoverURL:    "https://example.invalid/cover.jpg",
		BackdropURL: "https://example.invalid/bg.jpg",
	}
	a := newApp()
	a.setPlatform(card.Platform)
	a.sessionFor(watchKey(card), card)

	placeholder := Streamer{Platform: "bilibili", RoomID: "42", Name: "直播间 42"}
	a.sessionFor(watchKey(placeholder), placeholder)

	got := a.watch.sessions[watchKey(card)].room
	if got.BackdropURL != card.BackdropURL {
		t.Errorf("占位记录把背景图抹掉了：%q", got.BackdropURL)
	}
	if got.CoverURL != card.CoverURL {
		t.Errorf("占位记录把封面抹掉了：%q", got.CoverURL)
	}
}
