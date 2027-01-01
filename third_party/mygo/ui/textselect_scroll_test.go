package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func scrollRow(i int) string { return fmt.Sprintf("Row %02d", i) }

func scrollList(h float32) *ListElement[int, int] {
	items := make([]int, 30)
	for i := range items {
		items[i] = i
	}
	return List(items, self, func(i int, _ ListRow) { Text(scrollRow(i)) }).
		RowHeight(20).Style(style.Height(h), style.NoShrink(true))
}

func listAt(tt *Tester) float64 {
	off, _, _ := tt.e.x(tt.find("list")).scroll.virt.bar()
	return off
}

func scrollPast(t *testing.T, tt *Tester, s string, past Point, n int) Point {
	t.Helper()
	tt.PressButton(textAt(t, tt, s, 2), 0, 1)
	tt.MoveTo(past)
	for range n {
		tt.Advance(16 * time.Millisecond)
	}
	return past
}

func TestSelectableScrollsListInside(t *testing.T) {
	tt := NewTester(func() {
		Column().Selectable().Children(func() { scrollList(100) })
	}, 300, 200)
	r, ok := tt.Find(scrollRow(1))
	if !ok {
		t.Fatalf("no %q", scrollRow(1))
	}
	tt.PressButton(Point{X: r.X + 1, Y: r.Y + 10}, 0, 1)
	below := Point{X: 290, Y: 120}
	tt.MoveTo(below)
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.ReleaseButton(below, 0)
	if got := copied(tt); !strings.Contains(got, scrollRow(29)) {
		t.Errorf("copied %q, want it to %s", got, scrollRow(29))
	}
}

func TestSelectableScrollsListInsideUp(t *testing.T) {
	var list *ListElement[int, int]
	tt := NewTester(func() {
		Column().Selectable().Style(style.PaddingTop(50)).Children(func() {
			list = scrollList(100)
		})
	}, 300, 200)
	tt.Scroll(Point{X: 50, Y: 100}, 0, 10000)
	tt.Advance(time.Second)
	r, ok := tt.Find(scrollRow(28))
	start := Point{X: r.X + 1, Y: r.Y + 10}
	if !ok || !list.Bounds().Contains(start) {
		t.Fatalf("%s not in view: %v", scrollRow(28), r)
	}
	tt.PressButton(start, 0, 1)
	above := Point{X: 0, Y: 10}
	tt.MoveTo(above)
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	if off, _, _ := list.v.bar(); off != 0 {
		t.Fatalf("held above the list, it stopped at %v", off)
	}
	tt.ReleaseButton(above, 0)
	var want strings.Builder
	for i := range 28 {
		fmt.Fprintf(&want, "%s\n", scrollRow(i))
	}
	if got := copied(tt); got != want.String() {
		t.Errorf("copied %q, want %q", got, want.String())
	}
}

func TestSelectableScrollsScrollViewInside(t *testing.T) {
	scroll := NewScrollState()
	tt := NewTester(func() {
		Column().Selectable().Children(func() {
			ScrollView().TrackScroll(scroll).Style(style.Height(100)).Children(func() {
				for i := range 30 {
					Text(fmt.Sprintf("Line %02d", i))
				}
			})
		})
	}, 300, 200)
	past := scrollPast(t, tt, "Line 00", Point{X: 50, Y: 120}, 60)
	tt.ReleaseButton(past, 0)
	if scroll.Y() <= 0 {
		t.Fatalf("past the bottom, the scroll view stayed at %v", scroll.Y())
	}
	if got := copied(tt); !strings.Contains(got, "Line 29") {
		t.Errorf("copied %q, want it to Line 29", got)
	}
}

