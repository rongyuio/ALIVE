package ui

// 指针扫过列表时一帧要花多少：量的是 1.0 的写法——悬停完全交给样式层
// （s.Hover），构建与绘制都不再读任何「指针在上面吗」。
//
// 列表是虚拟化的（ui.List 只建可见行），所以只付一屏的钱。以前这里并排放着
// 两条：构建里读 Hovered 上底色（每帧重跑整个视图）与只在 Draw 里读。那笔
// 债已经随迁移清干净了——Hovered 不存在了，两条合成一条。

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 这两条量的是同一件事：指针扫过列表时，一帧要花多少。
//
//   - HoverInBuild：今天的写法，在构建里读 Hovered、按它上底色（会重跑整个视图）。
//   - HoverInDraw：docs/ui/performance.md 建议的写法，只在 Draw 里读。
//
// 列表是虚拟化的（ui.List 只建可见行），所以两者都只付一屏的钱；这两个数存在的
// 意义是：把「86 处在构建里读 Hovered」这条债的代价量出来，而不是靠感觉定性。
const benchRows = 10000

var benchNames = func() []string {
	out := make([]string, benchRows)
	for i := range out {
		out[i] = fmt.Sprintf("第 %d 行", i)
	}
	return out
}()

func BenchmarkHoverRows(b *testing.B) {
	view := func() {
		ui.List(benchNames, func(name string) string { return name }, textRow).
			Style(s.Grow(1))
	}
	tt := ui.NewTester(view, 800, 600)
	tt.Frame()
	b.ReportAllocs()
	for b.Loop() {
		tt.Frame()
	}
}

// textRow 是一行：常态透明，指针经过铺一层底，过渡交给 inkFade。
func textRow(name string, _ ui.ListRow) {
	ui.Row().Style(s.Height(28), s.Padding(4, 8), hoverFill(theme.FillTertiary)).Children(func() {
		ui.Text(name)
	})
}
