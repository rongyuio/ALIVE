package ui

import (
	"fmt"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 面板建的是一份读得出来的历史，不是某一帧的切片。
//
// 1.0 的视图只建一次：把 DanmuLog 直接传给 ui.List，等于把建视图那一帧的历史
// 定死，之后新弹幕照进，面板再也不长。列表的项目绑在版本号上，历史长一条、
// 版本号推一格，列表才重取切片——这条量的是后果：后到的弹幕真的出现在面板里。
func TestPanelListGrowsWithHistory(t *testing.T) {
	a := newApp()
	a.clearDanmuLog()
	tt := ui.NewTester(func() { a.danmuPanelList() }, 400, 600)
	tt.Frame()

	// 面板已经建好、不会再重建：之后到的弹幕必须自己进来。
	for i := 0; i < 5; i++ {
		a.appendDanmuLog(danmuLine{Seq: uint64(100 + i), Text: fmt.Sprintf("后到 %d", i)})
	}
	tt.Frame()

	shows := func(want string) bool {
		for _, s := range tt.Texts() {
			if s == want {
				return true
			}
		}
		return false
	}
	for i := 0; i < 5; i++ {
		if want := fmt.Sprintf("后到 %d", i); !shows(want) {
			t.Fatalf("面板没显示 %q：列表还钉在首帧那份切片上", want)
		}
	}

	// 换台清空历史：列表必须跟着空，不许留着上一间的弹幕。
	a.clearDanmuLog()
	tt.Frame()
	if shows("后到 0") {
		t.Fatal("清空历史之后面板还留着上一间的弹幕")
	}
}

// 面板尾部只留 danmuPanelMaxLines 条：历史本身留 danmuLogMax，面板比它短。
func TestPanelLinesAreTrimmed(t *testing.T) {
	a := newApp()
	a.clearDanmuLog()
	total := danmuPanelMaxLines + 20
	for i := 0; i < total; i++ {
		a.appendDanmuLog(danmuLine{Seq: uint64(i + 1)})
	}
	got := a.panelLines()
	if len(got) != danmuPanelMaxLines {
		t.Fatalf("面板取到 %d 条，应为 %d", len(got), danmuPanelMaxLines)
	}
	if last := got[len(got)-1].Seq; last != uint64(total) {
		t.Fatalf("面板最后一条是 %d，应为 %d：截断截错了那一头", last, total)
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

// 平台色里有一支坏值就整张退回档位表：s.Hex 遇到 '#ZZZZZZ' 会 panic，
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

// 弹幕面板左沿的 5px 热区要真能拖：按下记下起点宽度，左移变宽、右移变窄，
// 并且钳在 168–320。热区在视图里排在列表之后，才不会被列表的可点内容盖住。
func TestPanelResizerDragsWidth(t *testing.T) {
	a := newPlayingPlayerApp(t, true)
	a.setDanmuPanelOn(true)
	a.setDanmuPanelW(240)
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()

	r, ok := tt.Find("拖动调整弹幕面板宽度")
	if !ok {
		t.Fatal("找不到弹幕面板拖拽热区")
	}
	from := ui.Point{X: r.X + 2, Y: r.Y + r.H/2}
	tt.Drag(from, ui.Point{X: from.X - 60, Y: from.Y})
	if a.getDanmuPanelW() != 300 {
		t.Fatalf("左拖 60 后宽度 = %v，应为 300", a.getDanmuPanelW())
	}

	r2, ok := tt.Find("拖动调整弹幕面板宽度")
	if !ok {
		t.Fatal("拖完之后找不到热区")
	}
	from2 := ui.Point{X: r2.X + 2, Y: r2.Y + r2.H/2}
	tt.Drag(from2, ui.Point{X: from2.X + 500, Y: from2.Y})
	if a.getDanmuPanelW() != danmuPanelMinW {
		t.Fatalf("右拖到底宽度 = %v，应为下限 %v", a.getDanmuPanelW(), danmuPanelMinW)
	}
}
