package mobile

import (
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

type wireAccessNode struct {
	id, parent int
	role       platform.AccessRole
	label      string
	value      string
	hint       string
	box        platform.RectF
	visible    platform.RectF
	states     platform.AccessStates
	actions    platform.AccessActions
	level      int
	order      int
	posInSet   int
	setSize    int
}

func decodeAccessTree(buf []byte) []wireAccessNode {
	var out []wireAccessNode
	r := wire.Reader{Buf: buf}
	for len(r.Buf) > 0 {
		n := wireAccessNode{
			id:       r.Int(),
			parent:   r.Int(),
			role:     platform.AccessRole(r.Int()),
			label:    r.String(),
			value:    r.String(),
			hint:     r.String(),
			box:      platform.RectF{X: r.Float(), Y: r.Float(), W: r.Float(), H: r.Float()},
			visible:  platform.RectF{X: r.Float(), Y: r.Float(), W: r.Float(), H: r.Float()},
			states:   platform.AccessStates(r.Int()),
			actions:  platform.AccessActions(r.Int()),
			level:    r.Int(),
			order:    r.Int(),
			posInSet: r.Int(),
			setSize:  r.Int(),
		}
		out = append(out, n)
	}
	return out
}

// A list row named by its content is one stop on phones, with only interactive
// controls inside it as stops of their own (#4578): its inner texts are already
// in its name, and unnamed containers like the list or a wrapper row add none.
func TestAccessTreeListRowOmitsRedundantTexts(t *testing.T) {
	s := &surface{accessOn: true, access: &platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleList},
		{ID: 2, Parent: 0, Role: platform.RoleListItem, Label: "One 3:45 Like One", Actions: platform.ActionScrollIntoView},
		{ID: 3, Parent: 1, Role: platform.RoleGroup, Actions: platform.ActionPress | platform.ActionScrollIntoView},
		{ID: 4, Parent: 2, Role: platform.RoleText, Label: "One", Actions: platform.ActionScrollIntoView},
		{ID: 5, Parent: 2, Role: platform.RoleText, Label: "3:45", Actions: platform.ActionScrollIntoView},
		{ID: 6, Parent: 2, Role: platform.RoleButton, Label: "Like One", States: platform.AccessFocusable, Actions: platform.ActionPress | platform.ActionFocus | platform.ActionScrollIntoView},
		{ID: 7, Parent: 0, Role: platform.RoleListItem, Label: "Two 3:45 Like Two", Actions: platform.ActionScrollIntoView},
		{ID: 8, Parent: 6, Role: platform.RoleGroup, Actions: platform.ActionPress | platform.ActionScrollIntoView},
		{ID: 9, Parent: 7, Role: platform.RoleText, Label: "Two", Actions: platform.ActionScrollIntoView},
		{ID: 10, Parent: 7, Role: platform.RoleText, Label: "3:45", Actions: platform.ActionScrollIntoView},
		{ID: 11, Parent: 7, Role: platform.RoleButton, Label: "Like Two", States: platform.AccessFocusable, Actions: platform.ActionPress | platform.ActionFocus | platform.ActionScrollIntoView},
	}}}

	got := decodeAccessTree(s.accessTree())
	want := []struct {
		id, parent int
		role       platform.AccessRole
		label      string
	}{
		{2, 0, platform.RoleListItem, "One 3:45 Like One"},
		{6, 2, platform.RoleButton, "Like One"},
		{7, 0, platform.RoleListItem, "Two 3:45 Like Two"},
		{11, 7, platform.RoleButton, "Like Two"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d stops %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.id != w.id || g.parent != w.parent || g.role != w.role || g.label != w.label {
			t.Errorf("stop %d = {id:%d parent:%d role:%d label:%q}, want %+v", i, g.id, g.parent, g.role, g.label, w)
		}
	}
}

// A selectable list whose rows hold only texts becomes one stop per row, and
// an unnamed focusable list container itself adds no empty stop.
func TestAccessTreeSelectableListTextOnly(t *testing.T) {
	s := &surface{accessOn: true, access: &platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleList, States: platform.AccessFocusable | platform.AccessSelectable, Actions: platform.ActionFocus},
		{ID: 2, Parent: 0, Role: platform.RoleListItem, Label: "Open File", Description: "Open from disk", States: platform.AccessFocusable | platform.AccessSelectable, Actions: platform.ActionPress | platform.ActionFocus | platform.ActionScrollIntoView},
		{ID: 3, Parent: 1, Role: platform.RoleText, Label: "Open File", Actions: platform.ActionScrollIntoView},
		{ID: 4, Parent: 1, Role: platform.RoleText, Label: "Open from disk", Actions: platform.ActionScrollIntoView},
		{ID: 5, Parent: 1, Role: platform.RoleImage, Label: "File icon", Actions: platform.ActionScrollIntoView},
	}}}

	got := decodeAccessTree(s.accessTree())
	if len(got) != 1 || got[0].id != 2 || got[0].label != "Open File" || got[0].hint != "Open from disk" {
		t.Fatalf("got %+v, want single list item stop", got)
	}
}

