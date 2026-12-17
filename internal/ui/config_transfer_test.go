package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConfigExportImportRoundTrip(t *testing.T) {
	src := newApp()
	src.setFollows([]FollowRecord{
		{Platform: "douyu", RoomID: "1", Name: "甲"},
		{Platform: "bilibili", RoomID: "2", Name: "乙"},
	})
	src.setSubs([]Subscription{{PlatformID: "douyu", Group: "热门", Name: "网游", CategoryID: "1_2"}})
	src.setWatchRooms([]Streamer{{Platform: "douyu", RoomID: "9", Name: "丙"}})
	src.roomChoices = map[string]roomChoice{"douyu|9": {Quality: "蓝光4M", Line: "线路7", LineID: "hw-h5"}}
	src.setPaletteID("tech-night")
	src.setThemeMode(themeModeDark)
	src.setDefaultVolume(0.4)
	src.setDanmuOn(false)
	src.setDanmuFont(24)
	src.setDanmuDur(12 * time.Second)
	src.setDanmuFilters([]string{"广告"})
	src.setDanmuColor(rgbaColor([4]uint8{1, 2, 3, 255}))

	data, err := json.Marshal(src.buildConfigFile())
	if err != nil {
		t.Fatalf("序列化导出配置失败：%v", err)
	}
	parsed, err := parseConfigFile(data)
	if err != nil {
		t.Fatalf("读回自己导出的文件失败：%v", err)
	}

	dst := newApp()
	plan := dst.planImport("snap.json", parsed)
	if plan.empty() || plan.Adds == "" {
		t.Fatalf("导入一份有内容的配置却算出空计划：%+v", plan)
	}
	dst.setSyncPlan(&plan)
	dst.confirmImport()

	if len(dst.getFollows()) != 2 || dst.getFollows()[0].Name != "甲" || dst.getFollows()[1].Name != "乙" {
		t.Errorf("关注没有按文件导入：%+v", dst.getFollows())
	}
	if len(dst.getSubs()) != 1 || dst.getSubs()[0].Name != "网游" {
		t.Errorf("订阅没有按文件导入：%+v", dst.getSubs())
	}
	if len(dst.getWatchRooms()) != 1 || dst.getWatchRooms()[0].RoomID != "9" {
		t.Errorf("观测墙没有按文件导入：%+v", dst.getWatchRooms())
	}
	if got := dst.roomChoiceOf("douyu|9"); got != (roomChoice{Quality: "蓝光4M", Line: "线路7", LineID: "hw-h5"}) {
		t.Errorf("房间档位没有按文件导入：%+v", got)
	}
	if dst.getPaletteID() != "tech-night" || dst.getThemeMode() != themeModeDark {
		t.Errorf("主题没有按文件导入：%s / %s", dst.getPaletteID(), dst.getThemeMode())
	}
	if dst.focusVolume() != 0.4 {
		t.Errorf("音量应为 0.4，得到 %v", dst.focusVolume())
	}
	if dst.getDanmuOn() || dst.getDanmuFont() != 24 || dst.getDanmuDur() != 12*time.Second {
		t.Errorf("弹幕设置没有按文件导入：%+v", dst.danmuState())
	}
	if len(dst.getDanmuFilters()) != 1 || dst.getDanmuFilters()[0] != "广告" {
		t.Errorf("屏蔽词没有按文件导入：%v", dst.getDanmuFilters())
	}
	if dst.getSyncPlan() != nil {
		t.Error("确认导入之后待确认的计划应当清掉")
	}

	// 同一份文件再导一次：本机已经一样，计划应当为空。
	if again := dst.planImport("snap.json", parsed); !again.empty() {
		t.Errorf("同一份文件再导一次还会改动：%s %v", again.Adds, again.Overwrites)
	}
}

func TestParseConfigFileRejectsForeignAndBroken(t *testing.T) {
	if _, err := parseConfigFile([]byte("{not json")); err == nil {
		t.Error("坏 JSON 应当报错")
	}
	if _, err := parseConfigFile([]byte(`{"app":"OTHER"}`)); err == nil {
		t.Error("不是 ALIVE 导出的文件应当报错")
	} else if !strings.Contains(err.Error(), "ALIVE") {
		t.Errorf("报错该点明不是 ALIVE 的文件：%v", err)
	}
}

func TestPlanImportSkipsGhostsAndDupes(t *testing.T) {
	a := newApp()
	a.setFollows([]FollowRecord{{Platform: "douyu", RoomID: "1", Name: "甲"}})

	f := configFile{
		App: configApp,
		Follows: []FollowRecord{
			{Platform: "douyu", RoomID: "1", Name: "甲"}, // 本机已有
			{Platform: "", RoomID: "2", Name: "无平台"},    // 认不出是谁
			{Platform: "douyu", RoomID: "3", Name: ""},  // 认不出是谁
			{Platform: "douyu", RoomID: "4", Name: "乙"}, // 该进
			{Platform: "douyu", RoomID: "4", Name: "乙"}, // 同一份文件里重复
		},
		Subscriptions: []Subscription{{PlatformID: "douyu", Name: ""}, {PlatformID: "", Name: "无平台"}},
	}
	// 没有弹幕段：不能把本机弹幕设置当成「改成零」。
	a.setDanmuOn(true)

	p := a.planImport("x.json", f)
	if len(p.Follows) != 1 || p.Follows[0].Name != "乙" {
		t.Errorf("关注新增应为 1 条（乙），得到 %+v", p.Follows)
	}
	if len(p.Subs) != 0 {
		t.Errorf("缺平台或订阅名的订阅应当跳过，得到 %+v", p.Subs)
	}
	if p.DanmuChanged {
		t.Errorf("文件没有弹幕段却改了弹幕设置：%+v", p.Danmu)
	}
	if !a.getDanmuOn() {
		t.Error("计划阶段就改了本机状态")
	}
}

func TestCancelImportLeavesStateAlone(t *testing.T) {
	a := newApp()
	f := configFile{App: configApp, Follows: []FollowRecord{{Platform: "douyu", RoomID: "7", Name: "丁"}}}
	p := a.planImport("x.json", f)
	a.setSyncPlan(&p)
	a.setSyncError("旧的错")
	a.cancelImport()
	if a.getSyncPlan() != nil || a.getSyncError() != "" {
		t.Fatalf("取消导入之后还留着计划或错误：%v %q", a.getSyncPlan(), a.getSyncError())
	}
	if len(a.getFollows()) != 0 {
		t.Error("取消导入之后本机关注被改了")
	}
}

func TestReadConfigFileRejectsOversizeAndMissing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "nope.json")
	if _, err := readConfigFile(missing); err == nil {
		t.Error("不存在的文件应当报错")
	}

	big := filepath.Join(dir, "big.json")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(make([]byte, maxConfigFileSize+1)); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if _, err := readConfigFile(big); err == nil || !strings.Contains(err.Error(), "太大") {
		t.Errorf("超过上限的文件应当被拒，得到 %v", err)
	}
}

func TestImportNoticeAndEmpty(t *testing.T) {
	var p importPlan
	if p.notice() != "没有可导入的内容：本机数据已经是最新的" {
		t.Errorf("空计划的提示不对：%q", p.notice())
	}
	p.Adds = "1 位关注"
	p.Overwrites = []string{"音量 10% → 20%"}
	if got := p.notice(); !strings.Contains(got, "新增 1 位关注") || !strings.Contains(got, "覆盖 1 项设置") {
		t.Errorf("导入完成提示不对：%q", got)
	}
}
