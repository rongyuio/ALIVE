package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Tab and Shift+Tab through rows of a List as high as its rows inside a
// ScrollView keep the focused row in view.
func TestListInScrollViewTabReveals(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Style(style.Width(400), style.Height(400)).Children(func() {
			List(ints(30), self, func(i int, _ ListRow) {
				Button(fmt.Sprintf("Row %d", i)).Style(style.Height(40))
			}).RowHeight(40)
		})
	}, 400, 400)
	defer tt.Close()

	for range 15 {
		tt.Key(0, KeyTab)
	}
	r, ok := tt.Find("Row 14")
	if !ok || r.Y < 0 || r.Y+r.H > 400 {
		t.Fatalf("after 15 Tabs, Row 14 is at %+v (ok=%v), want inside [0, 400]", r, ok)
	}

	for range 14 {
		tt.Key(Shift, KeyTab)
	}
	r, ok = tt.Find("Row 0")
	if !ok || r.Y < 0 || r.Y+r.H > 400 {
		t.Fatalf("after Shift+Tab back to Row 0, Row 0 is at %+v (ok=%v), want inside [0, 400]", r, ok)
	}
}

// A bounded List that scrolls its own rows, placed below other content
// inside a ScrollView, scrolls both itself and the outer ScrollView to
// keep the focused row in view.
func TestScrollableListInScrollViewTabReveals(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Style(style.Width(400), style.Height(400)).Children(func() {
			Box().Style(style.Height(300), style.NoShrink(true))
			List(ints(15), self, func(i int, _ ListRow) {
				Button(fmt.Sprintf("Row %d", i)).Style(style.Height(40))
			}).RowHeight(40).Style(style.Height(200), style.NoShrink(true))
			Box().Style(style.Height(300), style.NoShrink(true))
		})
	}, 400, 400)
	defer tt.Close()

	for i := range 15 {
		tt.Key(0, KeyTab)
		name := fmt.Sprintf("Row %d", i)
		r, ok := tt.Find(name)
		if !ok || r.Y < 0 || r.Y+r.H > 400 {
			t.Fatalf("after Tab to %s, row is at %+v (ok=%v), want inside [0, 400]", name, r, ok)
		}
	}
}

// Assistive technology's AccessScrollIntoView scrolls the outer
// ScrollView as well as the List itself, whether the List scrolls its
// own rows or is as high as all of them.
func TestListInScrollViewAccessScrollIntoView(t *testing.T) {
	for _, tc := range []struct {
		name      string
		headerH   float32
		listH     float32 // 0 means hug rows
		targetRow string
	}{
		{name: "full-height list", headerH: 0, listH: 0, targetRow: "Row 14"},
		{name: "bounded list below header", headerH: 300, listH: 200, targetRow: "Row 6"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := NewTester(func() {
				ScrollView().Style(style.Width(400), style.Height(400)).Children(func() {
					if tc.headerH > 0 {
						Box().Style(style.Height(tc.headerH), style.NoShrink(true))
					}
					l := List(ints(20), self, func(i int, _ ListRow) {
						Button(fmt.Sprintf("Row %d", i)).Style(style.Height(40))
					}).RowHeight(40)
					if tc.listH > 0 {
						l.Style(style.Height(tc.listH), style.NoShrink(true))
					}
				})
			}, 400, 400)
			defer tt.Close()

			tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
			tree := tt.h.access
			btn := accessHaving(t, tree, RoleButton, tc.targetRow)
			if btn.Bounds.Y+btn.Bounds.H <= 400 {
				t.Fatalf("%s already in view before AccessScrollIntoView: %+v", tc.targetRow, btn.Bounds)
			}

			tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: btn.ID, Action: platform.AccessScrollIntoView})
			tree = tt.h.access
			got, ok := accessByID(tree, btn.ID)
			if !ok || got.Bounds.Y < 0 || got.Bounds.Y+got.Bounds.H > 400.01 {
				t.Fatalf("after AccessScrollIntoView on %s: %+v (ok=%v), want inside [0, 400]", tc.targetRow, got.Bounds, ok)
			}
		})
	}
}

// A far reveal to the end of a bounded List inside a ScrollView accounts
// for the List's own scroll so the outer ScrollView does not overscroll
// past the List into content below it.
func TestScrollableListFarRevealInScrollViewDoesNotOverscroll(t *testing.T) {
	outer := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(outer).Style(style.Width(400), style.Height(400)).Children(func() {
			Box().Style(style.Height(300), style.NoShrink(true))
			List(ints(30), self, func(i int, _ ListRow) {
				Button(fmt.Sprintf("Row %d", i)).Style(style.Height(40))
			}).RowHeight(40).Keep(func() []int { return []int{29} }).
				Style(style.Height(100), style.NoShrink(true))
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 400, 400)
	defer tt.Close()

	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	btn := accessHaving(t, tt.h.access, RoleButton, "Row 29")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: btn.ID, Action: platform.AccessScrollIntoView})

	r, ok := tt.Find("Row 29")
	if !ok || r.Y < 0 || r.Y+r.H > 400.01 {
		t.Fatalf("Row 29 at %+v (ok=%v), want inside [0, 400]", r, ok)
	}
	// The List spans y=300..400 in the outer ScrollView, so the outer
	// ScrollView did not need to scroll at all (or at most by a tiny
	// rounding epsilon) once the List itself scrolled to Row 29.
	if outer.Y() > 1 {
		t.Fatalf("outer ScrollView overscrolled to %v, want <= 1", outer.Y())
	}
}

// A List that scrolls sideways (RowWidth) inside a horizontal ScrollView
// adjusts the target rectangle by its own sideways scroll so both Tab
// reveal and ScrollIntoView leave the button in view without
// overscrolling the outer ScrollView.
func TestSidewaysListInHorizontalScrollViewReveals(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		for _, via := range []string{"tab", "scrollIntoView"} {
			dir := "ltr"
			if rtl {
				dir = "rtl"
			}
			t.Run(dir+"/"+via, func(t *testing.T) {
				outer := NewScrollState()
				var target Element
				tt := NewTester(func() {
					ScrollView().TrackScroll(outer).
						Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(400), style.Height(200)).Children(func() {
						Box().Style(style.Width(200), style.Height(100), style.NoShrink(true))
						List(ints(3), self, func(i int, _ ListRow) {
							Box().Style(style.Width(500), style.NoShrink(true))
							b := Button(fmt.Sprintf("Open %d", i)).Style(style.Width(80), style.NoShrink(true))
							if i == 0 {
								target = b
							}
						}).RowStyle(style.Direction(style.Horizontal)).
							RowHeight(30).RowWidth(700).
							Style(style.Width(300), style.Height(100), style.NoShrink(true))
						Box().Style(style.Width(600), style.Height(100), style.NoShrink(true))
					})
				}, 400, 200)
				defer tt.Close()
				if rtl {
					tt.SetDirection(RightToLeft)
				}

				if via == "tab" {
					tt.Key(0, KeyTab)
				} else {
					target.ScrollIntoView(ScrollIntoViewOptions{})
					tt.Frame()
				}
				r, ok := tt.Find("Open 0")
				if !ok || r.X < -0.5 || r.X+r.W > 400.5 {
					t.Fatalf("%s: Open 0 at %+v (ok=%v), outer.X=%v", via, r, ok, outer.X())
				}
				// List extends 100 DIPs past the outer ScrollView's edge, so
				// outer ScrollView only needs ~100 DIPs (+ focus ring), not 300+.
				if outer.X() > 120 {
					t.Fatalf("%s: outer ScrollView overscrolled to %v", via, outer.X())
				}
			})
		}
	}
}
