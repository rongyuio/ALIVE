//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"maps"
	"math"
	"slices"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// TestGTKAccessibleEnums checks the values of GTK's enumerations the
// elements give GTK against the GTK that runs, by their nicks.
func TestGTKAccessibleEnums(t *testing.T) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	if gtkMinor < 14 {
		t.Skipf("accessibility bridge requires GTK 4.14 or later (have 4.%d)", gtkMinor)
	}
	var classRef func(t ptr) ptr
	var enumValue func(class ptr, v int32) *struct {
		value      int32
		name, nick ptr
	}
	mustBind(libGObject, &classRef, "g_type_class_ref")
	mustBind(libGObject, &enumValue, "g_enum_get_value")
	check := func(typeFunc string, want map[int32]string) {
		var get func() ptr
		mustBind(libGTK, &get, typeFunc)
		class := classRef(get())
		for v, nick := range want {
			e := enumValue(class, v)
			if e == nil || goStr(e.nick) != nick {
				got := "none"
				if e != nil {
					got = goStr(e.nick)
				}
				t.Errorf("%s: %d is %s, want %s", typeFunc, v, got, nick)
			}
		}
	}
	check("gtk_accessible_role_get_type", map[int32]string{
		gtkRoleAlert: "alert", gtkRoleAlertDialog: "alert-dialog", gtkRoleBanner: "banner", gtkRoleButton: "button",
		gtkRoleCell: "cell", gtkRoleCheckbox: "checkbox", gtkRoleColumnHeader: "column-header",
		gtkRoleComboBox: "combo-box", gtkRoleDialog: "dialog", gtkRoleForm: "form", gtkRoleGeneric: "generic",
		gtkRoleGrid: "grid", gtkRoleGroup: "group", gtkRoleHeading: "heading", gtkRoleImg: "img",
		gtkRoleLabel: "label", gtkRoleLink: "link", gtkRoleList: "list", gtkRoleListBox: "list-box",
		gtkRoleListItem: "list-item", gtkRoleLog: "log", gtkRoleMain: "main", gtkRoleMeter: "meter",
		gtkRoleMenu: "menu", gtkRoleMenuBar: "menu-bar", gtkRoleMenuItem: "menu-item",
		gtkRoleMenuItemCheck: "menu-item-checkbox", gtkRoleMenuItemRadio: "menu-item-radio",
		gtkRoleNavigation: "navigation", gtkRoleProgressBar: "progress-bar", gtkRoleRadio: "radio",
		gtkRoleRadioGroup: "radio-group", gtkRoleRegion: "region", gtkRoleRow: "row", gtkRoleRowHeader: "row-header",
		gtkRoleSearch: "search", gtkRoleSearchBox: "search-box", gtkRoleSeparator: "separator",
		gtkRoleSlider: "slider", gtkRoleSpinButton: "spin-button", gtkRoleStatus: "status", gtkRoleSwitch: "switch",
		gtkRoleTab: "tab", gtkRoleTable: "table", gtkRoleTabList: "tab-list", gtkRoleTabPanel: "tab-panel",
		gtkRoleTextBox: "text-box", gtkRoleTimer: "timer", gtkRoleToolbar: "toolbar", gtkRoleTooltip: "tooltip",
		gtkRoleTree: "tree", gtkRoleTreeGrid: "tree-grid", gtkRoleTreeItem: "tree-item",
		gtkRoleToggleButton: "toggle-button", gtkRoleArticle: "article",
	})
	check("gtk_accessible_state_get_type", map[int32]string{
		stateBusy: "busy", stateChecked: "checked", stateDisabled: "disabled", stateExpanded: "expanded",
		stateHidden: "hidden", stateInvalid: "invalid", statePressed: "pressed", stateSelected: "selected",
	})
	check("gtk_accessible_property_get_type", map[int32]string{
		propAutocomplete: "autocomplete", propDescription: "description", propHasPopup: "has-popup",
		propKeyShortcuts: "key-shortcuts", propLabel: "label", propLevel: "level", propMultiLine: "multi-line",
		propMultiSelectable: "multi-selectable", propOrientation: "orientation", propPlaceholder: "placeholder",
		propReadOnly: "read-only", propRoleDescription: "role-description", propSort: "sort",
		propValueMax: "value-max", propValueMin: "value-min", propValueNow: "value-now", propValueText: "value-text",
	})
	check("gtk_accessible_relation_get_type", map[int32]string{
		relColCount: "col-count", relColIndex: "col-index", relColSpan: "col-span", relControls: "controls",
		relErrorMessage: "error-message", relPosInSet: "pos-in-set", relRowCount: "row-count",
		relRowIndex: "row-index", relRowSpan: "row-span", relSetSize: "set-size",
	})
	check("gtk_accessible_platform_state_get_type", map[int32]string{
		platformFocusable: "focusable", platformFocused: "focused", platformActive: "active",
	})
	check("gtk_accessible_autocomplete_get_type", map[int32]string{
		int32(platform.AutoCompleteNone): "none", int32(platform.AutoCompleteInline): "inline",
		int32(platform.AutoCompleteList): "list", int32(platform.AutoCompleteBoth): "both",
	})
	check("gtk_accessible_announcement_priority_get_type", map[int32]string{announceMedium: "medium", announceHigh: "high"})
	check("gtk_accessible_text_content_change_get_type", map[int32]string{textInsert: "insert", textRemove: "remove"})
}