func TestSelectableListInsideScrollsThenPage(t *testing.T) {
	page := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Column().Selectable().Children(func() {
				Box().Style(style.Height(100))
				scrollList(100).Label("list")
				Text("After the list")
			})
		})
	}, 300, 200)
	past := Point{X: 50, Y: 190}
	tt.PressButton(textAt(t, tt, scrollRow(1), 2), 0, 1)
	tt.MoveTo(past)
	for range 12 {
		tt.Advance(16 * time.Millisecond)
	}
	if off := listAt(tt); off <= 0 {
		t.Fatalf("the list did not scroll: %v", off)
	}
	if page.Y() != 0 {
		t.Fatalf("the list not at its end, the page scrolled to %v", page.Y())
	}
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if off, content, view := tt.e.x(tt.find("list")).scroll.virt.bar(); off+view < content-0.5 {
		t.Fatalf("the list stopped at %v of %v", off, content-view)
	}
	if page.Y() <= 0 {
		t.Fatalf("the list at its end, the page did not scroll on")
	}
	tt.ReleaseButton(past, 0)
	if got := copied(tt); !strings.Contains(got, scrollRow(29)) || !strings.Contains(got, "After") {
		t.Errorf("copied %q, want it to %s and past the list", got, scrollRow(29))
	}
}

func TestSelectableTallListInsideScrollsPageFirst(t *testing.T) {
	page := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Column().Selectable().Children(func() {
				scrollList(400).Label("list")
				for i := range 10 {
					Text(fmt.Sprintf("After %02d", i))
				}
			})
		})
	}, 300, 200)
	past := scrollPast(t, tt, scrollRow(1), Point{X: 50, Y: 190}, 3)
	if page.Y() <= 0 {
		t.Fatalf("the page did not scroll: %v", page.Y())
	}
	if off := listAt(tt); off != 0 {
		t.Fatalf("the pointer not near the list's edge, it scrolled to %v", off)
	}
	for range 300 {
		tt.Advance(16 * time.Millisecond)
	}
	if off := listAt(tt); off <= 0 {
		t.Fatalf("the list's edge in view, it did not scroll: %v", off)
	}
	tt.ReleaseButton(past, 0)
	if got := copied(tt); !strings.Contains(got, "Row 15") {
		t.Errorf("copied %q, want it across the list's rows", got)
	}
}

func TestSelectableWideInsideScrollsAxesApart(t *testing.T) {
	page, side := NewScrollState(), NewScrollState()
	code := strings.Repeat("wide code ", 40)
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Column().Selectable().Children(func() {
				Text("Above the code")
				Box().TrackScroll(side).Style(style.Width(300), style.Height(60), style.Overflow(style.ScrollX)).Children(func() {
					Text(code).Style(style.NoShrink(true))
				})
				Box().Style(style.Height(300))
			})
		})
	}, 300, 200)
	scrollPast(t, tt, code, Point{X: 150, Y: 190}, 5)
	if page.Y() <= 0 {
		t.Fatalf("below the page, it did not scroll: %v", page.Y())
	}
	if side.X() != 0 {
		t.Fatalf("the middle of the code block, it scrolled sideways to %v", side.X())
	}
	pageBefore := page.Y()
	corner := Point{X: 290, Y: 190}
	tt.MoveTo(corner)
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	if side.X() <= 0 {
		t.Fatalf("past the bottom-right corner, the code block did not scroll sideways")
	}
	if page.Y() <= pageBefore {
		t.Fatalf("past the bottom-right corner, the page did not keep scrolling down: %v -> %v", pageBefore, page.Y())
	}
	tt.ReleaseButton(corner, 0)
	if got := copied(tt); !strings.Contains(got, "code") {
		t.Errorf("copied %q", got)
	}
}

