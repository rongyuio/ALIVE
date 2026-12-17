package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 关注页搜索框的焦点在输入框上，不在外面那层 Row 上。之前 OnFocus 挂在
// Row 上从没来过，点进去只有描边、宽度不动。钉住点进去展开、Esc 收起。
func TestFollowsSearchOpensOnInputFocusAndClosesOnEscape(t *testing.T) {
	a := newApp()
	a.LiveMode = false
	a.setStreamers([]Streamer{{Platform: "douyu", RoomID: "1", Name: "甲", Category: "网游"}})
	a.pushPage(routeFollows)
	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()
	tt.Frame()
	rest, _ := tt.Find("搜索已关注的主播")
	if rest.W <= 0 {
		t.Fatal("follows search input not found")
	}
	if err := tt.Click("搜索已关注的主播"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(20 * time.Millisecond)
	mid, _ := tt.Find("搜索已关注的主播")
	if !a.ensureFollowsSearchOpen().Peek() {
		t.Fatal("clicking the input did not open the search")
	}
	if mid.W <= rest.W || mid.W >= rest.W+catSearchWide-catSearchW-1 {
		t.Fatalf("input width %v after one frame, want between %v and %v (no snap, no freeze)",
			mid.W, rest.W, rest.W+catSearchWide-catSearchW)
	}
	for range 4 {
		tt.Advance(80 * time.Millisecond)
	}
	opened, _ := tt.Find("搜索已关注的主播")
	if opened.W < rest.W+catSearchWide-catSearchW-1 {
		t.Fatalf("input width %v after opening, want about %v", opened.W, rest.W+catSearchWide-catSearchW)
	}
	tt.Key(0, ui.KeyEscape)
	for range 4 {
		tt.Advance(80 * time.Millisecond)
	}
	if a.ensureFollowsSearchOpen().Peek() {
		t.Fatal("Esc did not close the search")
	}
	if closed, _ := tt.Find("搜索已关注的主播"); closed.W > rest.W+0.5 {
		t.Fatalf("input width %v after Esc, want %v", closed.W, rest.W)
	}
}