// TestGTKRoles checks that every role has a GtkAccessibleRole, and those
// that depend on the node.
func TestGTKRoles(t *testing.T) {
	if len(gtkRoles) != int(platform.RoleForm)+1 {
		t.Fatalf("%d roles mapped, want %d", len(gtkRoles), platform.RoleForm+1)
	}
	for _, c := range []struct {
		n    platform.AccessNode
		want int32
	}{
		{platform.AccessNode{Role: platform.RoleGroup}, gtkRoleGeneric},
		{platform.AccessNode{Role: platform.RoleGroup, Label: "Messages"}, gtkRoleGroup},
		{platform.AccessNode{Role: platform.RoleList}, gtkRoleList},
		{platform.AccessNode{Role: platform.RoleList, States: platform.AccessSelectable}, gtkRoleListBox},
		{platform.AccessNode{Role: platform.RoleTextField}, gtkRoleTextBox},
		{platform.AccessNode{Role: platform.RoleTextField, States: platform.AccessSearch}, gtkRoleSearchBox},
		{platform.AccessNode{Role: platform.RoleButton}, gtkRoleButton},
		{platform.AccessNode{Role: platform.RoleDeletion}, gtkRoleLabel},
		{platform.AccessNode{Role: platform.AccessRole(250)}, gtkRoleGeneric},
	} {
		if got := gtkRole(&c.n); got != c.want {
			t.Errorf("%v %q: %d, want %d", c.n.Role, c.n.Label, got, c.want)
		}
	}
	for r, want := range map[platform.AccessRole]accessKind{
		platform.RoleText: kindText, platform.RoleTextField: kindText, platform.RoleComboBox: kindText,
		platform.RoleInsertion: kindText, platform.RoleSlider: kindRange, platform.RoleProgress: kindRange,
		platform.RoleButton: kindPlain, platform.RoleGroup: kindPlain,
	} {
		if got := kindOf(&platform.AccessNode{Role: r}); got != want {
			t.Errorf("%v: kind %d, want %d", r, got, want)
		}
	}
}

// attrsOf returns the attributes of a node by key.
func attrsOf(n, parent *platform.AccessNode) map[uint16]accessValue {
	m := map[uint16]accessValue{}
	for _, a := range accessAttrs(n, parent) {
		m[a.key] = a.v
	}
	return m
}

