package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// The rows of a List and the cells of a GridView are as far apart as Gap,
// GapX and GapY say, from the start and as they change, the grid with as
// many columns as then fit.
func TestListAndGridGaps(t *testing.T) {
	items := []int{0, 1, 2, 3, 4, 5, 6, 7}
	look := NewSignal(style.Gap(8))
	tt := NewTester(func() {
		Row().Style(style.Height(style.Fill)).Children(func() {
			follow := style.Dynamic(func() style.Attr { return look.Get() })
			List(items, self, func(i int, r ListRow) {
				Box().Label(fmt.Sprint("row ", i)).Style(style.Height(20), style.Width(style.Fill))
			}).Style(style.Width(100), style.Height(300), style.Padding(0), follow).RowStyle(style.Padding(0))
			GridView(items, self, func(i int, r ListRow) {
				Box().Label(fmt.Sprint("cell ", i)).Style(style.Height(style.Fill), style.Width(style.Fill))
			}).CellSize(60, 40).Style(style.Width(250), style.Height(300), style.Padding(0), follow)
		})
	}, 400, 300)
	for _, c := range []struct {
		name string
		look style.Attr
		x, y float32
		cols int
	}{
		{"Gap 8", style.Gap(8), 8, 8, 3},
		{"Gap 20", style.Gap(20), 20, 20, 3},
		{"GapX and GapY", style.Of(style.GapX(4), style.GapY(30)), 4, 30, 3},
		{"GapX over Gap", style.Of(style.Gap(10), style.GapX(0)), 0, 10, 4},
		{"GapY over Gap", style.Of(style.Gap(10), style.GapY(0)), 10, 0, 3},
		{"a gap that takes a column", style.Of(style.Gap(8), style.GapX(80)), 80, 8, 2},
		{"Gap 8 again", style.Gap(8), 8, 8, 3},
	} {
		look.Set(c.look)
		tt.Frame()
		if got := box(t, tt, "row 1").Y - box(t, tt, "row 0").Y - 20; got != c.y {
			t.Errorf("%s: the list's rows are %v apart, not %v", c.name, got, c.y)
		}
		// The cells pad their content by 6.
		a, b, below := box(t, tt, "cell 0"), box(t, tt, "cell 1"), box(t, tt, fmt.Sprint("cell ", c.cols))
		if got := b.X - a.X - a.W - 12; absf(got-c.x) > 0.01 {
			t.Errorf("%s: the grid's cells are %v apart, not %v", c.name, got, c.x)
		}
		if got := below.Y - a.Y - 40; got != c.y || below.X != a.X {
			t.Errorf("%s: cell %d at %v is not below cell 0 at %v, %v between", c.name, c.cols, below, a, c.y)
		}
	}
}

// The cells of a GridView stay the grid's gap apart as the theme's Spacing
// changes: the app's Gap as it is, the grid's own with the Spacing.
func TestGridGapAsSpacingChanges(t *testing.T) {
	spacing := NewSignal[float32](4)
	tt := NewTester(func() {
		c := Current()
		Effect(func() {
			th := *LightTheme()
			th.Spacing = spacing.Get()
			c.SetTheme(&th)
		})
		grid := func(name string, look ...style.Attr) {
			GridView([]int{0, 1}, self, func(i int, r ListRow) {
				Box().Label(fmt.Sprint(name, i)).Style(style.Height(style.Fill), style.Width(style.Fill))
			}).CellSize(60, 40).Style(style.Height(100)).Style(look...)
		}
		Column().Style(style.Width(style.Fill)).Children(func() {
			grid("app's ", style.Gap(20))
			grid("own ")
		})
	}, 180, 200)
	for _, s := range []float32{4, 6, 3, 4} {
		spacing.Set(s)
		tt.Frame()
		for name, want := range map[string]float32{"app's ": 20, "own ": 2 * s} {
			a, b := box(t, tt, name+"0"), box(t, tt, name+"1")
			// The cells pad their content by 1.5 units.
			if got := b.X - a.X - a.W - 3*s; absf(got-want) > 0.01 {
				t.Errorf("Spacing %v: the cells of the grid with the %sgap are %v apart, not %v", s, name, got, want)
			}
		}
	}
}

