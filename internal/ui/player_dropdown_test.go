package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"alive/internal/live"
)

func newDropdownPlayerApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	a := newPlayingPlayerApp(t, true)
	a.focus.stream = live.Stream{
		Variants: []live.Variant{
			{ID: "q1", Label: "原画1080P60"},
			{ID: "q2", Label: "蓝光4M"},
			{ID: "q3", Label: "超清"},
		},
		Lines: []live.Line{
			{ID: "l1", Label: "线路7"},
			{ID: "l2", Label: "线路1"},
		},
	}
	tt := ui.NewTester(a.Shell, 1280, 800)
	for range 3 {
		tt.Frame()
	}
	return a, tt
}

func rectCenter(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }

// 清晰度菜单是 hover 触发的浮层：指针从触发条移进菜单时，菜单必须留在
// 原地，不能因为页面把指针「离开」当成离开窗口而被 hideChrome 收掉。
// 这是 0.x 每帧重建时不会有的问题：1.0 里页面和浮层是两个根，指针进浮层
// 时页面收到 OnHover(false)，是否该让位取决于 popoverOpen() 读到的开关。
func TestPlayerDropdownStaysOpenWhenPointerMovesIntoMenu(t *testing.T) {
	a, tt := newDropdownPlayerApp(t)
	btn, ok := tt.Find("清晰度")
	if !ok {
		t.Fatalf("控制条上没有清晰度下拉：%q", tt.Texts())
	}
	tt.MoveTo(rectCenter(btn))
	if !a.qualityFlag().Value() || !a.qualityFlag().Signal().Peek() {
		t.Fatalf("悬停打开：Value=%v sig=%v", a.qualityFlag().Value(), a.qualityFlag().Signal().Peek())
	}
	opt, ok := tt.Find("选项:蓝光4M")
	if !ok {
		t.Fatalf("菜单里没有蓝光4M：%q", tt.Texts())
	}
	tt.MoveTo(rectCenter(opt))
	if !a.qualityFlag().Value() {
		t.Fatalf("指针移进菜单后菜单被收掉：Value=%v sig=%v chromeHidden=%v",
			a.qualityFlag().Value(), a.qualityFlag().Signal().Peek(), a.chrome.Hidden)
	}
	if a.chrome.Hidden {
		t.Fatal("菜单开着时控制条被藏了")
	}
	tt.Advance(300 * time.Millisecond)
	if !a.qualityFlag().Value() {
		t.Fatal("指针停在菜单上 300ms 后菜单反而关了")
	}

	tt.ClickAt(rectCenter(opt))
	if a.qualityFlag().Value() || a.qualityFlag().Signal().Peek() {
		t.Fatalf("点选后菜单没收：Value=%v sig=%v", a.qualityFlag().Value(), a.qualityFlag().Signal().Peek())
	}
	if got := a.qualityFor(a.choiceKey()); got != "蓝光4M" {
		t.Fatalf("点选后房间清晰度是 %q，应为 蓝光4M", got)
	}
}

// 线路下拉是同一套 hoverClose：一样要能在指针进入菜单后停留、点选。
func TestLineDropdownStaysOpenWhenPointerMovesIntoMenu(t *testing.T) {
	a, tt := newDropdownPlayerApp(t)
	btn, ok := tt.Find("线路")
	if !ok {
		t.Fatalf("控制条上没有线路下拉：%q", tt.Texts())
	}
	tt.MoveTo(rectCenter(btn))
	opt, ok := tt.Find("选项:线路1")
	if !ok {
		t.Fatalf("菜单里没有线路1：%q", tt.Texts())
	}
	tt.MoveTo(rectCenter(opt))
	tt.Advance(300 * time.Millisecond)
	if !a.lineFlag().Value() {
		t.Fatalf("指针进入线路菜单后菜单被收掉：Value=%v", a.lineFlag().Value())
	}
	tt.ClickAt(rectCenter(opt))
	if a.lineFlag().Value() {
		t.Fatal("点选线路后菜单没收")
	}
}

// PopoverBase 点外面 / Esc 关浮层时直接写信号，不经过 openFlag.Set。
// openFlag.Value() 必须以信号为准，否则关掉后字段还停在开着：
// popoverOpen() 让页面永远不让位、Toggle 也会翻错。
func TestOpenFlagTracksPopoverDismiss(t *testing.T) {
	a, tt := newDropdownPlayerApp(t)
	if err := tt.Click("弹幕设置"); err != nil {
		t.Fatalf("点弹幕设置：%v", err)
	}
	if !a.danmuSettingsFlag().Value() {
		t.Fatal("点击弹幕设置后 Value 仍是 false")
	}
	tt.Key(0, ui.KeyEscape)
	if a.danmuSettingsFlag().Value() {
		t.Fatal("Esc 关掉弹幕设置后 Value 仍是 true")
	}
	if a.popoverOpen() {
		t.Fatal("关掉后 popoverOpen 仍为 true")
	}
	if err := tt.Click("弹幕设置"); err != nil {
		t.Fatalf("再次点弹幕设置：%v", err)
	}
	if !a.danmuSettingsFlag().Value() {
		t.Fatal("再次点击弹幕设置没有打开（Toggle 读到的是旧值）")
	}
}