// TestAccessAttrs checks the states, properties and relations given GTK,
// in the order of their keys, which diffAttrs merges by.
func TestAccessAttrs(t *testing.T) {
	all := ^platform.AccessStates(0)
	for r := range platform.AccessRole(platform.RoleForm + 1) {
		for _, states := range []platform.AccessStates{0, all} {
			n := platform.AccessNode{Role: r, States: states, Label: "a", Description: "b", Value: "c", Placeholder: "d",
				KeyShortcuts: "e", RoleDescription: "f", Level: 2, Max: 10, Now: 3, PosInSet: 1, SetSize: 2, RowCount: 3,
				ColCount: 4, RowIndex: 5, ColIndex: 6, RowSpan: 2, ColSpan: 2, Controls: []uint64{1},
				DescribedBy: []uint64{2}, ErrorMessage: []uint64{3}, AutoComplete: platform.AutoCompleteList,
				HasPopup: platform.PopupMenu}
			list := accessAttrs(&n, nil)
			if !slices.IsSortedFunc(list, func(a, b accessAttr) int { return int(a.key) - int(b.key) }) ||
				len(slices.CompactFunc(slices.Clone(list), func(a, b accessAttr) bool { return a.key == b.key })) != len(list) {
				t.Errorf("%v: attributes out of order: %v", r, list)
			}
		}
	}

	check := func(name string, n, parent platform.AccessNode, want map[uint16]accessValue, absent ...uint16) {
		t.Helper()
		got := attrsOf(&n, &parent)
		for k, v := range want {
			if g, ok := got[k]; !ok || !g.equal(v) {
				t.Errorf("%s: %#x is %+v (%v), want %+v", name, k, g, ok, v)
			}
		}
		for _, k := range absent {
			if _, ok := got[k]; ok {
				t.Errorf("%s: has %#x", name, k)
			}
		}
	}
	st, pr, rl := func(w int) uint16 { return attrKey(attrState, w) }, func(w int) uint16 { return attrKey(attrProp, w) },
		func(w int) uint16 { return attrKey(attrRel, w) }
	none := platform.AccessNode{}
	check("a check box mixed", platform.AccessNode{Role: platform.RoleCheckBox, States: platform.AccessMixed}, none,
		map[uint16]accessValue{st(stateChecked): {i: tristateMixed}})
	check("a check box unchecked", platform.AccessNode{Role: platform.RoleCheckBox}, none,
		map[uint16]accessValue{st(stateChecked): {i: 0}})
	check("a button", platform.AccessNode{Role: platform.RoleButton}, none, nil, st(stateChecked), st(stateSelected))
	check("a toggle button on", platform.AccessNode{Role: platform.RoleToggleButton, States: platform.AccessChecked}, none,
		map[uint16]accessValue{st(statePressed): {i: 1}}, st(stateChecked))
	check("a tab chosen", platform.AccessNode{Role: platform.RoleTab, States: platform.AccessChecked}, none,
		map[uint16]accessValue{st(stateSelected): {i: 1}}, st(stateChecked))
	check("a row not chosen", platform.AccessNode{Role: platform.RoleRow, States: platform.AccessSelectable}, none,
		map[uint16]accessValue{st(stateSelected): {i: 0}})
	check("a row nothing chooses", platform.AccessNode{Role: platform.RoleRow}, none, nil, st(stateSelected))
	check("a slider", platform.AccessNode{Role: platform.RoleSlider, Min: 0, Max: 100, Now: 30, Value: "30 percent"}, none,
		map[uint16]accessValue{pr(propOrientation): {i: 0}, pr(propValueMax): {f: 100}, pr(propValueMin): {f: 0},
			pr(propValueNow): {f: 30}, pr(propValueText): {s: "30 percent"}})
	check("a progress of unknown length", platform.AccessNode{Role: platform.RoleProgress, Min: 0, Max: 1, Now: -1}, none,
		map[uint16]accessValue{pr(propValueMax): {f: 1}}, pr(propValueNow), pr(propOrientation))
	check("a vertical toolbar", platform.AccessNode{Role: platform.RoleToolbar, States: platform.AccessVertical}, none,
		map[uint16]accessValue{pr(propOrientation): {i: 1}})
	check("a multiline text field", platform.AccessNode{Role: platform.RoleTextField, States: platform.AccessMultiline | platform.AccessReadOnly}, none,
		map[uint16]accessValue{pr(propMultiLine): {i: 1}, pr(propReadOnly): {i: 1}})
	check("a text field valid", platform.AccessNode{Role: platform.RoleTextField, ErrorMessage: []uint64{4}, DescribedBy: []uint64{5}}, none,
		nil, rl(relErrorMessage), st(stateInvalid), rl(6)) // 6: described-by, never given
	check("a text field invalid", platform.AccessNode{Role: platform.RoleTextField, States: platform.AccessInvalid, ErrorMessage: []uint64{4}}, none,
		map[uint16]accessValue{st(stateInvalid): {i: 1}, rl(relErrorMessage): {refs: []uint64{4}}})
	check("a cell in a row", platform.AccessNode{Role: platform.RoleCell, ColIndex: 3},
		platform.AccessNode{Role: platform.RoleRow, RowIndex: 7},
		map[uint16]accessValue{rl(relColIndex): {i: 3}, rl(relRowIndex): {i: 7}}, rl(relColSpan))
	check("a grid", platform.AccessNode{Role: platform.RoleGrid, RowCount: 10001, ColCount: 3, States: platform.AccessMultiselectable}, none,
		map[uint16]accessValue{rl(relRowCount): {i: 10001}, rl(relColCount): {i: 3}, pr(propMultiSelectable): {i: 1}})
	check("a sorted header", platform.AccessNode{Role: platform.RoleColumnHeader, States: platform.AccessSortDescending}, none,
		map[uint16]accessValue{pr(propSort): {i: 2}})
	check("a menu button", platform.AccessNode{Role: platform.RoleMenuButton}, none,
		map[uint16]accessValue{pr(propHasPopup): {i: 1}})
	check("a disclosure", platform.AccessNode{Role: platform.RoleDisclosure}, none,
		map[uint16]accessValue{st(stateExpanded): {i: 0}})
}

