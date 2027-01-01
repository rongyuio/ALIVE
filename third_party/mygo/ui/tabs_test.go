package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestTabs(t *testing.T) {
	tab := NewSignal(0)
	var tabs *ChoiceElement
	tt := NewTester(func() {
		Column().Children(func() {
			tabs = Tabs(tab, "General", "Appearance", "Advanced")
			TabPanels(tab,
				func() { Text("General panel") },
				func() { Text("Appearance panel") },
				func() {
					for i := range 20 {
						Textf("Advanced %d", i)
					}
				},
			)
		})
	}, 400, 600)
	if !tt.HasText("General panel") || tt.HasText("Appearance panel") || !tt.Checked("General") {
		t.Fatalf("shows %q", tt.Texts())
	}
	tt.Click("Appearance")
	if tab.Peek() != 1 || !tt.HasText("Appearance panel") || tt.HasText("General panel") || !tt.Checked("Appearance") || tt.Checked("General") {
		t.Fatalf("a click: tab %d, shows %q", tab.Peek(), tt.Texts())
	}
	// The arrows choose, round, past the tabs disabled, and the focus
	// follows.
	tabs.Choice(2).Disabled(true)
	tt.Frame()
	for _, step := range []struct {
		key  Key
		want int
	}{{KeyRight, 0}, {KeyLeft, 1}, {KeyEnd, 1}, {KeyHome, 0}, {KeyLeft, 1}} {
		tt.Key(0, step.key)
		if tab.Peek() != step.want || !focused(tt, []string{"General", "Appearance", "Advanced"}[step.want]) {
			t.Fatalf("%v chose %d", step.key, tab.Peek())
		}
	}
	tabs.Choice(2).Disabled(false)
	// Choosing a tab makes only its panel's nodes.
	before := tt.Stats()
	tt.Key(0, KeyRight)
	d := diff(tt.Stats(), before)
	if tab.Peek() != 2 || d.Made != 20 || d.Shaped > 25 {
		t.Errorf("the third tab: tab %d, made %d nodes and shaped %d texts, want its panel's 20", tab.Peek(), d.Made, d.Shaped)
	}
	// The panel's nodes are measured more than once each, as the bounds
	// of the boxes around them change through the layout pass; the tabs
	// are not painted anew but the two whose choice changed.
	if d.Measured > 100 || d.Painted > 35 {
		t.Errorf("the third tab: %+v", d)
	}
	acc := tt.accessTree()
	accessNode(t, acc, platform.RoleTabList, "")
	if n := accessNode(t, acc, platform.RoleTab, "Advanced"); n.States&platform.AccessChecked == 0 {
		t.Errorf("the tab chosen: %+v", n)
	}
	if n := accessNode(t, acc, platform.RoleTab, "General"); n.States&platform.AccessChecked != 0 {
		t.Errorf("a tab not chosen: %+v", n)
	}
	// A choice from elsewhere.
	tab.Set(0)
	tt.Frame()
	if !tt.HasText("General panel") || !tt.Checked("General") {
		t.Errorf("set from outside: %q", tt.Texts())
	}
}

func TestSegmented(t *testing.T) {
	view := NewSignal(0)
	tt := NewTester(func() {
		Column().Style(style.Width(300), style.Align(style.Start)).Children(func() {
			Segmented(view, "List", "Grid", "Columns").FillEqually().Label("View")
			Textf("View %d", view)
		})
	}, 400, 200)
	tt.Click("Grid")
	if view.Peek() != 1 || !tt.HasText("View 1") || !tt.Checked("Grid") {
		t.Fatalf("a click: %d", view.Peek())
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyRight)
	if view.Peek() != 0 || !focused(tt, "List") {
		t.Fatalf("Right twice, round: %d", view.Peek())
	}
	// FillEqually: as wide as the parent, the segments sharing the width.
	g, l, cl := box(t, tt, "View"), box(t, tt, "List"), box(t, tt, "Columns")
	if g.W != 300 || l.W != cl.W {
		t.Errorf("filled equally: %v, %v, %v", g, l, cl)
	}
	acc := tt.accessTree()
	accessNode(t, acc, platform.RoleRadioGroup, "View")
	if n := accessNode(t, acc, platform.RoleRadio, "List"); n.States&platform.AccessChecked == 0 {
		t.Errorf("the segment chosen: %+v", n)
	}
	_ = fmt.Sprint
}

