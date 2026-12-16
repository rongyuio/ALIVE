package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// colorNow 读一枚颜色值现在的颜色：常量直接取，函数调一次，信号／memo 读 Get。
//
// 主题色令牌（theme.BgPrimary 这些）是读当前配色的函数，所以在样式绑定
// （s.Background(func() …)、s.Dynamic 的函数）里调它，元素就跟着 shown
// 信号走：换配色时同一帧换色，不必重建视图（1.0 的树重建会丢滚动与焦点）。
func colorNow[V s.ColorValue](v V) s.Color {
	switch x := any(v).(type) {
	case s.Color:
		return x
	case func() s.Color:
		return x()
	case *ui.Signal[s.Color]:
		return x.Get()
	case *ui.Memo[s.Color]:
		return x.Get()
	}
	return s.Color{}
}

// colorConst 报告 v 是不是常量颜色：是的话不需要挂绑定。
func colorConst(v any) bool {
	_, ok := v.(s.Color)
	return ok
}
