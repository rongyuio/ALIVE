package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A list as high as its rows in a ScrollView makes the rows MadeWhileShown
// marks only while they show, or are within a screen of it, and the
// others as it did; as the ScrollView scrolls, the rows coming into what
// it shows are made, and the rows that showed move with it.
func TestListMadeWhileShown(t *testing.T) {
	const n = 400
	made := map[int]int{}
	scroll := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(200), style.Width(style.Fill)).Children(func() {
			List(ints(n), self, func(i int, r ListRow) {
				made[i]++
				Box().Style(style.Height(30)).Label(fmt.Sprint("Row ", i))
			}).MadeWhileShown(func(i int) bool { return i%2 == 1 }).
				Style(style.Attr{})
		})
	}, 300, 200)
	tt.Frame()
	odd := func() int {
		c := 0
		for i := range made {
			if i%2 == 1 {
				if _, ok := tt.Find(fmt.Sprint("Row ", i)); ok {
					c++
				}
			}
		}
		return c
	}
	if got := odd(); got == 0 || got > 12 {
		t.Fatalf("%d odd rows are made, those within a screen of 200 DIPs are about 8", got)
	}
	// The rows are higher than their boxes, by the rows' padding.
	r0, _ := tt.Find("Row 0")
	r2, _ := tt.Find("Row 2")
	pitch := (r2.Y - r0.Y) / 2
	for range 20 {
		r5, _ := tt.Find("Row 0")
		y0 := Untrack(scroll.Y)
		tt.Scroll(Point{X: 150, Y: 100}, 0, 150)
		tt.Advance(time.Second)
		dy := Untrack(scroll.Y) - y0
		if r, ok := tt.Find("Row 0"); ok && r5.H > 0 && r.Y != r5.Y-dy {
			t.Fatalf("row 0 went from %v to %v, scrolled %v", r5.Y, r.Y, dy)
		}
		top := int(Untrack(scroll.Y)/pitch) | 1
		if _, ok := tt.Find(fmt.Sprint("Row ", top)); !ok {
			t.Fatalf("scrolled to %v, row %d that shows isn't made", Untrack(scroll.Y), top)
		}
		if got := odd(); got > 18 {
			t.Fatalf("scrolled to %v, %d odd rows are made", Untrack(scroll.Y), got)
		}
	}
}

