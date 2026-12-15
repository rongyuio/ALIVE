package ui

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 弹幕面板的 Key 不能捕获某一帧的局部切片。
//
// Key 存进长期 ListState：面板收起后 danmuPanelList 不再执行，闭包一直是旧
// 快照；别处调 Key 会拿到过期切片并越界。现在它每次现读 a.DanmuLog 并自己
// clamp，日志变长之后照样安全。
func TestPanelListKeySurvivesLogGrowth(t *testing.T) {
	a := newApp()
	a.DanmuLog = nil
	tt := ui.NewTester(func() { a.danmuPanelList() }, 400, 600)
	tt.Frame() // 面板建一帧，装好 Key

	// 面板不再重建的情况下日志变长：Key 必须读到新的那份，且不许越界。
	for i := 0; i < 5; i++ {
		a.DanmuLog = append(a.DanmuLog, danmuLine{Seq: uint64(100 + i)})
	}
	if got := a.PanelList.Key(4); got != uint64(104) {
		t.Fatalf("Key(4) = %v，应为 104：闭包还在读旧快照", got)
	}
	// 越界下标不许和真行撞身份。ListState 拿 Key 区分行，撞上就是两行共用一份
	// 状态（MyGo 在 Tester 里会直接 panic）。现在越界返回下标本身。
	for i := 0; i < 5; i++ {
		if a.PanelList.Key(999) == a.PanelList.Key(i) {
			t.Fatalf("越界下标 999 和第 %d 行撞了身份 %v", i, a.PanelList.Key(999))
		}
	}
}

// SC 卡片的取色：四个平台画同一张卡。
//
// 斗鱼、虎牙只给一支头部色，那一支不许当整张卡的底色——三段同色，金额
// 胶囊压在头部上就没有对比度，等于没有胶囊，这才是四个平台 SC 长得不一样
// 的原因。金额按档位落，不按最近的一档：B 站的颜色跟着档位走，房间可以把
// 最低档改成 ¥2，那条 SC 照样拿 ¥30 档的三支色。
func TestSuperChatColorsUseTierPalette(t *testing.T) {
	cases := []struct {
		price              int
		head, amount, body string
	}{
		{2, "#EDF5FF", "#7497CD", "#2A60B2"},
		{49, "#EDF5FF", "#7497CD", "#2A60B2"},
		{50, "#DBFFFD", "#7DA4BD", "#427D9E"},
		{99, "#DBFFFD", "#7DA4BD", "#427D9E"},
		{100, "#FFF1C5", "#ECCF75", "#E2B52B"},
		{499, "#FFF1C5", "#ECCF75", "#E2B52B"},
		{500, "#FFEAD2", "#E8AF79", "#E09443"},
		{999, "#FFEAD2", "#E8AF79", "#E09443"},
		{1000, "#FFE7E4", "#EE8B8B", "#E54D4D"},
		{1999, "#FFE7E4", "#EE8B8B", "#E54D4D"},
		{2000, "#FFD8D8", "#C86A7A", "#AB1A32"},
		{5000, "#FFD8D8", "#C86A7A", "#AB1A32"},
	}
	for _, tc := range cases {
		// 只带一支平台色（斗鱼、虎牙的情况），它必须被忽略。
		head, amount, body := superChatColors(danmuLine{Price: tc.price, Background: "#385fac"})
		if got := hexOf(head); got != tc.head {
			t.Errorf("¥%d 的头部色 = %s，应为 %s", tc.price, got, tc.head)
		}
		if got := hexOf(amount); got != tc.amount {
			t.Errorf("¥%d 的金额胶囊色 = %s，应为 %s", tc.price, got, tc.amount)
		}
		if got := hexOf(body); got != tc.body {
			t.Errorf("¥%d 的正文色 = %s，应为 %s", tc.price, got, tc.body)
		}
	}
}

// 平台三支齐全时按平台的画，档位表只在缺支的时候兜底。
//
// 值取 2019 年一个真实房间那条 ¥100 的粉紫卡：它的配色不在 B 站默认六档里，
// 但平台就是这么下发的，照画。
func TestSuperChatColorsPreferPlatformTriple(t *testing.T) {
	d := danmuLine{
		Price:            100,
		Background:       "#FFF4FB",
		BackgroundPrice:  "#AD5990",
		BackgroundBottom: "#86105D",
	}
	head, amount, body := superChatColors(d)
	for _, tc := range []struct{ name, got, want string }{
		{"头部色", hexOf(head), "#FFF4FB"},
		{"金额胶囊色", hexOf(amount), "#AD5990"},
		{"正文色", hexOf(body), "#86105D"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %s，应为平台下发的 %s", tc.name, tc.got, tc.want)
		}
	}
}

// 平台色里有一支坏值就整张退回档位表：ui.Hex 遇到 '#ZZZZZZ' 会 panic，
// 一条脏数据不许打崩渲染路径，也不许只换掉坏的那一段，做出半张平台的卡。
func TestSuperChatColorsDropMalformedPlatformColor(t *testing.T) {
	d := danmuLine{
		Price:            2000,
		Background:       "#FFD8D8",
		BackgroundPrice:  "#ZZZZZZ",
		BackgroundBottom: "#AB1A32",
	}
	head, amount, body := superChatColors(d)
	if got := hexOf(amount); got != "#C86A7A" {
		t.Errorf("坏色没被丢掉：金额胶囊色 = %s，应为档位表的 #C86A7A", got)
	}
	if got := hexOf(head); got != "#FFD8D8" {
		t.Errorf("头部色 = %s，应为档位表的 #FFD8D8", got)
	}
	if got := hexOf(body); got != "#AB1A32" {
		t.Errorf("正文色 = %s，应为档位表的 #AB1A32", got)
	}
}

// hexOf 把颜色写回 #RRGGBB。theme.HexOf 出的是小写，档位表写的是大写，
// 比较时统一成大写。
func hexOf(c s.Color) string { return strings.ToUpper(theme.HexOf(c)) }
