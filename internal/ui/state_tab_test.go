package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"alive/internal/appdir"
)

// seedState 在临时配置目录写一份 state.json，返回从它恢复出来的 App。
//
// 判据只关心「落盘 → 读回」这一段，所以不碰窗口、不跑帧。
func seedState(t *testing.T, body string) *App {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	// os.UserConfigDir 在 Windows 上读 AppData；把它指到临时目录。
	if err := appdir.Init(); err != nil {
		t.Skipf("拿不到配置目录：%v", err)
	}
	full := appdir.User()
	if err := os.MkdirAll(full, 0o755); err != nil {
		t.Skipf("建不了目录：%v", err)
	}
	if err := os.WriteFile(filepath.Join(full, "state.json"), []byte(body), 0o644); err != nil {
		t.Skipf("写不了 state.json：%v", err)
	}
	a := newApp()
	a.restore()
	return a
}

// 快照记的是「下次该回哪一格」，不是「现在这一帧在哪」：停在播放页时，
// 落的必须是从哪进来的那一页。从关注页（含悲鸣观测）进来的落回关注，
// 从平台列表进来的落回那家平台。
func TestSnapshotRestoreTabLeavesPlayerForItsOrigin(t *testing.T) {
	cases := []struct {
		name    string
		origin  string
		section int
		tab     string
	}{
		{"从关注页进", routeFollows, followsSectionStreamers, "follows"},
		{"从悲鸣观测进", routeFollows, followsSectionWatch, "follows"},
		{"从平台列表进", routeHome, followsSectionStreamers, "douyin"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := newApp()
			a.setPlatform("douyin")
			a.playerReturnRoute, a.playerReturnSection = c.origin, c.section
			a.setFollowsSection(c.section)
			a.Router.Push(routePlayer)
			a.markDirty()

			data, _, ok := a.stateSnapshot()
			if !ok {
				t.Fatal("拍不出快照")
			}
			var got struct {
				Tab string `json:"tab"`
			}
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatalf("快照解不开：%v", err)
			}
			if got.Tab != c.tab {
				t.Errorf("停在播放页时记下的 tab = %q，应为 %q", got.Tab, c.tab)
			}
		})
	}
}

// 落盘 → 重启：平台 tab 回到上次选中的那一家。
func TestRestoreReturnsToLastPlatformTab(t *testing.T) {
	a := seedState(t, `{"tab":"douyin","platform":"douyin"}`)
	if a.getPlatform() != "douyin" {
		t.Errorf("重启后平台 = %q，应为 douyin", a.getPlatform())
	}
	if a.Router.Path() != routeHome {
		t.Errorf("重启后路由 = %q，应为首页", a.Router.Path())
	}
}

// 落盘 → 重启：停在关注页的悲鸣观测，就回到那一屏。
func TestRestoreReturnsToWatchWall(t *testing.T) {
	a := seedState(t, `{"tab":"follows","platform":"douyu","followsSection":"watch"}`)
	if a.getPlatform() != "douyu" {
		t.Errorf("重启后平台 = %q，应为 douyu", a.getPlatform())
	}
	if a.Router.Path() != routeFollows {
		t.Errorf("重启后路由 = %q，应为关注页", a.Router.Path())
	}
	if !a.onWatchWall() {
		t.Errorf("重启后不在悲鸣观测：分区 = %d", a.getFollowsSection())
	}
}

// 落盘 → 重启：关注页的平台筛选也要还在。
func TestRestoreReturnsToFollowsPlatformFilter(t *testing.T) {
	a := seedState(t, `{"follows":["huya|某主播"],"followsPlatform":"huya"}`)
	if a.getFollowsPlatform() != "huya" {
		t.Errorf("重启后关注筛选 = %q，应为 huya", a.getFollowsPlatform())
	}
}

// 筛选的平台已经没有关注了：选中值收拢回「全部」，不能停在一个不存在的
// 平台上过滤出一份空列表。
func TestRestoreDropsFollowsPlatformWithoutFollows(t *testing.T) {
	a := seedState(t, `{"follows":[],"followsPlatform":"huya"}`)
	if a.getFollowsPlatform() != "" {
		t.Errorf("关注里没有 huya，筛选却是 %q，应为空", a.getFollowsPlatform())
	}
}

// 文件里是坏值：不能把界面切到一个不存在的平台或页面。
func TestRestoreIgnoresUnknownTab(t *testing.T) {
	a := seedState(t, `{"tab":"nope","platform":"nope","followsPlatform":"nope"}`)
	if a.getPlatform() != "douyu" {
		t.Errorf("坏 tab 被当成了平台：%q", a.getPlatform())
	}
	if a.Router.Path() != routeHome {
		t.Errorf("坏 tab 把路由带到了 %q", a.Router.Path())
	}
	if a.getFollowsPlatform() != "" {
		t.Errorf("坏筛选项没被丢掉：%q", a.getFollowsPlatform())
	}
}