// TestDiffAttrs checks that only what changed goes to GTK, with the
// references to elements made anew.
func TestDiffAttrs(t *testing.T) {
	a := func(key uint16, v accessValue) accessAttr { return accessAttr{key, v} }
	old := []accessAttr{a(1, accessValue{i: 1}), a(2, accessValue{s: "x"}), a(5, accessValue{refs: []uint64{7}}), a(9, accessValue{f: 1})}
	now := []accessAttr{a(1, accessValue{i: 1}), a(3, accessValue{i: 2}), a(5, accessValue{refs: []uint64{7}}), a(9, accessValue{f: 2})}
	set, reset := diffAttrs(old, now, func(uint64) bool { return false })
	if keys := func() (k []uint16) {
		for _, s := range set {
			k = append(k, s.key)
		}
		return k
	}(); !slices.Equal(keys, []uint16{3, 9}) || !slices.Equal(reset, []uint16{2}) {
		t.Errorf("set %v, reset %v", set, reset)
	}
	set, _ = diffAttrs(old, now, func(id uint64) bool { return id == 7 })
	if !slices.ContainsFunc(set, func(s accessAttr) bool { return s.key == 5 }) {
		t.Errorf("the reference to an element made anew not sent again: %v", set)
	}
	if set, reset := diffAttrs(nil, now, nil); len(set) != len(now) || len(reset) != 0 {
		t.Errorf("from nothing: set %v, reset %v", set, reset)
	}
	nan := accessValue{f: math.NaN()}
	if !nan.equal(nan) {
		t.Error("NaN differs from itself")
	}
}

func TestTextChange(t *testing.T) {
	for _, c := range []struct {
		old, now        string
		start, del, ins int
	}{
		{"", "", 0, 0, 0},
		{"Ada", "Ada", 3, 0, 0},
		{"Ada", "Adam", 3, 0, 1},
		{"Grace", "Gace", 1, 1, 0},
		{"18:24:51", "18:24:52", 7, 1, 1},
		{"aaa", "aa", 2, 1, 0},
		{"", "héllo", 0, 0, 5},
		{"héllo", "", 0, 5, 0},
	} {
		start, del, ins := textChange([]rune(c.old), []rune(c.now))
		if start != c.start || del != c.del || ins != c.ins {
			t.Errorf("%q → %q: %d, -%d, +%d; want %d, -%d, +%d", c.old, c.now, start, del, ins, c.start, c.del, c.ins)
		}
	}
}

func TestSegment(t *testing.T) {
	r := []rune("one two  three\nfour")
	for _, c := range []struct {
		offset, granularity, start, end int
	}{
		{0, 0, 0, 1},
		{19, 0, 19, 19},
		{0, 1, 0, 4},
		{5, 1, 4, 9},
		{8, 1, 4, 9},
		{10, 1, 9, 15},
		{2, 3, 0, 15},
		{16, 3, 15, 19},
		{16, 4, 15, 19},
	} {
		if s, e := segment(r, c.offset, c.granularity); s != c.start || e != c.end {
			t.Errorf("segment(%d, %d) = %d, %d, want %d, %d", c.offset, c.granularity, s, e, c.start, c.end)
		}
	}
}

