package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 快捷键说明是模态的，窗口级的 shellKeys 在它开着时收不到任何键
// （third_party/mygo/ui/context.go：Context.Shortcut 在模态子树之外恒返回
// false）。所以唤起它的那个 ? 必须在浮层自己身上再绑一次，否则面板只能点
// 遮罩关掉。
func TestShortcutPanelTogglesClosedWithQuestionMark(t *testing.T) {
	a := newPlayingPlayerApp(t, true)
	tt := ui.NewTesterWith(a.Shell, 1280, 800,
		ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})

	tt.Key(ui.Shift, ui.KeySlash)
	tt.Frame()
	if !a.shortcutsFlag().Value() {
		t.Fatal("? 没有打开快捷键说明")
	}
	if !tt.HasText("快捷键") {
		t.Fatal("面板开着，屏幕上却没有它")
	}

	// 再按一次同一个键：面板关掉。
	tt.Key(ui.Shift, ui.KeySlash)
	tt.Frame()
	if a.shortcutsFlag().Value() {
		t.Fatal("再按一次 ? 没有关掉面板")
	}
	if tt.HasText("快捷键") {
		t.Fatal("面板关了，屏幕上还留着它")
	}
}
