package ui

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"alive/internal/live"
)

// TestUIFlowDiagnostics 把 1.0 迁移的诊断面打印出来：视图体里读了一次就不再
// 更新的信号（Untracked）、在构建/绑定里写信号（OwnedWrites）、首跑读不到信号
// 所以永远不会再跑的 Watch（StaticEffects），以及每个流程重建了多少棵子树
// （Remakes）。默认只记日志；ALIVE_UI_STRICT=1 时这些都必须为空，用作迁移
// 状态层迁移的流程门禁。
func TestUIFlowDiagnostics(t *testing.T) {
	strict := os.Getenv("ALIVE_UI_STRICT") == "1"
	report := func(name string, tt *ui.Tester) {
		t.Helper()
		u, w, se, r := tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects(), tt.Remakes()
		t.Logf("%s: untracked=%d ownedWrites=%d staticEffects=%d remakes=%d", name, len(u), len(w), len(se), len(r))
		if strict && (len(u) > 0 || len(w) > 0 || len(se) > 0) {
			t.Errorf("%s: untracked=%v ownedWrites=%v staticEffects=%v", name, u, w, se)
		}
	}

	t.Run("shell", func(t *testing.T) {
		a := newApp()
		a.setFollows([]FollowRecord{
			{Platform: "douyu", RoomID: "1", Name: "甲"},
			{Platform: "bilibili", RoomID: "2", Name: "乙"},
		})
		tt := ui.NewTester(a.Shell, 1280, 800)
		tt.Frame()
		report("shell", tt)
	})

	t.Run("follows", func(t *testing.T) {
		a := newApp()
		a.setFollows([]FollowRecord{
			{Platform: "douyu", RoomID: "1", Name: "甲"},
			{Platform: "bilibili", RoomID: "2", Name: "乙"},
		})
		a.Router.Push(routeFollows)
		tt := ui.NewTester(a.Shell, 1280, 800)
		tt.Frame()
		report("follows", tt)
	})

	t.Run("player", func(t *testing.T) {
		a := newApp()
		room := Streamer{Platform: "douyu", RoomID: "1", Name: "甲", Title: "标题", Live: true}
		a.openRoom(room)
		tt := ui.NewTester(a.Shell, 1280, 800)
		tt.Frame()
		report("player", tt)
	})

	t.Run("categories", func(t *testing.T) {
		a := newApp()
		a.setGroups([]CategoryGroup{
			{Name: "游戏", Categories: []string{"单机", "网游"}, CategoryIDs: []string{"1", "2"}},
			{Name: "娱乐", Categories: []string{"聊天"}, CategoryIDs: []string{"3"}},
		})
		tt := ui.NewTester(a.Shell, 700, 500)
		tt.Frame()
		report("categories", tt)
	})

	t.Run("category-search", func(t *testing.T) {
		a := newApp()
		a.setGroups([]CategoryGroup{
			{Name: "游戏", Categories: []string{"单机", "网游"}, CategoryIDs: []string{"1", "2"}},
			{Name: "娱乐", Categories: []string{"聊天"}, CategoryIDs: []string{"3"}},
		})
		a.setCategoryQuery("聊")
		a.categorySearchFlag().Set(true)
		tt := ui.NewTester(a.Shell, 700, 500)
		tt.Frame()
		report("category-search", tt)
	})

	t.Run("follows-subs", func(t *testing.T) {
		a := newApp()
		a.setFollows([]FollowRecord{
			{Platform: "douyu", RoomID: "1", Name: "甲"},
			{Platform: "bilibili", RoomID: "2", Name: "乙"},
		})
		a.setSubs([]Subscription{
			{PlatformID: "douyu", Name: "网游", CategoryID: "1"},
			{PlatformID: "bilibili", Name: "网游", CategoryID: "2"},
		})
		a.setFollowsSection(followsSectionSubs)
		a.Router.Push(routeFollows)
		tt := ui.NewTester(a.Shell, 1280, 800)
		tt.Frame()
		report("follows-subs", tt)
	})

	t.Run("live-home", func(t *testing.T) {
		a := newApp()
		a.LiveMode = true
		a.setPlatform("bilibili")
		orig := providerFor
		providerFor = func(live.Platform) (live.Provider, bool) { return stubProvider{}, true }
		t.Cleanup(func() { providerFor = orig })
		tt := ui.NewTester(a.Shell, 1280, 800)
		tt.Frame()
		report("live-home", tt)
	})

	t.Run("watch", func(t *testing.T) {
		a := newApp()
		a.setFollowsSection(followsSectionWatch)
		a.Router.Push(routeFollows)
		a.setWatchRooms([]Streamer{
			{Platform: "douyu", RoomID: "1", Name: "甲", Live: true},
			{Platform: "douyu", RoomID: "2", Name: "乙"},
		})
		tt := ui.NewTester(a.Shell, 1280, 800)
		tt.Frame()
		report("watch", tt)
	})
}