func TestSpanAndRuns(t *testing.T) {
	if a, b := span(2, math.MaxUint32, 5); a != 2 || b != 5 {
		t.Errorf("span to the end: %d, %d", a, b)
	}
	if a, b := span(7, 3, 5); a != 5 || b != 5 {
		t.Errorf("span past the end: %d, %d", a, b)
	}
	runs := []platform.AccessTextRun{{Start: 2, End: 4, Weight: 700}, {Start: 6, End: 8, Italic: true}}
	for _, c := range []struct {
		i, start, end int
		bold          bool
	}{{0, 0, 2, false}, {3, 2, 4, true}, {5, 4, 6, false}, {9, 8, 10, false}} {
		run, s, e := textRunAt(runs, c.i, 10)
		if s != c.start || e != c.end || (run.Weight == 700) != c.bold {
			t.Errorf("run at %d: %+v %d-%d", c.i, run, s, e)
		}
	}
	names, values := textAttributes(platform.AccessTextRun{Weight: 700, Italic: true, Size: 16, Color: [4]uint8{255, 0, 0, 255}})
	got := map[string]string{}
	for i := range names {
		got[names[i]] = values[i]
	}
	for k, v := range map[string]string{"weight": "700", "style": "italic", "size": "12", "fg-color": "65535,0,0", "underline": "none"} {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got["bg-color"]; ok {
		t.Error("a background without color")
	}
	if n := utf16Len([]rune("a😀b")); n != 4 {
		t.Errorf("utf16Len: %d", n)
	}
}

func stubGTK[T any](t *testing.T, p *T, fake T) {
	real := *p
	*p = fake
	t.Cleanup(func() { *p = real })
}

type fakeGTK struct {
	t        *testing.T
	tree     *accessTree
	steps    int
	log      []string
	realized map[*accessNode]bool
	cache    map[*accessNode][]*accessNode
	next     int
}

func newFakeGTK(t *testing.T) *fakeGTK {
	f := &fakeGTK{t: t, tree: &accessTree{s: &surface{w: &window{}}}, realized: map[*accessNode]bool{},
		cache: map[*accessNode][]*accessNode{}}
	stubGTK(t, &gObjectNewWithProperties, func(t ptr, n uint32, names, values ptr) ptr {
		f.next++
		return ptr(0x10000 + f.next)
	})
	stubGTK(t, &gtkATContextCreate, func(role int32, accessible, display ptr) ptr {
		f.next++
		return ptr(0x40000 + f.next)
	})
	stubGTK(t, &gtkWidgetGetDisplay, func(w ptr) ptr { return 0 })
	stubGTK(t, &gtkAccessibleSetParent, func(self, parent, next ptr) {
		an := accessObjects[self]
		if an == nil {
			t.Fatalf("gtk_accessible_set_accessible_parent of %x, which is no element", self)
		}
		f.realized[an] = true
		f.log = append(f.log, "parent "+itoa(int(an.n.ID)))
	})
	stubGTK(t, &gtkAccessibleUpdateStates, func(self ptr, n int32, which *int32, values *gValue) {
		keys, vals := unsafe.Slice(which, n), unsafe.Slice(values, n)
		for i := range keys {
			if keys[i] != stateHidden {
				continue
			}
			an := accessObjects[self]
			if an == nil {
				t.Fatalf("state of %x, which is no element", self)
			}
			if !f.realized[an] {
				continue
			}
			index := f.walk(an)
			if vals[i].data[0]&1 != 0 {
				f.log = append(f.log, "hidden "+itoa(int(an.n.ID)))
				f.take(an.parent, index, an)
				delete(f.cache, an)
			} else {
				f.log = append(f.log, "shown "+itoa(int(an.n.ID)))
				f.give(an.parent, index, an)
			}
		}
	})
	stubGTK(t, &gtkAccessibleUpdateProps, func(self ptr, n int32, which *int32, values *gValue) {})
	stubGTK(t, &gtkAccessibleUpdateRels, func(self ptr, n int32, which *int32, values *gValue) {})
	stubGTK(t, &gtkAccessibleResetState, func(self ptr, which int32) {})
	stubGTK(t, &gtkAccessibleResetProp, func(self ptr, which int32) {})
	stubGTK(t, &gtkAccessibleResetRel, func(self ptr, which int32) {})
	stubGTK(t, &gtkAccessibleAnnounce, func(self ptr, message *byte, priority int32) {})
	stubGTK(t, &gtkAccessibleUpdatePlatformState, nil)
	stubGTK(t, &gStrdup, func(s *byte) ptr { return 0x90000 })
	stubGTK(t, &gFree, func(p ptr) {})
	stubGTK(t, &gListAppend, func(list, data ptr) ptr { return list })
	stubGTK(t, &gListFree, func(list ptr) {})
	stubGTK(t, &gObjectRunDispose, func(obj ptr) {})
	stubGTK(t, &gObjectUnref, func(obj ptr) {})
	t.Cleanup(func() {
		for _, an := range f.tree.nodes {
			an.release()
		}
	})
	return f
}

func (f *fakeGTK) walk(an *accessNode) int {
	var p *accessNode
	switch parent := an.parent; {
	case parent == nil:
		if len(f.tree.top) > 0 {
			p = f.tree.top[0]
		}
	case len(parent.children) > 0:
		p = parent.children[0]
	}
	f.steps++
	index := 0
	for p != nil && p != an {
		if index++; index > len(f.tree.nodes) {
			f.t.Errorf("GTK's get_index_in walks element %d's siblings in a cycle", an.n.ID)
			return -1
		}
		p = p.next
		f.steps++
	}
	if p == nil {
		f.t.Errorf("GTK's get_index_in finds element %d in no list (g_critical)", an.n.ID)
		return -1
	}
	return index
}

func (f *fakeGTK) take(parent *accessNode, index int, an *accessNode) {
	list := f.cache[parent]
	if index < 0 || index >= len(list) || list[index] != an {
		f.t.Errorf("GTK removes element %d at %d of its parent's children %v", an.n.ID, index, idsOf(list))
		return
	}
	f.cache[parent] = slices.Delete(list, index, index+1)
}

func (f *fakeGTK) give(parent *accessNode, index int, an *accessNode) {
	list := f.cache[parent]
	if index < 0 || index > len(list) {
		f.t.Errorf("GTK adds element %d at %d of its parent's children %v", an.n.ID, index, idsOf(list))
		return
	}
	f.cache[parent] = slices.Insert(list, index, an)
}

func idsOf(list []*accessNode) []uint64 {
	ids := make([]uint64, len(list))
	for i, an := range list {
		ids[i] = an.n.ID
	}
	return ids
}

func idOf(an *accessNode) uint64 {
	if an == nil {
		return 0
	}
	return an.n.ID
}

type accessSpec struct {
	id    uint64
	label string
	kids  []accessSpec
}

func group(id uint64, kids ...accessSpec) accessSpec { return accessSpec{id: id, kids: kids} }

func accessTreeOf(top ...accessSpec) *platform.AccessTree {
	tree := &platform.AccessTree{}
	var add func(s accessSpec, parent int)
	add = func(s accessSpec, parent int) {
		i := len(tree.Nodes)
		tree.Nodes = append(tree.Nodes, platform.AccessNode{ID: s.id, Parent: parent,
			Role: platform.RoleGroup, Label: s.label})
		for _, k := range s.kids {
			add(k, i)
		}
	}
	for _, s := range top {
		add(s, -1)
	}
	return tree
}

func flat(first uint64, n int) *platform.AccessTree {
	tree := &platform.AccessTree{Nodes: make([]platform.AccessNode, n)}
	for i := range tree.Nodes {
		tree.Nodes[i] = platform.AccessNode{ID: first + uint64(i), Parent: -1, Role: platform.RoleGroup}
	}
	return tree
}

func flatOf(ids []uint64) *platform.AccessTree {
	tree := &platform.AccessTree{Nodes: make([]platform.AccessNode, len(ids))}
	for i, id := range ids {
		tree.Nodes[i] = platform.AccessNode{ID: id, Parent: -1, Role: platform.RoleGroup}
	}
	return tree
}

func (f *fakeGTK) checkTree(tree *platform.AccessTree) {
	t := f.t
	elems := map[uint64]*accessNode{}
	maps.Copy(elems, f.tree.nodes)
	if len(elems) != len(tree.Nodes) {
		t.Errorf("%d elements, want %d", len(elems), len(tree.Nodes))
	}
	check := func(where string, sib []*accessNode, want []uint64) {
		got := make([]uint64, len(sib))
		for i, an := range sib {
			got[i] = an.n.ID
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: siblings %v, want %v", where, got, want)
			return
		}
		if len(sib) == 0 {
			return
		}
		var chain []uint64
		for an := sib[0]; an != nil; an = an.next {
			chain = append(chain, an.n.ID)
			if len(chain) > len(sib) {
				t.Errorf("%s: the siblings walk in a cycle: %v", where, chain)
				return
			}
		}
		if !slices.Equal(chain, want) {
			t.Errorf("%s: the chain walked %v, want %v", where, chain, want)
		}
	}
	var top []uint64
	kids := map[uint64][]uint64{}
	for i := range tree.Nodes {
		n := &tree.Nodes[i]
		if n.Parent < 0 {
			top = append(top, n.ID)
		} else {
			id := tree.Nodes[n.Parent].ID
			kids[id] = append(kids[id], n.ID)
		}
	}
	check("the top", f.tree.top, top)
	for i := range tree.Nodes {
		n := &tree.Nodes[i]
		an := elems[n.ID]
		if an == nil {
			t.Errorf("no element of node %d", n.ID)
			continue
		}
		var parent *accessNode
		if n.Parent >= 0 {
			parent = elems[tree.Nodes[n.Parent].ID]
		}
		if an.parent != parent {
			t.Errorf("element %d's parent is %d, want %d", n.ID, idOf(an.parent), idOf(parent))
		}
		check("element "+itoa(int(n.ID)), an.children, kids[n.ID])
	}
}

func (f *fakeGTK) stepsAtMost(want int, what string) {
	f.t.Helper()
	if f.steps > want {
		f.t.Errorf("%s: %d sibling steps, want at most %d", what, f.steps, want)
	}
}

func (f *fakeGTK) checkCache() {
	check := func(name string, parent *accessNode, want []*accessNode) {
		if parent != nil && parent.fresh {
			f.cache[parent] = slices.Clone(want)
		}
		if got := idsOf(f.cache[parent]); !slices.Equal(got, idsOf(want)) {
			f.t.Errorf("a client keeps %s's children %v, want %v", name, got, idsOf(want))
		}
	}
	check("the top", nil, f.tree.top)
	for _, an := range f.tree.nodes {
		check("element "+itoa(int(an.n.ID)), an, an.children)
	}
}

func TestAccessUpdateMount(t *testing.T) {
	f := newFakeGTK(t)
	tree := flat(1, 1000)
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(3*1000, "mounting 1000 rows")
}

func TestAccessUpdateReplace(t *testing.T) {
	f := newFakeGTK(t)
	f.tree.update(flat(1, 1000))
	f.steps = 0
	tree := flat(5000, 1000)
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(3*1000, "replacing 1000 rows")
}

func TestAccessUpdateMovedGroups(t *testing.T) {
	f := newFakeGTK(t)
	for _, tree := range []*platform.AccessTree{
		accessTreeOf(group(1, group(3)), group(2, group(4))),
		accessTreeOf(group(2, group(4)), group(1, group(3))),
		accessTreeOf(group(2), group(1, group(3))),
	} {
		f.tree.update(tree)
		f.checkTree(tree)
		f.checkCache()
	}
}

func TestAccessUpdateTail(t *testing.T) {
	f := newFakeGTK(t)
	const n = 2000
	f.tree.update(flat(1, n))
	ids := make([]uint64, n)
	for i := range ids {
		ids[i] = uint64(i + 1)
		if i >= n/2 {
			ids[i] += n
		}
	}
	f.steps = 0
	tree := flatOf(ids)
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(2*n, "replacing the last half")
}

func TestAccessUpdatePartial(t *testing.T) {
	span := func(from, to uint64) (ids []uint64) {
		for id := from; id <= to; id++ {
			ids = append(ids, id)
		}
		return ids
	}
	for _, c := range []struct {
		name string
		keep []uint64
		add  []uint64
	}{
		{"head leaving", span(11, 20), nil},
		{"middle leaving", append(span(1, 5), span(16, 20)...), nil},
		{"end leaving", span(1, 10), nil},
		{"rows coming", span(11, 20), span(21, 40)},
		{"mixed", []uint64{2, 4, 6, 16}, []uint64{31, 32}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeGTK(t)
			f.tree.update(flat(1, 20))
			f.steps = 0
			tree := &platform.AccessTree{}
			for _, id := range slices.Concat(c.keep, c.add) {
				tree.Nodes = append(tree.Nodes, platform.AccessNode{ID: id, Parent: -1, Role: platform.RoleGroup})
			}
			max := len(c.add) * (len(c.keep) + 1)
			staying := 0
			for id := uint64(1); id <= 20; id++ {
				if slices.Contains(c.keep, id) {
					staying++
				} else {
					max += staying + 1
				}
			}
			f.tree.update(tree)
			f.checkTree(tree)
			f.checkCache()
			f.stepsAtMost(max, c.name)
		})
	}
}