// Cells in a partially filled last row have the same width and column
// alignment as cells in full rows, across column counts, custom cell
// padding or borders, theme Spacing changes, resizes and RTL.
func TestGridViewPartialRowCellWidth(t *testing.T) {
	t.Run("default two columns", func(t *testing.T) {
		items := []int{0, 1, 2, 3, 4}
		tt := NewTester(func() {
			GridView(items, self, func(i int, r ListRow) {
				Box().Label(fmt.Sprint("cell ", i)).Style(style.Height(style.Fill), style.Width(style.Fill))
			}).CellSize(560, 320).Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(8), style.Padding(16))
		}, 1200, 760)
		tt.Frame()
		first := box(t, tt, "cell 0")
		if absf(first.W-568) > 0.01 {
			t.Fatalf("cell 0 width = %v, want 568", first.W)
		}
		for i := range items {
			b := box(t, tt, fmt.Sprint("cell ", i))
			if absf(b.W-first.W) > 0.01 {
				t.Errorf("cell %d width = %v, want %v", i, b.W, first.W)
			}
		}
		last := box(t, tt, "cell 4")
		if absf(last.X-first.X) > 0.01 {
			t.Errorf("cell 4 X = %v, want %v", last.X, first.X)
		}
		// Right to left, the lone cell in the last row aligns under column 0 on the right.
		tt.SetDirection(RightToLeft)
		firstRTL := box(t, tt, "cell 0")
		lastRTL := box(t, tt, "cell 4")
		if absf(lastRTL.W-firstRTL.W) > 0.01 || absf(lastRTL.X-firstRTL.X) > 0.01 {
			t.Errorf("RTL: cell 4 = %v, cell 0 = %v", lastRTL, firstRTL)
		}
	})

	t.Run("four columns, resize, spacing, and custom cell padding", func(t *testing.T) {
		spacing := NewSignal[float32](4)
		cellPad := NewSignal[float32](-1) // <0 leaves gridCellStyle's own padding
		tt := NewTester(func() {
			c := Current()
			Effect(func() {
				th := *LightTheme()
				th.Spacing = spacing.Get()
				c.SetTheme(&th)
			})
			GridView(ints(5), self, func(i int, r ListRow) {
				r.Element().Style(style.Dynamic(func() style.Attr {
					if p := cellPad.Get(); p >= 0 {
						return style.Padding(p)
					}
					return style.Attr{}
				}))
				if i == 0 {
					r.Element().Style(style.BorderWidth(2), style.BorderColor(style.RGB(0, 0, 0)))
				}
				Box().Label(fmt.Sprint("cell ", i)).Style(style.Height(style.Fill), style.Width(style.Fill))
			}).CellSize(100, 60).Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(8), style.Padding(0))
		}, 448, 300)

		check := func(name string, cols int) {
			t.Helper()
			tt.Frame()
			// Outer cell widths are identical for every item in full and partial rows;
			// compare cells 1..4 (which share the same padding and border).
			ref := box(t, tt, "cell 1")
			for i := 2; i < 5; i++ {
				b := box(t, tt, fmt.Sprint("cell ", i))
				if absf(b.W-ref.W) > 0.01 {
					t.Errorf("%s: cell %d width = %v, want %v (cols=%d)", name, i, b.W, ref.W, cols)
				}
			}
			// Cell 0 has a 2 DIP border on each side, so its inner box is 4 DIP narrower
			// without shifting any sibling's width.
			c0 := box(t, tt, "cell 0")
			if absf((c0.W+4)-ref.W) > 0.01 {
				t.Errorf("%s: bordered cell 0 inner width = %v, want %v", name, c0.W, ref.W-4)
			}
		}

		check("4 cols default", 4)
		spacing.Set(8)
		check("4 cols spacing 8", 4)
		cellPad.Set(0)
		check("4 cols custom padding 0", 4)
		cellPad.Set(14)
		check("4 cols custom padding 14", 4)
		tt.Resize(332, 300) // 3 columns: rows 3 + 2
		check("3 cols after resize", 3)
		tt.Resize(224, 300) // 2 columns: rows 2 + 2 + 1
		check("2 cols after resize", 2)
	})
}
