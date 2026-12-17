package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 同一间房在两个分组下各订过一次时，chip 上这家平台只能出现一次。
//
// subChipKey 只认分区名（同一分区在各平台的分组名不一致），所以两条记录会
// 合进同一枚 chip。合并时不去重，条上就是两枚一模一样的平台胶囊；取消订阅
// 只删第一条，胶囊还在——「点了取消，东西没走」。
func TestSubChipsMergeSamePlatformAcrossGroups(t *testing.T) {
	a := newApp()
	a.setSubs([]Subscription{
		{PlatformID: "bilibili", Platform: "B站", Group: "手游", Name: "鸣潮"},
		{PlatformID: "bilibili", Platform: "B站", Group: "手游休闲", Name: "鸣潮"},
		{PlatformID: "douyu", Platform: "斗鱼", Group: "手游休闲", Name: "鸣潮"},
	})

	chips := a.subChips()
	if len(chips) != 1 {
		t.Fatalf("同名的订阅被拆成了 %d 枚 chip", len(chips))
	}
	if got := chipPlatforms(chips[0]); got != "斗鱼、B站" {
		t.Fatalf("chip 上的平台 = %q，应为「斗鱼、B站」", got)
	}

	// 取消订阅要删掉这家在**所有分组**下的那条，否则胶囊还留在条上。
	a.removeSubPlatform(chips[0], "bilibili")
	chips = a.subChips()
	if len(chips) != 1 {
		t.Fatalf("取消 B 站之后 chip 数 = %d，应为 1", len(chips))
	}
	if got := chipPlatforms(chips[0]); got != "斗鱼" {
		t.Fatalf("取消之后 chip 上的平台 = %q，应为斗鱼", got)
	}
	for _, s := range a.getSubs() {
		if s.PlatformID == "bilibili" {
			t.Fatalf("取消之后还留着 %v", s)
		}
	}
}

// 订阅 chip 的活动平台必须可观察：点同一枚 chip 里的另一家平台胶囊时，
// 实底胶囊和右侧「取消订阅」删哪一家都要跟着换，不能停在建视图那一刻那家。
func TestSubActivePlatformIsObservable(t *testing.T) {
	a := newApp()
	a.setSubs([]Subscription{
		{PlatformID: "bilibili", Platform: "B站", Group: "手游", Name: "鸣潮", CategoryID: "1"},
		{PlatformID: "douyu", Platform: "斗鱼", Group: "手游休闲", Name: "鸣潮", CategoryID: "2"},
	})
	chips := a.subChips()
	if len(chips) != 1 {
		t.Fatalf("前提：应只有一枚 chip，实际 %d", len(chips))
	}
	tt := ui.NewTester(func() {
		ui.Text(func() string { return a.activeSub(chips[0]).PlatformID })
	}, 200, 50)
	tt.Frame()
	before := a.activeSub(chips[0]).PlatformID
	if !tt.HasText(before) {
		t.Fatalf("初始活动平台应是 %s：%v", before, tt.Texts())
	}
	other := "bilibili"
	if before == "bilibili" {
		other = "douyu"
	}
	a.activateSubChipPlatform(0, chips[0], other)
	tt.Frame()
	if !tt.HasText(other) {
		t.Fatalf("切平台后活动平台应显示 %s，实际 %v", other, tt.Texts())
	}
	if a.activeSub(chips[0]).PlatformID != other {
		t.Fatalf("activeSub 没有跟着变：%s", a.activeSub(chips[0]).PlatformID)
	}
}