func TestAccessUpdateReorder(t *testing.T) {
	order := func(ids ...int) []uint64 {
		list := []uint64{}
		for _, id := range ids {
			list = append(list, uint64(id))
		}
		return list
	}
	for _, c := range []struct {
		name string
		want []uint64
	}{
		{"reversed", order(12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1)},
		{"rotated", order(5, 6, 7, 8, 9, 10, 11, 12, 1, 2, 3, 4)},
		{"swapped", order(2, 1, 3, 4, 5, 6, 7, 8, 9, 10, 12, 11)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeGTK(t)
			f.tree.update(flat(1, 12))
			f.steps = 0
			tree := &platform.AccessTree{}
			for _, id := range c.want {
				tree.Nodes = append(tree.Nodes, platform.AccessNode{ID: id, Parent: -1, Role: platform.RoleGroup})
			}
			f.tree.update(tree)
			f.checkTree(tree)
			f.checkCache()
			f.stepsAtMost(2*len(c.want), c.name)
		})
	}
}

func TestAccessUpdateReorderInsertDelete(t *testing.T) {
	f := newFakeGTK(t)
	f.tree.update(flat(1, 3))
	first := f.tree.nodes[1]
	for _, ids := range [][]uint64{{2, 4, 1, 3}, {2, 4, 3}} {
		tree := flatOf(ids)
		f.tree.update(tree)
		f.checkTree(tree)
		f.checkCache()
		if len(ids) == 4 && f.tree.nodes[1] != first {
			t.Fatal("reordering replaced the first element")
		}
	}
}

