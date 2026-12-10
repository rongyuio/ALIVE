package live

import (
	"encoding/json"
	"testing"
)

// danmuWithMedal 拼一条 DANMU_MSG：medal 是 info[0][15].user.medal 那一段，
// content 是正文。形状照真实 payload 摆，blivedm 按固定下标取值。
func danmuWithMedal(medal map[string]any, content string) []byte {
	info0 := make([]any, 16)
	info0[0] = 0
	info0[13] = map[string]any{}
	info0[15] = map[string]any{
		"extra": map[string]any{},
		"user":  map[string]any{"medal": medal},
	}
	body, err := json.Marshal(map[string]any{
		"cmd": "DANMU_MSG",
		"info": []any{
			info0,
			content,
			[]any{12345, "观众甲", 0, 0, 0, 10000, 1, ""},
			[]any{19, "ASAKI", "Asaki大人", 6154037, 12632256},
			[]any{}, 0, 0, 0, 0, 0, 0,
		},
	})
	if err != nil {
		panic(err)
	}
	return body
}

func collectDanmu(t *testing.T, body []byte) []Danmu {
	t.Helper()
	var got []Danmu
	s := &biliDanmaku{realID: 6154037, onMessage: func(d Danmu) { got = append(got, d) }}
	s.handleCommand(body)
	return got
}

func medalOf(name string, level, light int, start, end string) map[string]any {
	return map[string]any{
		"name": name, "level": level, "is_light": light,
		"v2_medal_color_start": start, "v2_medal_color_end": end,
		"color_start": 13081892,
	}
}

// 牌子点亮时（is_light = 1）payload 给的是这一档的配色，界面照它画。
func TestBiliDanmuKeepsLitMedalColor(t *testing.T) {
	got := collectDanmu(t, danmuWithMedal(medalOf("ASAKI", 19, 1, "#C770A499", "#C770A499"), "亮着的牌子"))
	if len(got) != 1 {
		t.Fatalf("派生了 %d 条弹幕，应为 1", len(got))
	}
	m := got[0].Medal
	if m.Name != "ASAKI" || m.Level != 19 {
		t.Fatalf("粉丝牌 = %+v，应为 ASAKI 19", m)
	}
	if m.Color != "#C770A499" || m.ColorEnd != "#C770A499" {
		t.Fatalf("牌子配色 = %q / %q，应为 #C770A499", m.Color, m.ColorEnd)
	}
}

// 牌子熄灭（is_light = 0）时 B 站网页端这条消息不带牌子，payload 给的三支色
// 全是灰 #919298CC。照着画，面板里就会多出一条平台上没有的灰牌子。
func TestBiliDanmuDropsUnlitMedal(t *testing.T) {
	got := collectDanmu(t, danmuWithMedal(medalOf("ASAKI", 19, 0, "#919298CC", "#919298CC"), "熄灭的牌子"))
	if len(got) != 1 {
		t.Fatalf("派生了 %d 条弹幕，应为 1", len(got))
	}
	if m := got[0].Medal; m.Name != "" || m.Color != "" {
		t.Fatalf("熄灭的牌子不该带出来：%+v", m)
	}
}

// 老消息没有 is_light 这个字段：没有依据吞掉已有的牌子，按点亮处理。
func TestBiliDanmuKeepsMedalWithoutLightField(t *testing.T) {
	medal := medalOf("ASAKI", 19, 1, "#3FB4F699", "#3FB4F699")
	delete(medal, "is_light")
	got := collectDanmu(t, danmuWithMedal(medal, "老消息"))
	if len(got) != 1 {
		t.Fatalf("派生了 %d 条弹幕，应为 1", len(got))
	}
	m := got[0].Medal
	if m.Name != "ASAKI" || m.Color != "#3FB4F699" {
		t.Fatalf("缺 is_light 时牌子丢了：%+v", m)
	}
}
