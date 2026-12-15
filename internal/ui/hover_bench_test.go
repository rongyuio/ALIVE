package ui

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

func BenchmarkHoverInBuild(b *testing.B) {
	view := func() {
		ui.List(nil, len(benchNames), func(i int) {
			row := ui.Row().Style(s.Height(28), s.Padding(4, 8))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if row.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Style(s.Background(theme.FillTertiary))
			} else {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Style(s.Background(s.Transparent))
			}
			ui.Text(benchNames[i])
		}).Style(s.Grow(1))
	}
	tt := ui.NewTester(view, 800, 600)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

func BenchmarkHoverInDraw(b *testing.B) {
	view := func() {
		ui.List(nil, len(benchNames), func(i int) {
			row := ui.Row().Style(s.Height(28), s.Padding(4, 8))
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if row.Hovered() {
					p.Fill(r, theme.FillTertiary, 0)
				}
			})
			ui.Text(benchNames[i])
		}).Style(s.Grow(1))
	}
	tt := ui.NewTester(view, 800, 600)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}