func TestSelectableAboveListDoesNotScrollIt(t *testing.T) {
	page := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Column().Selectable().Children(func() {
				Text("Above the list")
				scrollList(100).Label("list")
				Box().Style(style.Height(300))
			})
		})
	}, 300, 200)
	past := scrollPast(t, tt, "Above the list", Point{X: 50, Y: 190}, 30)
	if off := listAt(tt); off != 0 {
		t.Fatalf("one end outside it, the list scrolled to %v", off)
	}
	if page.Y() <= 0 {
		t.Fatalf("the page around did not scroll: %v", page.Y())
	}
	tt.ReleaseButton(past, 0)
	if got := copied(tt); !strings.Contains(got, "the list") || !strings.Contains(got, "Row 0") {
		t.Errorf("copied %q, want it from the text above into the rows", got)
	}
}

func TestSelectableListStopsAtOwnEndNotPage(t *testing.T) {
	page := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(page).Children(func() {
			Box().Style(style.Height(100))
			scrollList(100).Selectable().Label("list")
			Box().Style(style.Height(300))
		})
	}, 300, 200)
	past := scrollPast(t, tt, scrollRow(1), Point{X: 50, Y: 190}, 100)
	if off, content, view := tt.e.x(tt.find("list")).scroll.virt.bar(); off+view < content-0.5 {
		t.Fatalf("the list stopped at %v of %v", off, content-view)
	}
	if page.Y() != 0 {
		t.Fatalf("the list at its end, the page scrolled to %v", page.Y())
	}
	tt.ReleaseButton(past, 0)
	if got := copied(tt); !strings.Contains(got, scrollRow(29)) {
		t.Errorf("copied %q, want it to %s", got, scrollRow(29))
	}
}

func TestSelectableVirtualListAxes(t *testing.T) {
	cases := []struct {
		name       string
		target     Point
		shift      bool
		scrollBoth bool
		wantX      bool
		wantY      bool
		stop       string
	}{
		{name: "right", target: Point{X: 297, Y: 50}, wantX: true},
		{name: "bottom", target: Point{X: 150, Y: 119}, wantY: true},
		{name: "shift bottom", target: Point{X: 150, Y: 119}, shift: true, wantY: true},
		{name: "bottom-right", target: Point{X: 297, Y: 119}, wantX: true, wantY: true, stop: "release"},
		{name: "shift bottom-right", target: Point{X: 297, Y: 119}, shift: true, wantX: true, wantY: true, stop: "cancel"},
		{name: "bottom-right ScrollBoth", target: Point{X: 297, Y: 119}, scrollBoth: true, wantX: true, wantY: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scroll := NewScrollState()
			var col Element
			var list *ListElement[int, int]
			tt := NewTester(func() {
				col = Column().Selectable().Children(func() {
					attrs := []style.Attr{style.Height(100), style.NoShrink(true)}
					if tc.scrollBoth {
						attrs = append(attrs, style.Overflow(style.ScrollBoth))
					}
					list = List(ints(36), self, func(i int, _ ListRow) {
						Text(scrollRow(i))
					}).RowHeight(20).RowWidth(1340).Style(attrs...)
					list.TrackScroll(scroll)
				})
			}, 300, 200)
			start := Point{X: 4, Y: 25}
			if row1, ok := tt.Find(scrollRow(1)); !ok || !row1.Contains(start) {
				t.Fatalf("start %v not inside %s (%v)", start, scrollRow(1), row1)
			}
			if list.ScrollX() != 0 || scroll.Y() != 0 || scroll.MaxY() <= 0 {
				t.Fatalf("unexpected initial scroll: x=%v y=%v maxY=%v", list.ScrollX(), scroll.Y(), scroll.MaxY())
			}
			if tc.shift {
				tt.HoldModifiers(Shift)
			}
			tt.PressButton(start, 0, 1)
			if !col.Selecting() {
				t.Fatal("expected Selecting() to be true after PressButton")
			}
			tt.MoveTo(tc.target)
			sx, sy := list.ScrollX(), scroll.Y()
			if sx < 0 || sy < 0 || (sx > 0) != tc.wantX || (sy > 0) != tc.wantY {
				t.Fatalf("after move to %v: scroll = (%v, %v), want moved=(%v, %v)", tc.target, sx, sy, tc.wantX, tc.wantY)
			}
			if tc.stop == "" {
				tt.ReleaseButton(tc.target, 0)
				return
			}
			tt.Advance(16 * time.Millisecond)
			sx2, sy2 := list.ScrollX(), scroll.Y()
			_, contentX, viewX := list.v.barX()
			if sx2 <= sx || sy2 <= sy || sx2 >= float32(contentX-viewX) || sy2 >= scroll.MaxY() {
				t.Fatalf("after extra frame: scroll = (%v, %v) -> (%v, %v), limits = (%v, %v)",
					sx, sy, sx2, sy2, contentX-viewX, scroll.MaxY())
			}
			if tc.stop == "release" {
				tt.ReleaseButton(tc.target, 0)
			} else {
				tt.CancelPress()
			}
			if col.Selecting() {
				t.Fatalf("expected Selecting() to be false after %s", tc.stop)
			}
			tt.Advance(160 * time.Millisecond)
			if list.ScrollX() != sx2 || scroll.Y() != sy2 {
				t.Fatalf("after %s and 160ms: scroll moved from (%v, %v) to (%v, %v)",
					tc.stop, sx2, sy2, list.ScrollX(), scroll.Y())
			}
		})
	}
}

