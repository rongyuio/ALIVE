package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 同一元素上挂两次 ui.Animate 时，1.0 的单槽 Transition 会让后者整份替换
// 前者。这三条盯住因此丢失的过渡：必须能在中间帧上量到过渡值，而不是
// 一帧跳到终点。判据都在像素上，改回「两条 Animate 写同一元素」必红。

func motionPixel(tt *ui.Tester, x, y int) [3]uint8 {
	r, g, b := pixelAt(tt.Image(), x, y)
	return [3]uint8{r, g, b}
}

func motionDist(a, b [3]uint8) int {
	d := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	dr, dg, db := d(a[0], b[0]), d(a[1], b[1]), d(a[2], b[2])
	return max(dr, max(dg, db))
}

// motionProgress 从像素估计从 rest 到 target 的过渡进度：取差最大的通道。
func motionProgress(rest, target, cur [3]uint8) float32 {
	best, bestSpan := 0, 0
	for i := range 3 {
		a, b := int(target[i])-int(rest[i]), int(cur[i])-int(rest[i])
		if absInt(a) > absInt(bestSpan) {
			best = b
			bestSpan = a
		}
	}
	if bestSpan == 0 {
		return 0
	}
	return float32(best) / float32(bestSpan)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// 分区搜索框聚焦时，边框 190ms 从透明过渡到 AccentInk，宽度 240ms 展开。
// 两条过渡必须同时在中间帧上动：同一元素挂两次 Animate 会让边框瞬间变纯
// 色，宽度单跑。
func TestCategorySearchFocusBorderAnimates(t *testing.T) {
	a := newApp()
	a.setGroups([]CategoryGroup{
		{Name: "网游", Categories: []string{"英雄联盟"}, CategoryIDs: []string{"1"}},
	})
	a.setGroupIndex(0)
	a.setCategoryIndex(0)

	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()
	tt.Frame()
	field, ok := tt.Find("分区搜索框")
	if !ok {
		t.Fatalf("找不到分区搜索框：%q", tt.Texts())
	}
	restW := field.W
	sx, sy := int(field.X+field.W/2), int(field.Y)
	rest := motionPixel(tt, sx, sy)

	if err := tt.Click("搜索分区"); err != nil {
		t.Fatalf("点不到搜索框：%v", err)
	}
	// 点击那一帧焦点刚落进框里，过渡还没起步；再推一帧到早期。
	tt.Frame()
	early := motionPixel(tt, sx, sy)
	wide, ok := tt.Find("分区搜索框")
	if !ok {
		t.Fatal("聚焦后找不到分区搜索框")
	}
	if wide.W <= restW || wide.W >= catSearchWide-0.5 {
		t.Errorf("聚焦早期宽度 %.1f，应在 %.1f 与 %.1f 之间（宽度过渡没在走）",
			wide.W, restW, catSearchWide)
	}

	tt.Advance(500 * time.Millisecond)
	end := motionPixel(tt, sx, sy)
	settled, _ := tt.Find("分区搜索框")
	if settled.W < catSearchWide-0.5 {
		t.Errorf("定格宽度 %.1f，应展开到 %.1f", settled.W, catSearchWide)
	}
	if motionDist(early, end) <= 3 {
		t.Errorf("聚焦早期边框色 %v 已和终态 %v 一样：190ms 的 Chrome 过渡被整份覆盖，颜色一帧跳到位",
			early, end)
	}
	if motionDist(early, rest) <= 3 {
		t.Errorf("聚焦早期边框色 %v 和未聚焦 %v 一样：过渡根本没开始", early, rest)
	}
	if motionDist(end, rest) <= 3 {
		t.Errorf("聚焦终态边框色 %v 和透明常态 %v 一样：终态不是 AccentInk", end, rest)
	}
}

// 卡片关注键悬停淡入走 Opacity 的 Micro 过渡。旧写法把 Opacity 的 Animate
// 放在了带 inkFade 的 Dynamic 之前，后者的 HoverInk 把它替换掉，淡入一帧
// 到位。
func TestCardFollowKeyFadesIn(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "77", Name: "甲主播", Title: "标题", Live: true, Viewers: 10}
	a.setPlatform(room.Platform)
	a.setStreamers([]Streamer{room})

	tt := ui.NewTester(a.Shell, 1280, 800)
	for range 4 {
		tt.Frame()
	}
	follow, ok := tt.Find("关注:" + room.Name)
	if !ok {
		t.Fatalf("卡片上没有关注键：%q", tt.Texts())
	}
	sx, sy := int(follow.X+follow.W/2), int(follow.Y+3)

	// 指针移开，确认关注键完全透明时的底图。
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	rest := motionPixel(tt, sx, sy)

	// 指针移到关注键上：键淡入，同时悬停底变深。
	tt.MoveTo(ui.Point{X: follow.X + follow.W/2, Y: follow.Y + follow.H/2})
	tt.Frame()
	early := motionPixel(tt, sx, sy)

	tt.Advance(400 * time.Millisecond)
	final := motionPixel(tt, sx, sy)
	if motionDist(final, rest) <= 3 {
		t.Fatalf("悬停后关注键没画出东西：rest %v final %v", rest, final)
	}
	if motionDist(early, final) <= 3 {
		t.Errorf("悬停后一帧关注键已是终态 %v（rest %v）：Opacity 过渡被 inkFade 覆盖，直接跳到位",
			early, final)
	}
	if motionDist(early, rest) <= 3 {
		t.Errorf("悬停后一帧关注键还是底图 %v：淡入没起步", early)
	}
	if motionDist(early, rest) >= motionDist(final, rest) {
		t.Errorf("早期 %v 比终态 %v 更接近底图 %v：中间帧不在过渡区间里", early, final, rest)
	}
}

