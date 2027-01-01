package ui

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestFastLayoutRefreshesSlicesAfterGrowNodes verifies that the fast flex
// layout paths (fastWrapRow, fastCol, fastRow, streamColumn) refresh their
// cached engine.nodes, styles, meta, and ext slice headers whenever arranging
// or measuring a child mounts virtual rows and grows the node table. Without
// refreshing, subsequent inline leaf siblings write their bounds and laid flag
// into the discarded backing slice and vanish at 0×0.
func TestFastLayoutRefreshesSlicesAfterGrowNodes(t *testing.T) {
	items := make([]int, 60)
	for i := range items {
		items[i] = i
	}
	red := style.RGB(220, 40, 40)
	wantRed := color.RGBA{R: 220, G: 40, B: 40, A: 255}
	checkRed := func(t *testing.T, tt *Tester, x, y int) {
		t.Helper()
		got := tt.Image().RGBAAt(x, y)
		if got.R < 200 || got.G > 60 || got.B > 60 {
			t.Errorf("pixel (%d,%d) = %+v, want ~%+v", x, y, got, wantRed)
		}
	}

	// Build a virtual List whose first layout mounts >25 rows × 3 nodes each,
	// forcing engine.growNodes() past its initial capacity of 64.
	heavyList := func(w, h float32) {
		List(items, func(i int) int { return i }, func(i int, _ ListRow) {
			Box().Style(style.Height(10)).Children(func() {
				Row().Children(func() {
					Box().Style(style.Width(4), style.Height(4))
					Textf("r%d", i)
				})
			})
		}).Style(style.Width(w), style.Height(h))
	}

	t.Run("fastWrapRow", func(t *testing.T) {
		var tileB, tileC Element
		tt := NewTester(func() {
			Row().Style(style.Width(400), style.Height(400), style.Align(style.Start), style.Wrap(true)).Children(func() {
				Box().Style(style.Width(180), style.Height(250)).Children(func() {
					heavyList(180, 250)
				})
				tileB = Box().Style(style.Width(180), style.Height(250), style.Background(red))
				tileC = Box().Style(style.Width(180), style.Height(80), style.Background(red))
			})
		}, 400, 400)
		defer tt.Close()

		if got, want := tileB.Bounds(), (Rect{X: 180, Y: 0, W: 180, H: 250}); got != want {
			t.Errorf("tileB.Bounds() = %+v, want %+v", got, want)
		}
		if !tt.e.nodes[tileB.id].laid {
			t.Error("tileB node was not marked laid in live e.nodes")
		}
		if got, want := tileC.Bounds(), (Rect{X: 0, Y: 250, W: 180, H: 80}); got != want {
			t.Errorf("tileC.Bounds() = %+v, want %+v", got, want)
		}
		if !tt.e.nodes[tileC.id].laid {
			t.Error("tileC node was not marked laid in live e.nodes")
		}
		checkRed(t, tt, 250, 120)
		checkRed(t, tt, 90, 290)
	})

	t.Run("fastCol", func(t *testing.T) {
		var banner, footer Element
		tt := NewTester(func() {
			Column().Style(style.Width(400), style.Height(400)).Children(func() {
				banner = Box().Style(style.Height(40), style.Background(red))
				// Baseline-aligned Row with auto height forces naturalHeightConst ->
				// flex(..., commit=false) -> arrange on its children during fastCol's
				// measurement loop, mounting List rows and growing e.nodes before
				// fastCol's placement loop writes banner.
				Row().Style(style.Align(style.Baseline)).Children(func() {
					Text("Label")
					heavyList(200, 260)
				})
				footer = Box().Style(style.Height(30), style.Background(red))
			})
		}, 400, 400)
		defer tt.Close()
		tt.Frame()

		if got, want := banner.Bounds(), (Rect{X: 0, Y: 0, W: 400, H: 40}); got != want {
			t.Errorf("banner.Bounds() = %+v, want %+v", got, want)
		}
		if !tt.e.nodes[banner.id].laid {
			t.Error("banner node was not marked laid in live e.nodes")
		}
		if got := footer.Bounds(); got.X != 0 || got.Y < 300 || got.W != 400 || got.H != 30 {
			t.Errorf("footer.Bounds() = %+v, want X=0 Y>=300 W=400 H=30", got)
		}
		if !tt.e.nodes[footer.id].laid {
			t.Error("footer node was not marked laid in live e.nodes")
		}
		checkRed(t, tt, 100, 20)
		checkRed(t, tt, 100, int(footer.Bounds().Y+15))
	})

	t.Run("fastRow", func(t *testing.T) {
		var leftBadge, rightBadge Element
		tt := NewTester(func() {
			Row().Style(style.Width(400), style.Height(300)).Children(func() {
				leftBadge = Box().Style(style.Width(50), style.Height(300), style.Background(red))
				// Grid with auto width and baseline-aligned row triggers contentWidths ->
				// layoutGrid(..., false) -> GridBaseline -> arrange during fastRow's first
				// loop, while fixed heights keep needCrossMeasure == false so fastRow
				// enters its placement loop without refreshing nodes.
				Box().Style(
					style.Height(300),
					style.Columns(style.Repeat(2, style.FitContent())),
					style.Align(style.Baseline),
				).Children(func() {
					Text("Header")
					heavyList(200, 260)
				})
				rightBadge = Box().Style(style.Width(50), style.Height(300), style.Background(red))
			})
		}, 400, 300)
		defer tt.Close()
		tt.Frame()

		if got, want := leftBadge.Bounds(), (Rect{X: 0, Y: 0, W: 50, H: 300}); got != want {
			t.Errorf("leftBadge.Bounds() = %+v, want %+v", got, want)
		}
		if !tt.e.nodes[leftBadge.id].laid {
			t.Error("leftBadge node was not marked laid in live e.nodes")
		}
		if got := rightBadge.Bounds(); got.W != 50 || got.H != 300 || got.X < 250 {
			t.Errorf("rightBadge.Bounds() = %+v, want W=50 H=300 X>=250", got)
		}
		if !tt.e.nodes[rightBadge.id].laid {
			t.Error("rightBadge node was not marked laid in live e.nodes")
		}
		checkRed(t, tt, 25, 150)
	})

	t.Run("streamColumn", func(t *testing.T) {
		var after Element
		tt := NewTester(func() {
			ScrollView().Style(style.Width(400), style.Height(400)).Children(func() {
				Row().Style(style.Align(style.Baseline)).Children(func() {
					Text("Label")
					heavyList(200, 260)
				})
				after = Box().Style(style.Height(50), style.Background(red))
			})
		}, 400, 400)
		defer tt.Close()

		if got := after.Bounds(); got.X != 0 || got.Y < 260 || got.W != 400 || got.H != 50 {
			t.Errorf("after.Bounds() = %+v, want X=0 Y>=260 W=400 H=50", got)
		}
		if !tt.e.nodes[after.id].laid {
			t.Error("after node was not marked laid in live e.nodes")
		}
		checkRed(t, tt, 100, int(after.Bounds().Y+25))
	})
}