// Table rows omit passive cells and their texts, while keeping interactive
// descendants (disabled buttons, text fields, progress bars, clickable texts).
func TestAccessTreeRowKeepsControlsAndInteractiveDescendants(t *testing.T) {
	s := &surface{accessOn: true, access: &platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleTable},
		{ID: 2, Parent: 0, Role: platform.RoleRow, Label: "Item Status"},
		{ID: 3, Parent: 1, Role: platform.RoleCell},
		{ID: 4, Parent: 2, Role: platform.RoleText, Label: "Item"},
		{ID: 5, Parent: 1, Role: platform.RoleCell},
		{ID: 6, Parent: 4, Role: platform.RoleButton, Label: "Disabled", States: platform.AccessDisabled, Actions: platform.ActionScrollIntoView},
		{ID: 7, Parent: 4, Role: platform.RoleTextField, States: platform.AccessFocusable, Actions: platform.ActionFocus | platform.ActionSetValue},
		{ID: 8, Parent: 4, Role: platform.RoleProgress, Label: "Sync", Min: 0, Max: 1, Now: 0.5},
		{ID: 9, Parent: 4, Role: platform.RoleText, Label: "Details", Actions: platform.ActionPress | platform.ActionScrollIntoView},
	}}}

	got := decodeAccessTree(s.accessTree())
	wantIDs := []int{2, 6, 7, 8, 9}
	if len(got) != len(wantIDs) {
		t.Fatalf("got %+v, want IDs %v", got, wantIDs)
	}
	for i, id := range wantIDs {
		if got[i].id != id {
			t.Errorf("stop %d: id=%d, want %d", i, got[i].id, id)
		}
		if i > 0 && got[i].parent != 2 {
			t.Errorf("stop %d (id=%d): parent=%d, want 2", i, got[i].id, got[i].parent)
		}
	}
}

// Unnamed items do not hide their children, and containers like dialogs,
// status banners (toasts), and radio groups never hide their child texts.
func TestAccessTreeContainersAndUnnamedItemsKeepChildren(t *testing.T) {
	s := &surface{accessOn: true, access: &platform.AccessTree{Nodes: []platform.AccessNode{
		// Unnamed list item: skipped itself, children kept.
		{ID: 1, Parent: -1, Role: platform.RoleListItem},
		{ID: 2, Parent: 0, Role: platform.RoleText, Label: "Fallback"},
		// Named dialog: kept, child text kept.
		{ID: 3, Parent: -1, Role: platform.RoleDialog, Label: "Confirm"},
		{ID: 4, Parent: 2, Role: platform.RoleText, Label: "Delete this file?"},
		// Toast (RoleStatus): kept, description text kept.
		{ID: 5, Parent: -1, Role: platform.RoleStatus, Label: "Saved"},
		{ID: 6, Parent: 4, Role: platform.RoleText, Label: "Draft stored locally"},
		// Heading and link wrapping text: 1 stop each.
		{ID: 7, Parent: -1, Role: platform.RoleHeading, Label: "Account", Level: 2},
		{ID: 8, Parent: 6, Role: platform.RoleText, Label: "Account"},
		{ID: 9, Parent: -1, Role: platform.RoleLink, Label: "Privacy", States: platform.AccessFocusable, Actions: platform.ActionPress | platform.ActionFocus},
		{ID: 10, Parent: 8, Role: platform.RoleText, Label: "Privacy"},
		// Unnamed separator: skipped.
		{ID: 11, Parent: -1, Role: platform.RoleSeparator},
	}}}

	got := decodeAccessTree(s.accessTree())
	wantIDs := []int{2, 3, 4, 5, 6, 7, 9}
	if len(got) != len(wantIDs) {
		t.Fatalf("got %+v, want IDs %v", got, wantIDs)
	}
	for i, id := range wantIDs {
		if got[i].id != id {
			t.Errorf("stop %d: id=%d, want %d", i, got[i].id, id)
		}
	}
}