// 平台胶囊的颜色过渡必须走 inkFade 的 HoverInk 弹簧，而不是被子元素上的
// subTagGrow 曲线（160ms ease-out）覆盖：同一元素两次 Animate 时后者会把
// Colors 抢走。两条曲线在 16ms/32ms 的进度差很大（弹簧约 0.05/0.16，
// ease-out 约 0.40/0.67），用像素反推进度即可区分。
func TestPlatformTagHoverCurve(t *testing.T) {
	a := newApp()
	a.Router = ui.NewRouter(routeFollows)
	a.setFollowsSection(followsSectionSubs)
	a.setPlatformOrder([]string{"bilibili", "douyu"})
	a.setSubs([]Subscription{
		{PlatformID: "bilibili", Platform: "B站", Group: "手游", Name: "鸣潮"},
		{PlatformID: "douyu", Platform: "斗鱼", Group: "手游休闲", Name: "鸣潮"},
	})
	a.setSubIndex(0)

	tt := ui.NewTester(a.Shell, 1280, 800)
	for range 4 {
		tt.Frame()
	}
	tag, ok := tt.Find("平台:斗鱼 鸣潮")
	if !ok {
		t.Fatalf("找不到平台胶囊：%q", tt.Texts())
	}
	sx, sy := int(tag.X+3), int(tag.Y+tag.H/2)
	rest := motionPixel(tt, sx, sy)

	// MoveTo 自带的那个帧已经走过了 16ms 的弹簧步；这里按 16ms 与 32ms
	// 两个时刻取样比对。
	tt.MoveTo(ui.Point{X: tag.X + tag.W/2, Y: tag.Y + tag.H/2})
	at16 := motionPixel(tt, sx, sy)
	tt.Frame()
	at32 := motionPixel(tt, sx, sy)

	tt.Advance(600 * time.Millisecond)
	target := motionPixel(tt, sx, sy)
	if motionDist(target, rest) <= 3 {
		t.Fatalf("悬停后胶囊底色没变：rest %v target %v", rest, target)
	}

	spring := ui.SpringOptions{Stiffness: 460, Damping: 42, Mass: 1}
	want16 := float32(spring.Progress(16 * time.Millisecond))
	want32 := float32(spring.Progress(32 * time.Millisecond))
	got16 := motionProgress(rest, target, at16)
	got32 := motionProgress(rest, target, at32)
	// 16ms 时 ease-out 160ms 已经到约 0.40；弹簧才 0.05。留出像素量化
	// 误差后仍能把两条曲线分开。
	if math.Abs(float64(got16-want16)) > 0.08 {
		t.Errorf("16ms 颜色进度 %.2f，HoverInk 弹簧应为 %.2f（ease-out 会到 ~0.40）：被 subTagGrow 覆盖了",
			got16, want16)
	}
	if math.Abs(float64(got32-want32)) > 0.08 {
		t.Errorf("32ms 颜色进度 %.2f，HoverInk 弹簧应为 %.2f（ease-out 会到 ~0.67）",
			got32, want32)
	}
	if got16 > 0.25 || got32 > 0.45 {
		t.Errorf("16ms/32ms 颜色进度 %.2f/%.2f 太快，像是走了 subTagGrow 的 ease-out 而不是弹簧",
			got16, got32)
	}
}
