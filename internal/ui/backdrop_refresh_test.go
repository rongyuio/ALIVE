package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"alive/internal/live"
)

// roomInfoOf 造一份平台回的 live.Room，只关心元数据那几个字段。
func roomInfoOf(s Streamer) live.Room {
	return live.Room{
		Platform:   live.Platform(s.Platform),
		RoomID:     s.RoomID,
		Title:      s.Title,
		Nickname:   s.Name,
		Cover:      s.CoverURL,
		Avatar:     s.AvatarURL,
		Area:       s.Category,
		Viewers:    int64(s.Viewers),
		Live:       s.Live,
		Background: s.BackdropURL,
	}
}

// 平台已经把背景图给了我们，它有没有走到画它的那一层？
//
// 这是「永远不会变」的机制：房间元数据（封面、背景图、标题）只有
// live.RoomInfo 会返回，而它的调用点（离线探测、判死确认、关注刷新）
// 之前都只看 room.Live，元数据一个字段都不往上写。取流那条路
// （live.Stream）根本不含背景图。于是**没有任何一条路**会把平台给的背景图
// 交给 roomSession.room——会话里那份是建会话那一刻冻结的。
func TestPlatformBackdropReachesTheSession(t *testing.T) {
	// 老 state.json 里的观测墙记录：只有封面，没有背景图。
	stale := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "旧标题", Live: true,
		CoverURL: "https://example.invalid/cover.jpg",
	}
	a := newApp()
	a.setPlatform(stale.Platform)
	s := a.sessionFor(watchKey(stale), stale)
	p, err := ui.NewVideoPlayer(&endlessDecoder{})
	if err != nil {
		t.Fatalf("造播放器失败：%v", err)
	}
	t.Cleanup(p.Close)
	s.attachPlayer(p)
	a.focus = s

	// 平台这一轮给了背景图（get_info 的 background）。
	fresh := streamerFromRoomInfo(roomInfoOf(Streamer{
		Platform: stale.Platform, RoomID: stale.RoomID, Name: stale.Name,
		Title: stale.Title, Live: true,
		CoverURL:    stale.CoverURL,
		BackdropURL: "https://example.invalid/bg.jpg",
	}))

	a.applyRoomMeta(fresh)

	if got := a.focus.room.BackdropURL; got != fresh.BackdropURL {
		t.Errorf("平台给了背景图 %q，会话里还是 %q：\n"+
			"接下来画黑边底的每一帧都拿不到它", fresh.BackdropURL, got)
	}
}

// 平台这一份是这一轮的真相：主播换了背景图，会话得跟着换。
func TestRoomMetaOverwritesWithFresherValues(t *testing.T) {
	old := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "旧标题", Live: true,
		CoverURL:    "https://example.invalid/cover-v1.jpg",
		BackdropURL: "https://example.invalid/bg-v1.jpg",
	}
	a := newApp()
	a.setPlatform(old.Platform)
	s := a.sessionFor(watchKey(old), old)

	a.applyRoomMeta(streamerFromRoomInfo(roomInfoOf(Streamer{
		Platform: old.Platform, RoomID: old.RoomID, Name: old.Name,
		Title: "新标题", Live: true,
		CoverURL:    "https://example.invalid/cover-v2.jpg",
		BackdropURL: "https://example.invalid/bg-v2.jpg",
	})))

	if got := s.room.BackdropURL; got != "https://example.invalid/bg-v2.jpg" {
		t.Errorf("主播换了背景图，会话里还是 %q：黑边底不会跟着变", got)
	}
	if got := s.room.Title; got != "新标题" {
		t.Errorf("标题没跟上：%q", got)
	}
}

// 反过来：一份缺字段的记录不许把已经拿到的元数据抹掉。
func TestRoomMetaDoesNotWipeKnownFields(t *testing.T) {
	rich := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true,
		CoverURL:    "https://example.invalid/cover.jpg",
		BackdropURL: "https://example.invalid/bg.jpg",
	}
	a := newApp()
	a.setPlatform(rich.Platform)
	s := a.sessionFor(watchKey(rich), rich)

	a.applyRoomMeta(Streamer{Platform: rich.Platform, RoomID: rich.RoomID})

	if got := s.room.BackdropURL; got != rich.BackdropURL {
		t.Errorf("缺字段的记录抹掉了背景图：%q", got)
	}
	if got := s.room.CoverURL; got != rich.CoverURL {
		t.Errorf("缺字段的记录抹掉了封面：%q", got)
	}
}

// 元数据也要写进观测墙的记录：墙格重建时，会话就是拿它建的。
func TestRoomMetaUpdatesTheWallRecord(t *testing.T) {
	card := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true,
		CoverURL:    "https://example.invalid/cover.jpg",
		BackdropURL: "https://example.invalid/bg.jpg",
	}
	a := newApp()
	a.setPlatform(card.Platform)
	// 墙上那一格是老记录：没有背景图。
	a.setWatchRooms([]Streamer{(&App{}).watchRecordOf(Streamer{
		Platform: card.Platform, RoomID: card.RoomID, Name: card.Name,
		Title: card.Title, Live: true, CoverURL: card.CoverURL,
	}).streamer()})

	a.applyRoomMeta(card)

	if got := a.getWatchRooms()[0].BackdropURL; got != card.BackdropURL {
		t.Errorf("观测墙记录没有跟着更新：%q", got)
	}
}

// 关注记录也是同一份真相的一个副本：刷新之后它该带着背景图。
func TestRoomMetaUpdatesTheFollowRecord(t *testing.T) {
	card := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true,
		CoverURL:    "https://example.invalid/cover.jpg",
		BackdropURL: "https://example.invalid/bg.jpg",
	}
	a := newApp()
	a.setPlatform(card.Platform)
	a.setFollows([]FollowRecord{{
		Platform: card.Platform, RoomID: card.RoomID, Name: card.Name,
		CoverURL: card.CoverURL,
	}})

	a.applyRoomMeta(card)

	if got := a.getFollows()[0].BackdropURL; got != card.BackdropURL {
		t.Errorf("关注记录没有跟着更新：%q——之后从关注行上墙的那一格就没有背景图了", got)
	}
	if a.getFollows()[0].Name != card.Name {
		t.Errorf("关注记录的名字被改坏了：%q", a.getFollows()[0].Name)
	}
}