func TestTabsWrapBadgeAndUnderline(t *testing.T) {
	labels := []string{"Params", "Body", "Headers", "Auth", "Response", "Vars", "Scripts", "Tests", "Docs", "Settings"}

	// Ten tabs in a 360-DIP column wrap onto two lines while keeping click,
	// arrow-key navigation, and the accent underline on the chosen tab.
	tab := NewSignal(0)
	var tabs *ChoiceElement
	tt := NewTester(func() {
		Column().Style(style.Width(360)).Children(func() {
			tabs = Tabs(tab, labels...)
			tabs.Style(style.Wrap(true))
		})
	}, 400, 300)
	list := tabs.Bounds()
	first, last := tabs.Choice(0).Bounds(), tabs.Choice(len(labels)-1).Bounds()
	if list.W != 360 || !(last.Y > first.Y) || !(list.H > first.H) {
		t.Fatalf("expected wrapped tabs on two lines: list=%v first=%v last=%v", list, first, last)
	}
	// Find the first tab on the second line, click it, then advance with Right.
	wrapped := -1
	for i := range labels {
		if tabs.Choice(i).Bounds().Y > first.Y {
			wrapped = i
			break
		}
	}
	if wrapped < 0 || wrapped+1 >= len(labels) {
		t.Fatalf("expected at least two tabs on the second line, first wrapped=%d", wrapped)
	}
	tt.Click(labels[wrapped])
	if tab.Peek() != wrapped {
		t.Fatalf("click wrapped tab %d: got %d", wrapped, tab.Peek())
	}
	tt.Key(0, KeyRight)
	chosen := wrapped + 1
	if tab.Peek() != chosen || !focused(tt, labels[chosen]) {
		t.Fatalf("KeyRight on wrapped line: tab=%d", tab.Peek())
	}
	img := tt.Image()
	chosenBox := tabs.Choice(chosen).Bounds()
	gotChosen := img.RGBAAt(int(chosenBox.X+chosenBox.W/2), int(chosenBox.Y+chosenBox.H-1))
	gotOther := img.RGBAAt(int(first.X+first.W/2), int(first.Y+first.H-1))
	if gotChosen == gotOther {
		t.Fatalf("expected chosen wrapped tab %d underline pixel %v to differ from unselected %v", chosen, gotChosen, gotOther)
	}

	// Choice(i).Children appends accessories beside the label without replacing
	// the label or changing its accessible name; setting Height sizes the bar.
	tab2 := NewSignal(0)
	var tabs2 *ChoiceElement
	tt2 := NewTester(func() {
		Column().Style(style.Width(360)).Children(func() {
			tabs2 = Tabs(tab2, "Body", "Headers", "Cookies")
			tabs2.Style(style.Height(34))
			for i := range 3 {
				tabs2.Choice(i).Style(style.Padding(0, 10))
			}
			tabs2.Choice(1).Style(style.Gap(4)).Children(func() {
				Box().Style(style.Width(5), style.Height(5), style.Radius(3), style.Background(style.Palette.Accent))
				Text("12").Style(style.FontSize(11))
			})
		})
	}, 400, 200)
	if !tt2.HasText("Headers") || !tt2.HasText("12") {
		t.Fatalf("expected label and appended count, got %q", tt2.Texts())
	}
	if got := tabs2.Bounds().H; got != 34 {
		t.Errorf("list height = %v, want 34", got)
	}
	if got := tabs2.Choice(1).Bounds().H; got != 34 {
		t.Errorf("tab height = %v, want 34", got)
	}
	if n, ok := tt2.AccessByRole(RoleTab, "Headers"); !ok || n.Role != RoleTab {
		t.Errorf("expected RoleTab named Headers, got ok=%v %+v", ok, n)
	}

	// Choice(i).Draw(nil) clears the default inset underline; a Checked border
	// (flush to the edges) or custom Draw can replace it.
	tabPlain := NewSignal(0)
	var tabsPlain *ChoiceElement
	ttPlain := NewTester(func() {
		Column().Style(style.Width(360), style.Align(style.Start)).Children(func() {
			tabsPlain = Tabs(tabPlain, "Alpha", "Beta")
			for i := range 2 {
				tabsPlain.Choice(i).Draw(nil)
			}
		})
	}, 400, 200)
	imgPlain := ttPlain.Image()
	p0, p1 := tabsPlain.Choice(0).Bounds(), tabsPlain.Choice(1).Bounds()
	if got, other := imgPlain.RGBAAt(int(p0.X+p0.W/2), int(p0.Y+p0.H-1)), imgPlain.RGBAAt(int(p1.X+p1.W/2), int(p1.Y+p1.H-1)); got != other {
		t.Fatalf("expected Draw(nil) to clear default underline: chosen=%v unselected=%v", got, other)
	}

	tab3 := NewSignal(0)
	var tabs3 *ChoiceElement
	tt3 := NewTester(func() {
		Column().Style(style.Width(360), style.Align(style.Start)).Children(func() {
			tabs3 = Tabs(tab3, "Alpha", "Beta")
			for i := range 2 {
				tabs3.Choice(i).Draw(nil).Style(
					style.Radius(0),
					style.Checked(style.BorderWidth(0, 0, 2, 0), style.BorderColor(style.Palette.Accent)),
				)
			}
		})
	}, 400, 200)
	img3 := tt3.Image()
	aBox, bBox := tabs3.Choice(0).Bounds(), tabs3.Choice(1).Bounds()
	// Flush bottom border draws at x+1 (inside the 6-DIP inset where the default
	// underline does not draw).
	flushEdge := img3.RGBAAt(int(aBox.X+1), int(aBox.Y+aBox.H-1))
	otherEdge := img3.RGBAAt(int(bBox.X+1), int(bBox.Y+bBox.H-1))
	if flushEdge == otherEdge {
		t.Fatalf("expected flush Checked border at left edge %v to differ from unselected %v", flushEdge, otherEdge)
	}
}
