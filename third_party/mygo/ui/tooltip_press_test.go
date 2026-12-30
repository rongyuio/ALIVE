package ui

import (
	"strconv"
	"testing"
	"time"

	st "github.com/egoist/mygo/style"
)

// A right click that opens a menu and rebuilds what is under the pointer shows no tip, while
// its menu is open or after, until the pointer moves.
func TestTooltipStaysAwayAfterAPressRebuilds(t *testing.T) {
	built := 0
	tt := NewTester(func() {
		Column().Style(st.Padding(40)).Children(func() {
			DynamicOn(func() int { return built }, func(int) {
				Button("row").Tooltip("TIP").PopoverMenu(func(m *Menu) { built = 1; m.Item("Act") })
			})
		})
	}, 800, 600)
	if err := tt.Hover("row"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("TIP") {
		t.Fatal("no tip on hover")
	}
	if err := tt.RightClick("row"); err != nil {
		t.Fatal(err)
	}
	check := func(at string) {
		t.Helper()
		for range 5 {
			tt.Advance(300 * time.Millisecond)
			if tt.HasText("TIP") {
				t.Fatalf("tip shown %s", at)
			}
		}
	}
	check("with the menu open")
	tt.Key(0, KeyEscape)
	check("after the menu closed, the pointer unmoved")
	at, _ := tt.Find("row")
	tt.MoveTo(Point{X: at.X + 2, Y: at.Y + 2})
	tt.Advance(time.Second)
	if !tt.HasText("TIP") {
		t.Fatal("no tip once the pointer moved")
	}
}

// A right click that actually rebuilds the tipped row under a menu owner keeps
// the row's tip away while the menu is open (even with the pointer back on the
// row beside the menu) and after it closes, until the pointer moves past the
// slop; items in the drawn menu keep their own tooltips.
func TestTooltipAfterContextMenuRebuildAndItemTip(t *testing.T) {
	built := NewSignal(0)
	rebuilds := 0
	tt := NewTester(func() {
		Column().Style(st.Padding(40)).PopoverMenu(func(m *Menu) {
			built.Set(built.Peek() + 1)
			m.Item("Run").Tooltip("Runs the action")
		}).Children(func() {
			DynamicOn(built.Get, func(int) {
				rebuilds++
				Button("row").Style(st.Width(200)).Tooltip("ROW TIP")
			})
		})
	}, 800, 600)
	r := box(t, tt, "row")
	p := Point{r.X + 120, r.Y + r.H/2}
	tt.MoveTo(p)
	tt.Advance(time.Second)
	if !tt.HasText("ROW TIP") {
		t.Fatal("no tip on hover")
	}
	tt.RightClickAt(p)
	if rebuilds < 2 {
		t.Fatalf("row was not rebuilt on right click: rebuilds=%d", rebuilds)
	}
	// The drawn menu's own item keeps its tooltip even though the window
	// already had tooltips before the right click.
	if err := tt.Hover("Run"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("Runs the action") {
		t.Fatalf("menu item lost its tooltip; texts %q", tt.Texts())
	}
	// Moving back onto the rebuilt row beside the menu does not show its tip.
	tt.MoveTo(Point{r.X + 20, r.Y + r.H/2})
	tt.Advance(time.Second)
	if tt.HasText("ROW TIP") {
		t.Fatal("row tip shown while menu is open")
	}
	// Closing the menu keeps the tip away until the pointer moves.
	tt.MoveTo(p)
	tt.Key(0, KeyEscape)
	tt.Advance(time.Second)
	if tt.HasText("ROW TIP") {
		t.Fatal("row tip shown after menu closed, pointer unmoved")
	}
	// Small tremor within pressSlop keeps it away.
	tt.MoveTo(Point{p.X + 2, p.Y + 2})
	tt.Advance(time.Second)
	if tt.HasText("ROW TIP") {
		t.Fatal("row tip shown after tremor within pressSlop")
	}
	// Moving past pressSlop allows it again.
	tt.MoveTo(Point{p.X + 10, p.Y})
	tt.Advance(time.Second)
	if !tt.HasText("ROW TIP") {
		t.Fatal("no tip once pointer moved past pressSlop")
	}
}

// A right click on a row inside a Dialog (which is itself a layer) still keeps
// the row's tip away while its context menu is open and after it closes, and
// lets the menu's items show their own tips.
func TestTooltipAfterContextMenuInDialog(t *testing.T) {
	open := NewSignal(true)
	built := NewSignal(0)
	tt := NewTester(func() {
		Dialog(open, func(Element) {
			Column().Style(st.Padding(40)).PopoverMenu(func(m *Menu) {
				built.Set(built.Peek() + 1)
				m.Item("Run").Tooltip("Runs in dialog")
			}).Children(func() {
				DynamicOn(built.Get, func(int) {
					Button("dialog row").Style(st.Width(200)).Tooltip("DIALOG ROW TIP")
				})
			})
		})
	}, 800, 600)
	r := box(t, tt, "dialog row")
	p := Point{r.X + 120, r.Y + r.H/2}
	tt.MoveTo(p)
	tt.Advance(time.Second)
	if !tt.HasText("DIALOG ROW TIP") {
		t.Fatal("no tip on hover in dialog")
	}
	tt.RightClickAt(p)
	// Hovering the rebuilt row beside the menu inside the dialog stays muted.
	tt.MoveTo(Point{r.X + 20, r.Y + r.H/2})
	tt.Advance(time.Second)
	if tt.HasText("DIALOG ROW TIP") {
		t.Fatal("dialog row tip shown while context menu is open")
	}
	// Menu item inside the context menu keeps its tip.
	if err := tt.Hover("Run"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("Runs in dialog") {
		t.Fatalf("menu item tip missing in dialog; texts %q", tt.Texts())
	}
	// Closing the context menu keeps the dialog row's tip away until pointer moves.
	tt.MoveTo(p)
	tt.Key(0, KeyEscape)
	tt.Advance(time.Second)
	if tt.HasText("DIALOG ROW TIP") {
		t.Fatal("dialog row tip shown after context menu closed")
	}
	tt.MoveTo(Point{p.X + 10, p.Y})
	tt.Advance(time.Second)
	if !tt.HasText("DIALOG ROW TIP") {
		t.Fatal("no dialog row tip once pointer moved")
	}
}

// ContextMenuBase keeps a rebuilt row's tip away while open (even after the
// pointer moves onto the menu and back onto the row) and after it closes.
func TestTooltipAfterContextMenuBaseRebuild(t *testing.T) {
	open := NewSignal(false)
	built := NewSignal(0)
	tt := NewTester(func() {
		col := Column().Style(st.Padding(40)).Children(func() {
			DynamicOn(built.Get, func(int) {
				Button("row").Style(st.Width(200)).Tooltip("BASE ROW TIP")
			})
		})
		col.OnMenuPress(func(Point) { built.Set(built.Peek() + 1) })
		m := ContextMenuBase(col, open)
		m.Popup(func(Element) {
			m.Item().Tooltip("Base item tip").Children(func() { Text("Act") })
		})
	}, 800, 600)
	r := box(t, tt, "row")
	p := Point{r.X + 120, r.Y + r.H/2}
	tt.MoveTo(p)
	tt.Advance(time.Second)
	if !tt.HasText("BASE ROW TIP") {
		t.Fatal("no tip on hover")
	}
	tt.RightClickAt(p)
	if !tt.HasText("Act") {
		t.Fatal("ContextMenuBase did not open")
	}
	if err := tt.Hover("Act"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("Base item tip") {
		t.Fatalf("ContextMenuBase item lost its tip; texts %q", tt.Texts())
	}
	tt.MoveTo(Point{r.X + 20, r.Y + r.H/2})
	tt.Advance(time.Second)
	if tt.HasText("BASE ROW TIP") {
		t.Fatal("rebuilt row tip shown while ContextMenuBase is open")
	}
	tt.MoveTo(p)
	tt.Key(0, KeyEscape)
	tt.Advance(time.Second)
	if tt.HasText("BASE ROW TIP") {
		t.Fatal("rebuilt row tip shown after ContextMenuBase closed")
	}
	tt.MoveTo(Point{p.X + 10, p.Y})
	tt.Advance(time.Second)
	if !tt.HasText("BASE ROW TIP") {
		t.Fatal("no tip once pointer moved")
	}
}

// A click that puts another element under the pointer, as a button of the page
// it opens, shows no tip there until the pointer moves past the slop.
func TestTooltipStaysAwayAfterAClickRebuilds(t *testing.T) {
	page := NewSignal(0)
	tt := NewTester(func() {
		Column().Style(st.Padding(40), st.Align(st.Start)).Children(func() {
			Dynamic(func() {
				if page.Get() == 0 {
					Button("Open").Tooltip("Open the page").OnClick(func() { page.Set(1) })
					return
				}
				Button("Back").Tooltip("Go back").OnClick(func() { page.Set(0) })
			})
		})
	}, 400, 300)
	if err := tt.Click("Open"); err != nil {
		t.Fatal(err)
	}
	quiet := func(at string) {
		t.Helper()
		for range 5 {
			tt.Advance(300 * time.Millisecond)
			if tt.HasText("Go back") {
				t.Fatalf("tip shown %s", at)
			}
		}
	}
	quiet("with the pointer unmoved since the click")
	p := tt.e.pointer
	tt.MoveTo(Point{X: p.X + 2, Y: p.Y})
	quiet("after a tremor of the hand")
	tt.MoveTo(Point{X: p.X + 6, Y: p.Y})
	tt.Advance(time.Second)
	if !tt.HasText("Go back") {
		t.Fatal("no tip once the pointer moved")
	}
}

// After a click, a row the wheel brings under the pointer shows its tip once
// the pointer rests there, as without the click; the row clicked, scrolled a
// little, does not.
func TestTooltipAfterAClickAndTheWheel(t *testing.T) {
	picked := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(st.Height(200), st.Width(200), st.Overflow(st.Scroll)).Children(func() {
			for i := range 40 {
				name := "row " + strconv.Itoa(i)
				DynamicOn(picked.Get, func(bool) {
					Text(name).Style(st.Height(40), st.NoShrink(true)).Tooltip("tip of " + name).OnClick(func() { picked.Set(true) })
				})
			}
		})
	}, 200, 200)
	at := Point{X: 50, Y: 45}
	tt.MoveTo(at)
	tt.ClickAt(at)
	tt.Scroll(at, 0, 10)
	tt.Advance(2 * time.Second)
	if tt.HasText("tip of row 1") {
		t.Fatal("the row clicked shows its tip, still under the pointer")
	}
	tt.Scroll(at, 0, 80)
	tt.Advance(2 * time.Second)
	if !tt.HasText("tip of row 3") {
		t.Fatalf("no tip on the row scrolled to: %q", tt.Texts())
	}
}

// A click on an element read as unavailable keeps the tip that says why, also
// as it moves the focus, as to the field to fill in.
func TestTooltipStaysAfterAClickOnUnavailable(t *testing.T) {
	name := NewSignal("")
	tt := NewTester(func() {
		Column().Children(func() {
			in := TextInput(name).Label("Name")
			Button("Save").AccessDisabled(true).Tooltip("Needs a name").OnClick(func() { in.Focus() })
		})
	}, 400, 300)
	if err := tt.Hover("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.Focused("Name") {
		t.Fatal("the click did not focus the field")
	}
	if !tt.HasText("Needs a name") {
		t.Fatal("no tip after the click")
	}
}

// Even when no element had a tooltip before the click (e.tips == nil), the
// page opened by the click shows no tip under the unmoved pointer.
func TestTooltipStaysAwayWhenFirstPageHasNoTooltip(t *testing.T) {
	page := NewSignal(0)
	tt := NewTester(func() {
		Column().Style(st.Padding(40), st.Align(st.Start)).Children(func() {
			Dynamic(func() {
				if page.Get() == 0 {
					Button("Open").OnClick(func() { page.Set(1) })
					return
				}
				Button("Back").Tooltip("Go back").OnClick(func() { page.Set(0) })
			})
		})
	}, 400, 300)
	if err := tt.Click("Open"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	if tt.HasText("Go back") {
		t.Fatal("tip shown with pointer unmoved when first page had no tooltips")
	}
	p := tt.e.pointer
	tt.MoveTo(Point{X: p.X + 6, Y: p.Y})
	tt.Advance(time.Second)
	if !tt.HasText("Go back") {
		t.Fatal("no tip once the pointer moved")
	}
}

// Dismissing a popover by clicking outside it, or clicking an element handled
// through OnPointer (like a List row or RichText link), keeps tooltips away
// from what ends up under the pointer until the pointer moves.
func TestTooltipStaysAwayAfterPressOutsideAndPointerClick(t *testing.T) {
	t.Run("pressOutside", func(t *testing.T) {
		open := NewSignal(true)
		tt := NewTester(func() {
			Column().Style(st.Padding(12), st.Align(st.Start)).Children(func() {
				Button("Behind").Tooltip("Behind tip")
				Dialog(open, func(Element) {
					Text("Dialog body").Style(st.Padding(8))
				})
			})
		}, 400, 300)
		p := box(t, tt, "Behind").Center()
		tt.ClickAt(p)
		if tt.HasText("Dialog body") {
			t.Fatal("dialog did not dismiss")
		}
		tt.Advance(2 * time.Second)
		if tt.HasText("Behind tip") {
			t.Fatal("tip shown under pointer after clicking outside dialog")
		}
		tt.MoveTo(Point{X: p.X + 6, Y: p.Y})
		tt.Advance(time.Second)
		if !tt.HasText("Behind tip") {
			t.Fatal("no tip once pointer moved")
		}
	})
	t.Run("onPointer", func(t *testing.T) {
		page := NewSignal(0)
		tt := NewTester(func() {
			Column().Style(st.Padding(40), st.Align(st.Start)).Children(func() {
				Dynamic(func() {
					if page.Get() == 0 {
						Box().Style(st.Padding(8)).Tooltip("Open tip").OnPointer(func(ev PointerEvent) {
							if ev.Kind == PointerRelease && ev.Button == 0 {
								page.Set(1)
							}
						}).Children(func() { Text("Open") })
						return
					}
					Button("Back").Tooltip("Go back")
				})
			})
		}, 400, 300)
		if err := tt.Click("Open"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(2 * time.Second)
		if tt.HasText("Go back") {
			t.Fatal("tip shown after OnPointer click rebuilt under pointer")
		}
		p := tt.e.pointer
		tt.MoveTo(Point{X: p.X + 6, Y: p.Y})
		tt.Advance(time.Second)
		if !tt.HasText("Go back") {
			t.Fatal("no tip once pointer moved")
		}
	})
}

// Scrolling an inner container after a click does not unmute a tooltip on an
// ancestor that was already under the pointer.
func TestTooltipOuterStaysQuietWhenInnerScrollsAfterClick(t *testing.T) {
	gone := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(st.Width(200), st.Height(200)).Tooltip("Outer tip").Children(func() {
			Column().Style(st.Width(200), st.Height(200), st.Overflow(st.Scroll)).Children(func() {
				Dynamic(func() {
					if !gone.Get() {
						Button("Hide").Style(st.Height(40), st.NoShrink(true)).Tooltip("Hide me").OnClick(func() { gone.Set(true) })
					}
				})
				for i := range 20 {
					Text("item " + strconv.Itoa(i)).Style(st.Height(40), st.NoShrink(true))
				}
			})
		})
	}, 200, 200)
	at := box(t, tt, "Hide").Center()
	tt.ClickAt(at)
	tt.Scroll(at, 0, 50)
	tt.Advance(2 * time.Second)
	if tt.HasText("Outer tip") {
		t.Fatal("outer tooltip showed after inner scroll without pointer moving")
	}
}