// accessTree encodes each stop's Visible box (for clipped scroll rows) and
// paint-order rank (from HitOrder when z-ordering puts an earlier stop above
// a later one) so phone hit tests resolve explore-by-touch accurately (#4917).
func TestAccessTreeEncodesVisibleAndHitOrder(t *testing.T) {
	closeBox := platform.RectF{X: 320, Y: 12, W: 56, H: 36}
	rowBox := platform.RectF{X: 0, Y: 20, W: 390, H: 90}
	rowVis := platform.RectF{X: 0, Y: 60, W: 390, H: 50}
	s := &surface{accessOn: true, access: &platform.AccessTree{
		Nodes: []platform.AccessNode{
			{ID: 1, Parent: -1, Role: platform.RoleGroup, Label: "Sheet", Bounds: platform.RectF{W: 390, H: 600}, Visible: platform.RectF{W: 390, H: 600}},
			{ID: 2, Parent: 0, Role: platform.RoleButton, Label: "Close", Bounds: closeBox, Visible: closeBox},
			{ID: 3, Parent: 0, Role: platform.RoleList, Bounds: platform.RectF{Y: 60, W: 390, H: 540}, Visible: platform.RectF{Y: 60, W: 390, H: 540}},
			{ID: 4, Parent: 2, Role: platform.RoleListItem, Label: "Row 1", Bounds: rowBox, Visible: rowVis},
		},
		// Paint order: Sheet (0), List (2), Row 1 (3), Close (1).
		HitOrder: []int{0, 2, 3, 1},
	}}

	got := decodeAccessTree(s.accessTree())
	if len(got) != 3 {
		t.Fatalf("got %d stops %+v, want 3 (Sheet, Close, Row 1)", len(got), got)
	}
	// Reading order preserved: Sheet, Close, Row 1.
	if got[0].id != 1 || got[1].id != 2 || got[2].id != 4 {
		t.Fatalf("reading order IDs = [%d %d %d], want [1 2 4]", got[0].id, got[1].id, got[2].id)
	}
	// Row 1 carries both its full Bounds and its clipped Visible rect.
	if got[2].box != rowBox || got[2].visible != rowVis {
		t.Errorf("Row 1 box=%v visible=%v, want box=%v visible=%v", got[2].box, got[2].visible, rowBox, rowVis)
	}
	// Close has higher paint-order rank than Row 1, which is higher than Sheet.
	if !(got[1].order > got[2].order && got[2].order > got[0].order) {
		t.Errorf("paint orders: Sheet=%d Close=%d Row1=%d; want Close > Row1 > Sheet", got[0].order, got[1].order, got[2].order)
	}
}

// Scrollable containers and collections with items are kept in the encoded
// tree with their SetSize and scroll actions so Android TalkBack gets parent
// scroll containers, CollectionInfo, CollectionItemInfo (PosInSet/SetSize)
// and ActionLongPress (#4575).
func TestAccessTreeScrollableListAndCollectionMeta(t *testing.T) {
	s := &surface{accessOn: true, access: &platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleList, States: platform.AccessSelectable, Actions: platform.ActionScrollDown, SetSize: 40},
		{ID: 2, Parent: 0, Role: platform.RoleListItem, Label: "Row 3", PosInSet: 3, SetSize: 40, Actions: platform.ActionPress | platform.ActionScrollIntoView | platform.ActionLongPress},
		{ID: 3, Parent: 1, Role: platform.RoleText, Label: "Row 3"},
		{ID: 4, Parent: -1, Role: platform.RoleScroll, Actions: platform.ActionScrollUp | platform.ActionScrollDown},
		{ID: 5, Parent: 3, Role: platform.RoleButton, Label: "Next", Actions: platform.ActionPress | platform.ActionScrollIntoView},
		{ID: 6, Parent: -1, Role: platform.RoleTabList},
		{ID: 7, Parent: 5, Role: platform.RoleTab, Label: "Home", PosInSet: 1, SetSize: 3, Actions: platform.ActionPress},
	}}}

	got := decodeAccessTree(s.accessTree())
	if len(got) != 6 {
		t.Fatalf("got %d nodes %+v, want 6 (List, Row 3, Scroll, Next, TabList, Home)", len(got), got)
	}
	if got[0].id != 1 || got[0].role != platform.RoleList || got[0].setSize != 40 || got[0].actions != platform.ActionScrollDown {
		t.Errorf("list = %+v", got[0])
	}
	if got[1].id != 2 || got[1].parent != 1 || got[1].posInSet != 3 || got[1].setSize != 40 || got[1].actions&platform.ActionLongPress == 0 {
		t.Errorf("row = %+v", got[1])
	}
	if got[2].id != 4 || got[2].role != platform.RoleScroll || got[2].actions != platform.ActionScrollUp|platform.ActionScrollDown {
		t.Errorf("scroll = %+v", got[2])
	}
	if got[3].id != 5 || got[3].parent != 4 {
		t.Errorf("button in scroll = %+v", got[3])
	}
	// TabList had SetSize 0 on itself and inherits 3 from its positioned tab child.
	if got[4].id != 6 || got[4].role != platform.RoleTabList || got[4].setSize != 3 {
		t.Errorf("tablist = %+v", got[4])
	}
	if got[5].id != 7 || got[5].parent != 6 || got[5].posInSet != 1 || got[5].setSize != 3 {
		t.Errorf("tab = %+v", got[5])
	}
}