func TestSelectableVirtualListOnScroll(t *testing.T) {
	cases := []struct {
		name       string
		hasHandler bool
		consume    bool
	}{
		{name: "no OnScroll"},
		{name: "OnScroll false", hasHandler: true, consume: false},
		{name: "OnScroll true", hasHandler: true, consume: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scroll := NewScrollState()
			var col Element
			var list *ListElement[int, int]
			var calls int
			tt := NewTester(func() {
				col = Column().Selectable().Children(func() {
					list = List(ints(30), self, func(i int, _ ListRow) {
						Text(fmt.Sprintf("Line %02d", i))
					}).RowHeight(20).Style(style.Height(100), style.NoShrink(true))
					list.TrackScroll(scroll)
					if tc.hasHandler {
						list.OnScroll(func(ScrollEvent) bool {
							calls++
							return tc.consume
						})
					}
				})
			}, 300, 200)
			start := Point{X: 1, Y: 30}
			if line1, ok := tt.Find("Line 01"); !ok || !line1.Contains(start) {
				t.Fatalf("start %v not inside Line 01 (%v)", start, line1)
			}
			if list.ScrollX() != 0 || scroll.Y() != 0 || scroll.MaxY() <= 0 {
				t.Fatalf("unexpected initial scroll: x=%v y=%v maxY=%v", list.ScrollX(), scroll.Y(), scroll.MaxY())
			}
			tt.PressButton(start, 0, 1)
			if !col.Selecting() {
				t.Fatal("expected Selecting() to be true after PressButton")
			}
			target := Point{X: 150, Y: 120}
			tt.MoveTo(target)
			y1 := scroll.Y()
			tt.Advance(160 * time.Millisecond)
			y2 := scroll.Y()
			if y1 <= 0 || y2 <= y1 || list.ScrollX() != 0 || calls != 0 {
				t.Fatalf("drag scroll: y1=%v y2=%v x=%v calls=%d, want y2>y1>0 x=0 calls=0",
					y1, y2, list.ScrollX(), calls)
			}
			tt.ReleaseButton(target, 0)
			if col.Selecting() {
				t.Fatal("expected Selecting() to be false after release")
			}
			tt.Advance(160 * time.Millisecond)
			if scroll.Y() != y2 || list.ScrollX() != 0 || calls != 0 {
				t.Fatalf("after release and 160ms: y=%v (want %v) x=%v calls=%d",
					scroll.Y(), y2, list.ScrollX(), calls)
			}
			if tc.hasHandler {
				tt.Scroll(start, 0, 20)
				if calls != 1 {
					t.Fatalf("after wheel scroll: calls=%d, want 1", calls)
				}
			}
		})
	}
}