func TestAccessUpdateNested(t *testing.T) {
	f := newFakeGTK(t)
	f.tree.update(accessTreeOf(group(1, group(2, group(3)), group(4))))
	f.checkTree(accessTreeOf(group(1, group(2, group(3)), group(4))))
	f.checkCache()
	f.steps, f.log = 0, nil
	tree := accessTreeOf(group(1, group(5, group(6)), group(4)))
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(2, "a subtree replaced")
	want := []string{"hidden 2", "parent 5", "shown 5", "parent 6", "parent 1", "parent 4"}
	if !slices.Equal(f.log, want) {
		t.Errorf("GTK heard %v, want %v", f.log, want)
	}
}

func TestAccessUpdateEmpty(t *testing.T) {
	f := newFakeGTK(t)
	f.tree.update(&platform.AccessTree{})
	f.tree.update(flat(1, 100))
	f.checkTree(flat(1, 100))
	f.checkCache()
	f.stepsAtMost(100, "100 rows from nothing")
	f.steps = 0
	f.tree.update(&platform.AccessTree{})
	if len(f.tree.top) != 0 || len(f.tree.nodes) != 0 {
		t.Errorf("elements %d, top %d left", len(f.tree.nodes), len(f.tree.top))
	}
	f.checkCache()
	f.stepsAtMost(100, "100 rows to nothing")
	if len(accessObjects) != 0 {
		t.Errorf("%d elements stand, want none", len(accessObjects))
	}
}

