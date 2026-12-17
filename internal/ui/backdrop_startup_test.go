package ui

import (
	"testing"

	"alive/internal/live"
)

// 真实的处境：B 站的目录、搜索、关注接口都不下发背景图，只有「房间信息」
// 和「取流」这两条路有。所以一间房在**第一次起播之前**，手里根本没有背景图。
//
// 于是从观测墙点进播放页的正确行为是：起播那一轮把背景图拿到、交给会话，
// 下一帧黑边底就该用它——而不是整场退回封面。
func TestStartupBackdropReachesAWallSession(t *testing.T) {
	// 墙上那一格：只有封面（目录接口给的）。
	wall := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true,
		CoverURL: "https://example.invalid/cover.jpg",
	}
	if wall.BackdropURL != "" {
		t.Fatal("前提不成立：目录接口不下发背景图")
	}

	a := newApp()
	a.setPlatform(wall.Platform)
	s := a.sessionFor(watchKey(wall), wall)

	// 起播那一轮：平台回了取流信息，背景图在里面。
	info := live.Stream{
		RoomID:     wall.RoomID,
		Platform:   live.Bilibili,
		Title:      wall.Title,
		Nickname:   wall.Name,
		Live:       true,
		Background: "https://example.invalid/bg.jpg",
	}
	a.applyRoomMeta(streamerFromStream(s.key, info))

	if got := s.room.BackdropURL; got != info.Background {
		t.Errorf("起播拿到了背景图 %q，会话里还是 %q：\n"+
			"从墙上点开的播放页，黑边底整场都会退回封面", info.Background, got)
	}
}

// 取流那条路把背景图带出来了：平台层不许在中间丢掉它。
func TestStreamCarriesBackground(t *testing.T) {
	s := streamerFromStream("bilibili|42", live.Stream{
		RoomID:     "42",
		Live:       true,
		Background: "https://example.invalid/bg.jpg",
	})
	if s.BackdropURL != "https://example.invalid/bg.jpg" {
		t.Errorf("取流信息里的背景图没被搬出来：%q", s.BackdropURL)
	}
	if s.Platform != "bilibili" {
		t.Errorf("Stream 没有 Platform 时应当从 key 里取：%q", s.Platform)
	}
}