// A page scrolls a list of 300 tiles, keyed by the last tile in each row.
// Resizing changes the pitch even when the number of columns stays the same.
func TestListMadeWhileShownResize(t *testing.T) {
	const view, gap = 800, 8
	cols := NewSignal(5)
	rows := func() []int {
		n := cols.Get()
		items := make([]int, 300/n)
		for i := range items {
			items[i] = (i + 1) * n
		}
		return items
	}
	scroll := NewScrollState()
	var l *ListElement[int, int]
	made := 0
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(view), style.Width(style.Fill)).Children(func() {
			l = List(rows, self, func(i int, r ListRow) {
				made++
				textRow(i, r)
			}).RowHeight(220).MadeWhileShown(func(int) bool { return true }).Style(style.Gap(gap))
		})
	}, 1280, view)
	defer tt.Close()

	checkMounted := func() {
		t.Helper()
		// The screen and one more either side, including partial rows.
		if n := len(l.v.rows); n == 0 || n > 3*view/200+2 {
			t.Fatalf("%d rows mounted at %v, want only the rows near the view", n, scroll.Y())
		}
	}
	for _, step := range []struct {
		width, height float32
		cols          int
	}{{1280, 220, 5}, {1180, 200, 5}, {1090, 248, 4}, {1180, 200, 5}, {1280, 220, 5}} {
		cols.Set(step.cols)
		l.RowHeight(step.height)
		tt.Resize(step.width, view)
		n := 300 / step.cols
		want := float32(n)*(step.height+gap) - gap - view
		if got := scroll.MaxY(); got != want {
			t.Fatalf("width %v: MaxY = %v, want %v", step.width, got, want)
		}
		for _, jump := range []bool{true, false} {
			scroll.ScrollTo(0, 0)
			tt.Frame()
			if jump {
				scroll.ScrollTo(0, scroll.MaxY())
				tt.Frame()
			} else {
				for range n {
					tt.Scroll(Point{150, 400}, 0, 600)
					checkMounted()
					if scroll.Y() == want {
						break
					}
				}
			}
			checkMounted()
			r, ok := rowBox(l, n-1)
			if scroll.Y() != want || !ok || r.Y != view-step.height || r.H != step.height || !tt.HasExactText("Row 300") {
				t.Fatalf("width %v, jump %v: scroll %v/%v, last row %v (mounted %v), want tile 300 at bottom", step.width, jump, scroll.Y(), want, r, ok)
			}
			// Scroll back up to the top row by increments.
			for range n {
				tt.Scroll(Point{150, 400}, 0, -600)
				checkMounted()
				if scroll.Y() == 0 {
					break
				}
			}
			checkMounted()
			r0, ok := rowBox(l, 0)
			firstLabel := fmt.Sprintf("Row %d", step.cols)
			if scroll.Y() != 0 || !ok || r0.Y != 0 || r0.H != step.height || !tt.HasExactText(firstLabel) {
				t.Fatalf("width %v, jump %v, back to top: scroll %v, first row %v (mounted %v), want %s at top", step.width, jump, scroll.Y(), r0, ok, firstLabel)
			}
		}
	}

	scroll.ScrollTo(0, 2400)
	tt.Frame()
	made = 0
	for i := range 5 {
		l.RowHeight(216 - 4*float32(i))
		tt.Resize(1260-20*float32(i), view)
		checkMounted()
		if scroll.Y() != 2400 {
			t.Fatalf("resize moved the page to %v, want 2400", scroll.Y())
		}
	}
	if made >= len(l.v.rows) {
		t.Fatalf("made %d rows over five small resizes, want fewer than a full window of %d", made, len(l.v.rows))
	}
	cols.Set(4)
	l.RowHeight(248)
	tt.Resize(1090, view)
	checkMounted()
	if scroll.Y() != 2400 {
		t.Fatalf("changing columns moved the page to %v, want 2400", scroll.Y())
	}
	if len(l.v.shownH) != 0 || l.v.shownCount != 0 {
		t.Fatalf("fixed RowHeight recorded %d entries in shownH (count %d), want 0", len(l.v.shownH), l.v.shownCount)
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestListMadeWhileShownFirstFrame(t *testing.T) {
	clicked := -1
	var l *ListElement[int, int]
	tt := NewTester(func() {
		ScrollView().Style(style.Height(300)).Children(func() {
			l = List(ints(7), self, func(i int, r ListRow) {
				r.Element().OnClick(func() { clicked = i })
				textRow(i, r)
			}).RowHeight(40).MadeWhileShown(func(int) bool { return true })
		})
	}, 300, 300)
	defer tt.Close()
	for i := range 7 {
		if r, ok := rowBox(l, i); !ok || r.Y != float32(i*40) || r.H != 40 {
			t.Fatalf("first frame: row %d at %v, mounted %v", i, r, ok)
		}
	}
	tt.ClickAt(Point{100, 260})
	if clicked != 6 {
		t.Fatalf("clicked row %d, want 6", clicked)
	}
}

func TestListMadeWhileShownSwitchRowHeight(t *testing.T) {
	const n, view = 100, 200
	scroll := NewScrollState()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(view)).Children(func() {
			l = List(ints(n), self, func(i int, r ListRow) {
				Box().Style(style.Height(40)).Label(fmt.Sprintf("Row %d", i))
			}).RowStyle(style.Padding(0)).RowHeight(80).MadeWhileShown(func(int) bool { return true })
		})
	}, 300, view)
	defer tt.Close()
	// Measure from the top with rows last made at the bottom off screen.
	scroll.ScrollTo(0, scroll.MaxY())
	tt.Frame()
	if len(l.v.shownH) != 0 || l.v.shownCount != 0 {
		t.Errorf("initial RowHeight(80): shownH len=%d count=%d, want 0", len(l.v.shownH), l.v.shownCount)
	}
	for _, h := range []float32{0, 64, 0} {
		scroll.ScrollTo(0, 0)
		tt.Frame()
		l.RowHeight(h)
		tt.Frame()
		pitch := h
		if h == 0 {
			pitch = 40
		}
		if got, want := scroll.MaxY(), n*pitch-view; got != want {
			t.Errorf("RowHeight(%v): MaxY = %v, want %v", h, got, want)
		}
		scroll.ScrollTo(0, scroll.MaxY())
		tt.Frame()
		if r, ok := rowBox(l, n-1); !ok || r.Y != view-pitch || r.H != pitch {
			t.Errorf("RowHeight(%v): last row %v, mounted %v, want height %v at bottom", h, r, ok, pitch)
		}
		if h > 0 {
			for k, cached := range l.v.shownH {
				if cached != 40 {
					t.Errorf("RowHeight(%v): shownH[%d] = %v, fixed height polluted measured cache", h, k, cached)
				}
			}
		} else {
			if l.v.shownCount == 0 || l.v.shownSum/float64(l.v.shownCount) != 40 {
				t.Errorf("RowHeight(0): shown average = %v (count %d), want 40", l.v.shownSum/float64(max(l.v.shownCount, 1)), l.v.shownCount)
			}
			// Jump to the middle, then scroll incrementally back to the top so
			// previously skipped rows return to the visible cover accurately.
			scroll.ScrollTo(0, 2000)
			tt.Frame()
			if r, ok := rowBox(l, 50); !ok || r.Y != 0 || r.H != 40 {
				t.Errorf("RowHeight(0) mid scroll: row 50 %v (mounted %v), want Y=0 H=40", r, ok)
			}
			for range 20 {
				tt.Scroll(Point{150, 100}, 0, -250)
				if scroll.Y() == 0 {
					break
				}
			}
			if r, ok := rowBox(l, 0); scroll.Y() != 0 || !ok || r.Y != 0 || r.H != 40 {
				t.Errorf("RowHeight(0) back to top: scroll=%v row 0 %v (mounted %v), want Y=0 H=40", scroll.Y(), r, ok)
			}
		}
	}
}

