package ui

import "testing"

// 未开播的直播间在播放页点「重试」时，岛必须一直保持时钟形态。
//
// 回归：beginSession 置 loading 后，旧 dead() 要求 !loading 才算死，于是
// 重试的中间态被当成 Live Activity，岛会闪一下开播形态再回时钟。现在
// offline 是稳定事实，优先于本轮 loading；只有 startStream 拿到 live 流
// 或 acceptWallEngine 接上引擎时才清。
func TestOfflineRetryStaysDeadWhileLoading(t *testing.T) {
	a := newApp()
	s := &roomSession{key: "bilibili|1", room: Streamer{Platform: "bilibili", RoomID: "1"}}
	a.focus = s
	a.Router.Push(routePlayer)

	s.offline = true
	s.loading = true
	if !s.dead() {
		t.Fatal("未开播房间重试中，dead() 应为 true")
	}
	if got := a.activityKey(); got != "" {
		t.Fatalf("重试中 activityKey = %q，未开播房间不应有 Live Activity", got)
	}

	a.markSessionOffline(s)
	if !s.dead() || s.loading {
		t.Fatal("markSessionOffline 后会话应落到未开播终态")
	}
	if s.err != "主播暂时没有开播" {
		t.Fatalf("s.err = %q，应为「主播暂时没有开播」", s.err)
	}
}
