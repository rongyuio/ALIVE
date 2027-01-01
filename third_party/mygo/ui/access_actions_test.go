package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestAccessActions checks what the access tree offers assistive
// technology to do to each element, which the platforms gate their
// actions on (VoiceOver's press, UIA's patterns, ATK's actions): pressing
// buttons, focusing what takes the focus, stepping and setting sliders, setting the
// text of inputs, and scrolling into view what a scroll container holds;
// an unavailable button only focused, a disabled one nothing, and a
// read-only input no new value.
func TestAccessActions(t *testing.T) {
	text, fixed := NewSignal("hello"), NewSignal("fixed")
	level := NewSignal(0.5)
	tt := NewTester(func() {
		Column().Style(style.Height(200), style.Overflow(style.Scroll)).Children(func() {
			Button("Save").OnClick(func() {})
			Button("Delete").AccessDisabled(true).OnClick(func() {})
			Button("Close").Disabled(true).OnClick(func() {})
			Slider(level, 0, 1).Label("Level")
			TextInput(text).Label("Name")
			TextInput(fixed).ReadOnly(true).Label("Fixed")
			Box().Style(style.Height(600))
		})
	}, 300, 200)
	tt.Frame()
	tree := tt.e.accessTree()
	actions := func(label string) platform.AccessActions {
		t.Helper()
		for _, n := range tree.Nodes {
			if n.Label == label {
				return n.Actions
			}
		}
		t.Fatalf("no %q in the tree", label)
		return 0
	}
	const (
		focus  = platform.ActionFocus
		press  = platform.ActionPress
		scroll = platform.ActionScrollIntoView
		step   = platform.ActionIncrement | platform.ActionDecrement
		set    = platform.ActionSetValue
	)
	for _, c := range []struct {
		label     string
		want, not platform.AccessActions
	}{
		{"Save", focus | press | scroll, set | step},
		{"Delete", focus | scroll, press},
		{"Close", 0, focus | press | scroll},
		{"Level", focus | step | set | scroll, 0},
		{"Name", focus | set | scroll, step},
		{"Fixed", focus | scroll, set},
	} {
		got := actions(c.label)
		if got&c.want != c.want || got&c.not != 0 {
			t.Errorf("%s: actions %b, want %b and none of %b", c.label, got, c.want, c.not)
		}
	}
}

// TestAccessPressChoosesRow presses a row of a List as assistive
// technology does, which chooses it as a click does, and an item of a
// GridView.
func TestAccessPressChoosesRow(t *testing.T) {
	items := []int{0, 1, 2, 3, 4}
	chosen, picked := NewSignal(-1), NewSignal(-1)
	tt := NewTester(func() {
		Column().Children(func() {
			List(items, func(i int) int { return i }, func(i int, _ ListRow) {
				Textf("Item %d", i)
			}).Select(chosen).Label("Items").Style(style.Height(120))
			GridView(items, func(i int) int { return i }, func(i int, _ ListRow) {
				Textf("Tile %d", i)
			}).Select(picked).Label("Tiles").Style(style.Height(120))
		})
	}, 300, 300)
	tt.Frame()
	press := func(label string) {
		t.Helper()
		for _, n := range tt.e.accessTree().Nodes {
			if n.Label == label && n.Role == platform.RoleListItem {
				if n.Actions&platform.ActionPress == 0 {
					t.Errorf("%s offers no press: actions %b", label, n.Actions)
				}
				tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
				return
			}
		}
		t.Fatalf("no row %q", label)
	}
	press("Item 3")
	if got := chosen.Peek(); got != 3 {
		t.Errorf("chosen %d, want 3", got)
	}
	press("Tile 2")
	if got := picked.Peek(); got != 2 {
		t.Errorf("picked %d, want 2", got)
	}
}