func TestListMadeWhileShownMixedAndFocused(t *testing.T) {
	const n, view, gap = 80, 200, 4
	vals := make([]*Signal[string], n)
	for i := range vals {
		vals[i] = NewSignal("")
	}
	scroll := NewScrollState()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(view), style.Width(style.Fill)).Children(func() {
			l = List(ints(n), self, func(i int, r ListRow) {
				TextInput(vals[i]).Label(fmt.Sprintf("Input %d", i))
			}).RowHeight(60).MadeWhileShown(func(i int) bool { return i%2 == 1 }).Style(style.Gap(gap))
		})
	}, 300, view)
	defer tt.Close()

	if err := tt.Focus("Input 1"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Input 1") {
		t.Fatal("Input 1 did not take focus")
	}

	for _, h := range []float32{60, 48, 72} {
		l.RowHeight(h)
		tt.Frame()
		want := float32(n)*(h+gap) - gap - view
		if got := scroll.MaxY(); got != want {
			t.Fatalf("RowHeight(%v): MaxY = %v, want %v", h, got, want)
		}
		scroll.ScrollTo(0, want)
		tt.Frame()
		if !tt.Focused("Input 1") {
			t.Fatalf("RowHeight(%v): focused MadeWhileShown row lost focus when scrolled off screen", h)
		}
		if r1, ok := rowBox(l, 1); !ok || r1.H != h {
			t.Fatalf("RowHeight(%v): focused row 1 box=%v mounted=%v, want mounted with H=%v", h, r1, ok, h)
		}
		if _, ok := rowBox(l, 3); ok {
			t.Fatalf("RowHeight(%v): unfocused off-screen MadeWhileShown row 3 stayed mounted", h)
		}
		if _, ok := rowBox(l, 2); !ok {
			t.Fatalf("RowHeight(%v): non-MadeWhileShown row 2 was unmounted", h)
		}
		if last, ok := rowBox(l, n-1); !ok || last.Y != view-h || last.H != h {
			t.Fatalf("RowHeight(%v): last row %d box=%v mounted=%v, want Y=%v H=%v", h, n-1, last, ok, view-h, h)
		}
	}
	tt.Type("ok")
	if got := vals[1].Peek(); got != "ok" {
		t.Fatalf("typing into off-screen focused row wrote %q, want %q", got, "ok")
	}
	scroll.ScrollTo(0, 0)
	tt.Frame()
	if r1, ok := rowBox(l, 1); !ok || r1.Y != 72+gap || r1.H != 72 || !tt.Focused("Input 1") {
		t.Fatalf("back to top: row 1 box=%v mounted=%v focused=%v, want Y=%v H=72 focused", r1, ok, tt.Focused("Input 1"), 72+gap)
	}
	if len(l.v.shownH) != 0 || l.v.shownCount != 0 {
		t.Fatalf("fixed mixed list polluted shownH: len=%d count=%d", len(l.v.shownH), l.v.shownCount)
	}
}