func TestAccessUpdateReparent(t *testing.T) {
	f := newFakeGTK(t)
	f.tree.update(accessTreeOf(group(1, group(2)), group(3)))
	f.checkCache()
	f.steps, f.log = 0, nil
	tree := accessTreeOf(group(1), group(3, group(2)))
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(2, "an element reparented")
	want := []string{"hidden 2", "parent 2", "shown 2", "parent 1", "parent 3"}
	if !slices.Equal(f.log, want) {
		t.Errorf("GTK heard %v, want %v", f.log, want)
	}
}

func TestAccessUpdateInterleaved(t *testing.T) {
	for _, c := range []struct {
		name string
		was  []uint64
		now  []uint64
		max  int
	}{
		{"between", []uint64{1, 3}, []uint64{1, 2, 3, 4}, 5},
		{"around", []uint64{1, 4}, []uint64{0, 1, 2, 3, 4, 5}, 8},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeGTK(t)
			f.tree.update(flatOf(c.was))
			f.steps = 0
			tree := flatOf(c.now)
			f.tree.update(tree)
			f.checkTree(tree)
			f.checkCache()
			f.stepsAtMost(c.max, c.name)
		})
	}
}

func TestAccessUpdateKeptHeader(t *testing.T) {
	f := newFakeGTK(t)
	f.tree.update(flat(1, 1))
	f.steps, f.log = 0, nil
	tree := flat(1, 1001)
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(2*1000, "a header staying over 1000 rows anew")
	if slices.Contains(f.log, "hidden 1") {
		t.Fatal("adding 1000 rows hid the kept header")
	}
	f.steps, f.log = 0, nil
	next := make([]uint64, 1001)
	next[0] = 1
	for i := 1; i < len(next); i++ {
		next[i] = uint64(5000 + i)
	}
	tree = flatOf(next)
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(4*1000, "a header staying while 1000 rows replace")
	if slices.Contains(f.log, "hidden 1") {
		t.Fatal("replacing 1000 rows hid the kept header")
	}
}

func TestAccessUpdateNestedAppend(t *testing.T) {
	f := newFakeGTK(t)
	makeRow := func(id uint64) accessSpec {
		kids := make([]accessSpec, 5)
		for i := range kids {
			kids[i] = group(id<<32 | uint64(i+1))
		}
		return group(id, kids...)
	}
	rows := make([]accessSpec, 100)
	for i := range rows {
		rows[i] = makeRow(uint64(i + 1))
	}
	f.tree.update(accessTreeOf(rows...))
	f.checkCache()
	f.steps, f.log = 0, nil
	for i := 101; i <= 103; i++ {
		rows = append(rows, makeRow(uint64(i)))
	}
	tree := accessTreeOf(rows...)
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(3*101, "appending 3 nested rows to 100 kept rows")
	if slices.Contains(f.log, "hidden 1") {
		t.Fatal("appending 3 rows replayed 100 kept rows and their children")
	}
}

func TestAccessUpdateTailNested(t *testing.T) {
	f := newFakeGTK(t)
	makeRow := func(id uint64) accessSpec {
		return group(id, group(id<<32|1), group(id<<32|2))
	}
	const n = 2000
	rows := make([]accessSpec, n)
	for i := range rows {
		rows[i] = makeRow(uint64(i + 1))
	}
	f.tree.update(accessTreeOf(rows...))
	f.checkCache()
	f.steps = 0
	for i := n / 2; i < n; i++ {
		rows[i] = makeRow(uint64(i + 1 + n))
	}
	tree := accessTreeOf(rows...)
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(4*n, "replacing the last half of 2000 nested rows")
}

func TestAccessUpdateRemade(t *testing.T) {
	f := newFakeGTK(t)
	first := &platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleGroup},
		{ID: 2, Parent: -1, Role: platform.RoleGroup},
	}}
	f.tree.update(first)
	f.checkTree(first)
	f.checkCache()
	f.steps, f.log = 0, nil
	tree := &platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleButton},
		{ID: 2, Parent: -1, Role: platform.RoleSlider},
	}}
	f.tree.update(tree)
	f.checkTree(tree)
	f.checkCache()
	f.stepsAtMost(4, "elements made anew")
	want := []string{"hidden 1", "hidden 2", "parent 2", "shown 2", "parent 1", "shown 1"}
	if !slices.Equal(f.log, want) {
		t.Errorf("GTK heard %v, want %v", f.log, want)
	}
}

func TestAccessUpdateProtocol(t *testing.T) {
	f := newFakeGTK(t)
	tree := accessTreeOf(group(1, group(2, group(3, accessSpec{id: 4, label: "a"}))), group(5))
	f.tree.update(tree)
	f.checkTree(tree)
	want := []string{
		"parent 5", "shown 5",
		"parent 1", "shown 1",
		"parent 2", "parent 3", "parent 4",
	}
	if !slices.Equal(f.log, want) {
		t.Errorf("GTK heard %v, want %v", f.log, want)
	}
}
