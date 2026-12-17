package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func dragTab(t *testing.T, tt *ui.Tester, fromLabel, toLabel string) {
	t.Helper()
	from, ok := tt.Find(fromLabel)
	if !ok {
		t.Fatalf("找不到 %s", fromLabel)
	}
	to, ok := tt.Find(toLabel)
	if !ok {
		t.Fatalf("找不到 %s", toLabel)
	}
	tt.Drag(from.Center(), to.Center())
	tt.Frame()
	tt.Frame()
}

func xOf(t *testing.T, tt *ui.Tester, label string) float32 {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %s", label)
	}
	return r.X
}

// 关注页把顶栏平台 tab 拖成新顺序，下面的平台筛选条立刻跟着换序。
func TestFollowsPlatformRowFollowsTopTabDrag(t *testing.T) {
	a := newApp()
	a.Router.Push(routeFollows)
	a.setFollows([]FollowRecord{
		{Platform: "douyu", RoomID: "1", Name: "甲"},
		{Platform: "bilibili", RoomID: "2", Name: "乙"},
		{Platform: "huya", RoomID: "3", Name: "丙"},
	})
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()

	dragTab(t, tt, "B站", "斗鱼")
	if a.getPlatformOrder()[0] != "bilibili" {
		t.Fatalf("前提：顶栏重排没生效：%v", a.getPlatformOrder())
	}
	if xb, xd := xOf(t, tt, "关注筛选:B站"), xOf(t, tt, "关注筛选:斗鱼"); !(xb < xd) {
		t.Fatalf("顶栏换成 B站 在 斗鱼 前面，筛选条还是旧的：B站 x=%.1f 斗鱼 x=%.1f", xb, xd)
	}
}

// 订阅分区的平台胶囊顺序同样跟着顶栏顺序走。
func TestSubscribeRowFollowsTopTabDrag(t *testing.T) {
	a := newApp()
	a.Router.Push(routeFollows)
	a.setFollowsSection(followsSectionSubs)
	a.setSubs([]Subscription{
		{PlatformID: "douyu", Platform: "斗鱼", Group: "网游", Name: "英雄联盟", CategoryID: "1"},
		{PlatformID: "bilibili", Platform: "B站", Group: "网游", Name: "英雄联盟", CategoryID: "2"},
	})
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()

	dragTab(t, tt, "B站", "斗鱼")
	if a.getPlatformOrder()[0] != "bilibili" {
		t.Fatalf("前提：顶栏重排没生效：%v", a.getPlatformOrder())
	}
	xb, xd := xOf(t, tt, "平台:B站 英雄联盟"), xOf(t, tt, "平台:斗鱼 英雄联盟")
	if !(xb < xd) {
		t.Fatalf("顶栏换成 B站 在 斗鱼 前面，订阅胶囊还是旧的：B站 x=%.1f 斗鱼 x=%.1f", xb, xd)
	}
}

// 关注列表的分组顺序也按顶栏顺序排，拖完 tab 当场换序。
func TestFollowsGridFollowsTopTabDrag(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.Router.Push(routeFollows)
	a.setFollows([]FollowRecord{
		{Platform: "douyu", RoomID: "1", Name: "甲", Live: true},
		{Platform: "bilibili", RoomID: "2", Name: "乙", Live: true},
	})
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()

	dragTab(t, tt, "B站", "斗鱼")
	if a.getPlatformOrder()[0] != "bilibili" {
		t.Fatalf("前提：顶栏重排没生效：%v", a.getPlatformOrder())
	}
	if xb, xd := xOf(t, tt, "关注的主播 乙"), xOf(t, tt, "关注的主播 甲"); !(xb < xd) {
		t.Fatalf("顶栏换成 B站 在 斗鱼 前面，关注列表还是旧的：乙 x=%.1f 甲 x=%.1f", xb, xd)
	}
}
