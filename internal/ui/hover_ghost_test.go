package ui

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 选中态由滑块画的那几排（顶栏平台 tab、一级分区、二级分区、关注页的分区
// 与平台筛选、订阅页的 chip），悬停底和滑块是**两块材质**。两块同时在场、
// 尤其相邻的时候，看起来是「两个选中」叠在一起。
//
// 两根线钉在这里：
//   - 点中的那一格，从点下去的那一帧起就只有滑块，不再铺 hover 底；
//   - hover 底要么整块在、要么整块不在，不许从旧值淡出——淡出要跑满弹簧，
//     这段时间它正压在往这一格滑过来的滑块上。
//
// 两条都是像素判据：改成「少调一次 AnimateColor」或者「用旧值算选中」都会红。

// pillProbe 是一枚胶囊里、字左边的一点：落在填充里，又不压在字形上。
func pillProbe(t *testing.T, tt *ui.Tester, label string, dx, dy float32) (int, int) {
	t.Helper()
	b, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %q", label)
	}
	return int(b.X + dx), int(b.Y + b.H/2 + dy)
}

// isClose 是「同一种填充」：实色填充渲染出来就是那个值，留 3 给抗锯齿。
func isClose(c [3]uint8, want s.Color) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(c[0], want.R) <= 3 && d(c[1], want.G) <= 3 && d(c[2], want.B) <= 3
}

func probeColor(tt *ui.Tester, x, y int) [3]uint8 {
	r, g, b := pixelAt(tt.Image(), x, y)
	return [3]uint8{r, g, b}
}

// 顶栏平台 tab：悬停邻居时那一格有 hover 底，点下去之后必须立刻交给滑块。
func TestNavTabClickLeavesNoHoverGhost(t *testing.T) {
	a := newApp()
	a.setPlatform("bilibili")
	a.setPlatformOrder([]string{"bilibili", "douyu", "huya", "douyin"})
	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()
	tt.Frame()

	px, py := pillProbe(t, tt, "斗鱼", 8, 0)
	b, _ := tt.Find("斗鱼")
	cx, cy := b.X+b.W/2, b.Y+b.H/2

	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Advance(400 * time.Millisecond)
	if c := probeColor(tt, px, py); !isClose(c, theme.FillTertiary()) {
		t.Fatalf("悬停时取样点 %d,%d 是 %v，应为 FillTertiary %v——取样点不在胶囊里，后面两条判据都是空的",
			px, py, c, theme.FillTertiary())
	}

	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Release(ui.Point{X: cx, Y: cy})
	// 松手那一帧滑块还在 B站（弹簧下一帧才起动），此时斗鱼这一格就该没有底了。
	if c := probeColor(tt, px, py); isClose(c, theme.FillTertiary()) {
		t.Errorf("点中斗鱼的那一帧，它自己还铺着 hover 底：滑块同时往这一格走，两层颜色叠在一起")
	}
	for _, d := range []time.Duration{16 * time.Millisecond, 48 * time.Millisecond, 120 * time.Millisecond, 260 * time.Millisecond} {
		tt.Advance(d)
		if c := probeColor(tt, px, py); isClose(c, theme.FillTertiary()) {
			t.Errorf("点中斗鱼 %v 后它仍是 hover 底 %v：淡出盖在滑块上", d, c)
		}
	}
}

// 一级分区（AccentSoft 软底滑块）：同一件事的另一半——hover 底的色值状态
// 必须跟着收场。选中期间只是「不调 AnimateColor」的话，色值会停在最后一次
// 悬停的颜色上，等这格重新可悬停时从那个旧值淡出，原地留下一块灰。
func TestGroupTabHoverFillSettlesWhileSelected(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setGroups([]CategoryGroup{
		{Name: "热门", Categories: []string{"推荐"}, CategoryIDs: []string{"1"}},
		{Name: "手游", Categories: []string{"王者荣耀"}, CategoryIDs: []string{"2"}},
	})
	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()
	tt.Frame()

	px, py := pillProbe(t, tt, "分区:手游", 6, 0)
	mob, ok := tt.Find("分区:手游")
	if !ok {
		t.Fatal("找不到「手游」分区 tab")
	}
	hot, ok := tt.Find("分区:热门")
	if !ok {
		t.Fatal("找不到「热门」分区 tab")
	}
	click := func(b ui.Rect) {
		tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		tt.Advance(400 * time.Millisecond)
		tt.Press(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, 0)
		tt.Release(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	}

	// 先选中「手游」，让它带着 hover 底进入选中态。
	click(mob)
	tt.Advance(400 * time.Millisecond)

	// 再选中「热门」：「手游」既不是选中项、指针也不在上面，那格什么都不该有。
	click(hot)
	for _, d := range []time.Duration{0, 16 * time.Millisecond, 48 * time.Millisecond, 120 * time.Millisecond} {
		tt.Advance(d)
		if c := probeColor(tt, px, py); isClose(c, theme.FillQuaternary()) {
			t.Errorf("换到「热门」%v 后，「手游」那格还留着 hover 底 %v：选中期间色值没跟上去", d, c)
		}
	}
}
