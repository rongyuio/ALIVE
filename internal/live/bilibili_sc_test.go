package live

import (
	"testing"
)

// 真实 super_chat_message 样本（¥30 档，2026-11-18 抓取）：
// 三支色各管一处——头部 #EDF5FF 近白、金额胶囊 #7497CD、正文色块 #2A60B2。
//
// 以前只解析 background_color，金额胶囊只好拿头部色顶，近白底上压白字，
// 面板里那条 SC 就是一团看不清的白胶囊。
func TestBiliSuperChatCarriesAllPlatformColors(t *testing.T) {
	const payload = `{"cmd":"SUPER_CHAT_MESSAGE","data":{` +
		`"id":954,"uid":440548446,"price":30,"rate":1000,` +
		`"message":"B站居然也有SC了","background_image":"https://i0.hdslb.com/bfs/live/x.png",` +
		`"background_color":"#EDF5FF","background_icon":"",` +
		`"background_price_color":"#7497CD","background_bottom_color":"#2A60B2",` +
		`"ts":1569256286,"medal_info":{"medal_level":15,"medal_name":"铃咕咕","medal_color":"#ff86b2"},` +
		`"user_info":{"uname":"观众甲","user_level":21,"level_color":"#5896de"},` +
		`"time":60,"start_time":1569256285,"end_time":1569256346}}`

	var got []Danmu
	s := &biliDanmaku{realID: 4316215, onMessage: func(d Danmu) { got = append(got, d) }}
	s.handleCommand([]byte(payload))

	if len(got) != 1 {
		t.Fatalf("派生了 %d 条弹幕，应为 1", len(got))
	}
	d := got[0]
	if d.Kind != DanmuSuperChat {
		t.Fatalf("Kind = %q，应为 %q", d.Kind, DanmuSuperChat)
	}
	if d.Price != 30 {
		t.Errorf("Price = %d，应为 30", d.Price)
	}
	if d.Background != "#EDF5FF" {
		t.Errorf("Background = %q，应为 #EDF5FF", d.Background)
	}
	if d.BackgroundPrice != "#7497CD" {
		t.Errorf("BackgroundPrice = %q，应为 #7497CD", d.BackgroundPrice)
	}
	if d.BackgroundBottom != "#2A60B2" {
		t.Errorf("BackgroundBottom = %q，应为 #2A60B2", d.BackgroundBottom)
	}
}

// 平台字段是不可信字符串，ui.Hex 遇到坏值直接 panic。
// 坏色必须在协议层就丢成空串，让界面退回强调色，而不是打崩渲染路径。
func TestBiliSuperChatDropsMalformedColors(t *testing.T) {
	const payload = `{"cmd":"SUPER_CHAT_MESSAGE","data":{` +
		`"price":50,"message":"hi","background_color":"#ZZZZZZ",` +
		`"background_price_color":"#7497C","background_bottom_color":"red",` +
		`"user_info":{"uname":"观众乙","user_level":3}}}`

	var got []Danmu
	s := &biliDanmaku{realID: 4316215, onMessage: func(d Danmu) { got = append(got, d) }}
	s.handleCommand([]byte(payload))

	if len(got) != 1 {
		t.Fatalf("派生了 %d 条弹幕，应为 1", len(got))
	}
	d := got[0]
	if d.Background != "" || d.BackgroundPrice != "" || d.BackgroundBottom != "" {
		t.Fatalf("坏色没被丢掉：head=%q price=%q bottom=%q",
			d.Background, d.BackgroundPrice, d.BackgroundBottom)
	}
}
