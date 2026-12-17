package ui

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 换配色是 190ms 的 EaseOut 交叉淡入（Oklab 混合），不是硬切；中途再换
// 目标从当前混合色继续；首帧 / 高对比变化直切；减少动效下仍做（NonMotion）。
// 换配色不重建外壳（不丢列表滚动与焦点），悬停/按下层的动态样式也跟着换。
func TestPaletteSwitchCrossfades(t *testing.T) {
	prev := theme.Current()
	t.Cleanup(func() { theme.Show(prev) })

	a := newApp()
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()

	var dark []*theme.Palette
	for i := range theme.Palettes {
		if theme.Palettes[i].Dark {
			dark = append(dark, &theme.Palettes[i])
		}
	}
	if len(dark) < 3 {
		t.Fatalf("want 3 dark palettes, got %d", len(dark))
	}

	a.setThemeMode(themeModeDark)
	a.setPaletteID(dark[0].ID)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if got := theme.Current().ID; got != dark[0].ID {
		t.Fatalf("settled palette = %q want %q", got, dark[0].ID)
	}
	key0 := a.ensureShellKey().Peek()

	// 切换后的第一帧 temp=0：颜色还是旧的（不跳），目标元数据已经更新。
	a.setPaletteID(dark[1].ID)
	tt.Frame()
	cur := theme.Current()
	if cur.ID != dark[1].ID {
		t.Fatalf("target id = %q want %q", cur.ID, dark[1].ID)
	}
	if cur.BgPrimary != dark[0].BgPrimary {
		t.Fatalf("first frame should show old colors: got %v want %v", cur.BgPrimary, dark[0].BgPrimary)
	}
	r, g, b := pixelAt(tt.Image(), 640, 400)
	if r != dark[0].BgPrimary.R || g != dark[0].BgPrimary.G || b != dark[0].BgPrimary.B {
		t.Fatalf("first-frame pixel = %d,%d,%d want %v", r, g, b, dark[0].BgPrimary)
	}

	// 32ms 处是中间色，而且画到屏幕上的是同一个中间色。
	tt.Advance(32 * time.Millisecond)
	mid := theme.Current().BgPrimary
	if mid == dark[0].BgPrimary || mid == dark[1].BgPrimary {
		t.Fatalf("mid should be a blend, got %v", mid)
	}
	r, g, b = pixelAt(tt.Image(), 640, 400)
	if r != mid.R || g != mid.G || b != mid.B {
		t.Fatalf("mid pixel = %d,%d,%d want blend %v", r, g, b, mid)
	}

	// 中途换目标：从当前混合色出发（不跳回上一套起点）。
	before := theme.Current().BgPrimary
	a.setPaletteID(dark[2].ID)
	tt.Frame()
	if got := theme.Current().BgPrimary; got != before {
		t.Fatalf("retarget jumped: %v -> %v", before, got)
	}
	if got := theme.Current().ID; got != dark[2].ID {
		t.Fatalf("retarget id = %q want %q", got, dark[2].ID)
	}
	if got := a.ensureShellKey().Peek(); got != key0 {
		t.Fatalf("shellKey changed on palette switch: %v -> %v", key0, got)
	}
	tt.Advance(250 * time.Millisecond)
	if got := theme.Current().BgPrimary; got != dark[2].BgPrimary {
		t.Fatalf("retarget settle = %v want %v", got, dark[2].BgPrimary)
	}

	// 高对比开关变化直切，不淡入。
	hc := theme.FindHC(dark[2].ID)
	if hc == nil {
		t.Fatal("no HC palette")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, HighContrast: true})
	tt.Frame()
	if got := theme.Current().ID; got != hc.ID {
		t.Fatalf("HC palette = %q want %q", got, hc.ID)
	}
	if got := theme.Current().BgPrimary; got != hc.BgPrimary {
		t.Fatalf("HC switch should snap: got %v want %v", got, hc.BgPrimary)
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if got := theme.Current().BgPrimary; got != dark[2].BgPrimary {
		t.Fatalf("HC off snap = %v want %v", got, dark[2].BgPrimary)
	}
}

// 悬停层（s.Dynamic 包着的 s.Hover）跟着配色令牌重算，不只在构建时取一次。
func TestHoverFillFollowsPalette(t *testing.T) {
	prev := theme.Current()
	t.Cleanup(func() { theme.Show(prev) })

	var p1, target *theme.Palette
	for i := range theme.Palettes {
		p := &theme.Palettes[i]
		if p1 == nil {
			p1 = p
			continue
		}
		if p.Dark == p1.Dark && p.Accent != p1.Accent && p.Accent.IsSet() {
			target = p
			break
		}
	}
	if target == nil {
		t.Fatal("need two palettes with different accents")
	}
	theme.Show(p1)
	ht := ui.NewTesterWith(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Style(hoverFillRest(theme.BgSecondary, theme.Accent))
	}, 80, 80, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	ht.Frame()
	ht.MoveTo(ui.Point{X: 40, Y: 40})
	ht.Advance(250 * time.Millisecond)
	theme.Show(target)
	ht.Advance(2 * time.Second) // 悬停底色走 Slide 弹簧，等它停稳
	r, g, b := pixelAt(ht.Image(), 40, 40)
	if r != target.Accent.R || g != target.Accent.G || b != target.Accent.B {
		t.Fatalf("hover after palette switch = %d,%d,%d want %v", r, g, b, target.Accent)
	}
}