// TestAccessScrollActions checks that scrollable containers report the
// directions they can currently scroll (ActionScrollUp..ActionScrollRight),
// updating as they scroll from start to middle to end (#4575).
func TestAccessScrollActions(t *testing.T) {
	items := make([]int, 40)
	for i := range items {
		items[i] = i
	}
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			List(items, func(i int) int { return i }, func(i int, _ ListRow) {
				Textf("Row %d", i)
			}).Label("Items").Style(style.Height(120))
			ScrollView().Label("Wide").Style(style.Width(100), style.Height(60), style.Overflow(style.ScrollBoth)).Children(func() {
				Box().Style(style.Width(300), style.Height(200), style.NoShrink(true))
			})
			ScrollView().Label("Fits").Style(style.Width(100), style.Height(60)).Children(func() {
				Box().Style(style.Width(50), style.Height(30))
			})
		})
	}, 300, 300)
	tt.Frame()
	nodeOf := func(label string) platform.AccessNode {
		t.Helper()
		for _, n := range tt.e.accessTree().Nodes {
			if n.Label == label {
				return n
			}
		}
		t.Fatalf("no node %q", label)
		return platform.AccessNode{}
	}
	const scrollAny = platform.ActionScrollUp | platform.ActionScrollDown | platform.ActionScrollLeft | platform.ActionScrollRight

	// At top: List can scroll down only; Wide can scroll down and right; Fits cannot scroll.
	list := nodeOf("Items")
	if got := list.Actions & scrollAny; got != platform.ActionScrollDown {
		t.Errorf("Items at top: scroll actions %b, want ActionScrollDown", got)
	}
	wide := nodeOf("Wide")
	if got := wide.Actions & scrollAny; got != platform.ActionScrollDown|platform.ActionScrollRight {
		t.Errorf("Wide at origin: scroll actions %b, want Down|Right", got)
	}
	fits := nodeOf("Fits")
	if got := fits.Actions & scrollAny; got != 0 {
		t.Errorf("Fits: scroll actions %b, want 0", got)
	}

	// Scroll List down a page: now can scroll both up and down.
	if !tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: list.ID, Action: platform.AccessScrollDown}) {
		t.Fatal("AccessScrollDown on Items returned false")
	}
	tt.Frame()
	list = nodeOf("Items")
	if got := list.Actions & scrollAny; got != platform.ActionScrollUp|platform.ActionScrollDown {
		t.Errorf("Items in middle: scroll actions %b, want Up|Down", got)
	}

	// Scroll Wide to its bottom-right corner: now can only scroll up and left.
	for tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: wide.ID, Action: platform.AccessScrollDown}) {
	}
	for tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: wide.ID, Action: platform.AccessScrollRight}) {
	}
	tt.Frame()
	wide = nodeOf("Wide")
	if got := wide.Actions & scrollAny; got != platform.ActionScrollUp|platform.ActionScrollLeft {
		t.Errorf("Wide at bottom-right: scroll actions %b, want Up|Left", got)
	}
}

// TestAccessLongPressAction checks that elements with a ContextMenu or
// OnLongPress expose ActionLongPress (unless disabled) and respond to
// AccessLongPress (#4575).
func TestAccessLongPressAction(t *testing.T) {
	menuBuilt, longPressed := 0, 0
	tt := NewTester(func() {
		Column().Children(func() {
			Button("WithMenu").OnClick(func() {}).ContextMenu(func(m *Menu) {
				menuBuilt++
				m.Item("Delete")
			})
			Button("WithHold").OnClick(func() {}).OnLongPress(func() {
				longPressed++
			})
			Button("Plain").OnClick(func() {})
			Button("DisabledMenu").Disabled(true).ContextMenu(func(m *Menu) {
				m.Item("Delete")
			})
		})
	}, 300, 200)
	tt.Frame()
	nodeOf := func(label string) platform.AccessNode {
		t.Helper()
		for _, n := range tt.e.accessTree().Nodes {
			if n.Label == label {
				return n
			}
		}
		t.Fatalf("no node %q", label)
		return platform.AccessNode{}
	}
	withMenu := nodeOf("WithMenu")
	if withMenu.Actions&platform.ActionLongPress == 0 {
		t.Errorf("WithMenu missing ActionLongPress: %b", withMenu.Actions)
	}
	withHold := nodeOf("WithHold")
	if withHold.Actions&platform.ActionLongPress == 0 {
		t.Errorf("WithHold missing ActionLongPress: %b", withHold.Actions)
	}
	if plain := nodeOf("Plain"); plain.Actions&platform.ActionLongPress != 0 {
		t.Errorf("Plain unexpectedly has ActionLongPress: %b", plain.Actions)
	}
	if disabled := nodeOf("DisabledMenu"); disabled.Actions&platform.ActionLongPress != 0 {
		t.Errorf("DisabledMenu unexpectedly has ActionLongPress: %b", disabled.Actions)
	}

	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: withMenu.ID, Action: platform.AccessLongPress})
	if menuBuilt != 1 {
		t.Errorf("AccessLongPress on WithMenu built menu %d times, want 1", menuBuilt)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: withHold.ID, Action: platform.AccessLongPress})
	if longPressed != 1 {
		t.Errorf("AccessLongPress on WithHold fired %d times, want 1", longPressed)
	}
}