func TestListMadeWhileShownCollapseAnimation(t *testing.T) {
	const view = 240
	items := NewSignalFunc(ints(30), nil)
	shut := NewSignal(false)
	tr := &Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}
	scroll := NewScrollState()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(view), style.Width(style.Fill)).Children(func() {
			l = List(items, self, func(i int, r ListRow) {
				if i == 99 {
					r.Element().Style(style.Dynamic(func() style.Attr {
						return style.Of(Animate(tr), style.Enter(style.Collapse(true)), style.Collapse(shut.Get()))
					}))
				}
				textRow(i, r)
			}).RowStyle(style.Of(Animate(tr), style.Enter(style.Collapse(true)))).
				RowHeight(40).MadeWhileShown(func(int) bool { return true })
		})
	}, 300, view)
	defer tt.Close()

	// Enter collapse animation under fixed RowHeight + MadeWhileShown.
	next := append([]int{0, 99}, ints(30)[1:]...)
	items.Set(next)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("inserted row with Enter(Collapse) did not animate")
	}
	tt.Advance(84 * time.Millisecond)
	if r2, ok := rowBox(l, 2); !ok || r2.Y < 58 || r2.Y > 62 {
		t.Fatalf("halfway enter collapse: row 2 at %v (mounted %v), want Y near 60", r2, ok)
	}
	untilRest(t, tt)
	if r2, ok := rowBox(l, 2); !ok || r2.Y != 80 {
		t.Fatalf("after enter collapse: row 2 at %v (mounted %v), want Y=80", r2, ok)
	}

	// Collapse-out animation on row 1 (item 99) must still scale RowHeight by collapse factor.
	shut.Set(true)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("collapsing row did not animate")
	}
	tt.Advance(68 * time.Millisecond)
	if r2, ok := rowBox(l, 2); !ok || r2.Y < 58 || r2.Y > 62 {
		t.Fatalf("halfway collapse out: row 2 at %v (mounted %v), want Y near 60", r2, ok)
	}
	untilRest(t, tt)
	if r2, ok := rowBox(l, 2); !ok || r2.Y != 40 {
		t.Fatalf("after collapse out: row 2 at %v (mounted %v), want Y=40", r2, ok)
	}

	// Expand back, remove the inserted row, and verify fixed-height resize + scroll-to-bottom stays accurate.
	shut.Set(false)
	tt.Frame()
	untilRest(t, tt)
	if r2, ok := rowBox(l, 2); !ok || r2.Y != 80 {
		t.Fatalf("after re-expand: row 2 at %v (mounted %v), want Y=80", r2, ok)
	}
	items.Set(ints(30))
	tt.Frame()
	if r1, ok := rowBox(l, 1); !ok || r1.Y != 40 {
		t.Fatalf("after removing inserted row: row 1 at %v (mounted %v), want Y=40", r1, ok)
	}
	if len(l.v.shownH) != 0 || l.v.shownCount != 0 {
		t.Errorf("collapse animation under fixed RowHeight polluted shownH: len=%d count=%d", len(l.v.shownH), l.v.shownCount)
	}

	l.RowHeight(56)
	tt.Frame()
	if got, want := scroll.MaxY(), float32(30*56-view); got != want {
		t.Fatalf("after resize to 56: MaxY = %v, want %v", got, want)
	}
	scroll.ScrollTo(0, scroll.MaxY())
	tt.Frame()
	if last, ok := rowBox(l, 29); !ok || last.Y != view-56 || last.H != 56 {
		t.Fatalf("after resize to 56: last row %v (mounted %v), want Y=%v H=56", last, ok, view-56)
	}
}
