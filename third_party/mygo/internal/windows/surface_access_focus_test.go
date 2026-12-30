//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestUIAHasKeyboardFocusMatchesNativeFocus(t *testing.T) {
	tree := newTestTree(t, false)
	s := &surface{}
	tree.s = s
	tree.update(&platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleTextField, Label: "First"},
		{ID: 2, Parent: -1, Role: platform.RoleTextField, Label: "Second"},
	}, Focus: 1})

	old := surfaceHasKeyboardFocus
	t.Cleanup(func() { surfaceHasKeyboardFocus = old })
	native := true
	surfaceHasKeyboardFocus = func(got *surface) bool {
		if got != s {
			t.Errorf("native focus checked on %p, want %p", got, s)
		}
		return native
	}
	property := func(e *uiaElement) bool {
		var v variant
		e.property(uiaHasKeyboardFocusProperty, &v)
		return v == boolVariant(true)
	}

	if !property(tree.nodes[1]) || property(tree.nodes[2]) {
		t.Fatal("logical focus did not follow the native-focused surface")
	}
	native = false
	if property(tree.nodes[1]) {
		t.Fatal("logical focus reported keyboard focus while a dialog/background owned native focus")
	}
	tree.focus = 2
	if property(tree.nodes[2]) {
		t.Fatal("logical focus change reported keyboard focus in the dialog/background")
	}
	native = true
	if property(tree.nodes[1]) || !property(tree.nodes[2]) {
		t.Fatal("logical focus was not restored when native focus returned")
	}
}

func TestUIANativeKeyboardFocusStates(t *testing.T) {
	const (
		owner   = uintptr(1)
		surface = uintptr(2)
		dialog  = uintptr(3)
		other   = uintptr(4)
	)
	for _, tc := range []struct {
		name       string
		active     uintptr
		focus      uintptr
		foreground uintptr
		want       bool
	}{
		{"surface focused", owner, surface, owner, true},
		{"owned popup focused", dialog, surface, dialog, true},
		{"embedded child focused", owner, 5, owner, false},
		{"dialog focused", dialog, dialog, dialog, false},
		{"dialog child focused", dialog, 5, dialog, false},
		{"owner in background", owner, surface, other, false},
		{"no active window", 0, surface, owner, false},
		{"no focus", owner, 0, owner, false},
		{"no surface", 0, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hwnd := surface
			if tc.name == "no surface" {
				hwnd = 0
			}
			if got := keyboardFocusMatches(hwnd, tc.active, tc.focus, tc.foreground); got != tc.want {
				t.Fatalf("keyboardFocusMatches = %v, want %v", got, tc.want)
			}
		})
	}
}

type focusAccessHandler struct {
	platform.WindowHandler
	s *surface
}

func (h *focusAccessHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if ev.Kind == platform.AccessibilityOn {
		h.s.UpdateAccessibility(&platform.AccessTree{Nodes: []platform.AccessNode{
			{ID: 1, Parent: -1, Role: platform.RoleTextField, Label: "Editor"},
		}, Focus: 1})
	}
	return true
}

func TestUIAFirstAccessReportsFocusedElement(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd := createWindow(0, "STATIC", "", wsPopup|wsVisible, -20000, -20000, 100, 100, 0)
	if hwnd == 0 {
		t.Fatal("cannot create a test window")
	}
	defer procDestroyWindow.Call(hwnd)
	oldListening, oldRaise := listening, raiseUIAFocus
	listening = func() bool { return true }
	var notified []uint64
	raiseUIAFocus = func(_ *uiaTree, e *uiaElement) { notified = append(notified, e.n.ID) }
	t.Cleanup(func() { listening, raiseUIAFocus = oldListening, oldRaise })

	procSetFocus.Call(hwnd)
	if got, _, _ := procGetFocus.Call(); got != hwnd {
		t.Fatal("the test surface did not get focus")
	}

	newSurface := func(immediate bool) (*Backend, *surface) {
		b := &Backend{}
		w := &window{b: b, opts: &platform.WindowOptions{}}
		s := &surface{w: w, hwnd: hwnd}
		if immediate {
			w.h = &focusAccessHandler{s: s}
		} else {
			w.h = &recordingWindowHandler{}
		}
		return b, s
	}

	// First access on an already focused surface reports the focused element on its own.
	b, s := newSurface(true)
	s.accessRoot()
	b.runPosted()
	if len(notified) != 1 || notified[0] != 1 {
		t.Fatalf("first access focus notifications = %v, want the editor once", notified)
	}

	// Coalesces first access with an immediate WM_SETFOCUS.
	notified = nil
	b, s = newSurface(true)
	s.accessRoot()
	s.message(hwnd, wmSetFocus, 0, 0)
	b.runPosted()
	if len(notified) != 1 || notified[0] != 1 {
		t.Fatalf("coalesced first access focus notifications = %v, want the editor once", notified)
	}

	// If AccessibilityOn precedes the first frame, the first UpdateAccessibility
	// reports focus once without a duplicate from a pending focusAccess.
	notified = nil
	b, s = newSurface(false)
	s.accessRoot()
	s.UpdateAccessibility(&platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleTextField, Label: "Editor"},
	}, Focus: 1})
	b.runPosted()
	if len(notified) != 1 || notified[0] != 1 {
		t.Fatalf("deferred first frame focus notifications = %v, want the editor once", notified)
	}
}

func TestUIARefocusReportsFocusedElement(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	create := func() uintptr {
		hwnd := createWindow(0, "STATIC", "", wsPopup|wsVisible, -20000, -20000, 100, 100, 0)
		if hwnd == 0 {
			t.Fatal("cannot create a test window")
		}
		t.Cleanup(func() { procDestroyWindow.Call(hwnd) })
		return hwnd
	}
	hwnd, other := create(), create()
	b := &Backend{}
	w := &window{b: b, h: &recordingWindowHandler{}, opts: &platform.WindowOptions{}}
	s := &surface{w: w, hwnd: hwnd}
	tree := newTestTree(t, true)
	tree.s = s
	tree.quiet = true
	tree.update(&platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleTextField, Label: "Editor"},
	}, Focus: 1})
	tree.quiet = false
	s.access = tree

	var notified []uint64
	old := raiseUIAFocus
	raiseUIAFocus = func(_ *uiaTree, e *uiaElement) { notified = append(notified, e.n.ID) }
	t.Cleanup(func() { raiseUIAFocus = old })

	procSetFocus.Call(hwnd)
	if got, _, _ := procGetFocus.Call(); got != hwnd {
		t.Fatal("the test surface did not get focus")
	}
	s.message(hwnd, wmSetFocus, 0, 0)
	b.runPosted()
	if len(notified) != 1 || notified[0] != 1 {
		t.Fatalf("focus notifications = %v, want the editor once", notified)
	}

	notified = nil
	s.message(hwnd, wmSetFocus, 0, 0)
	procSetFocus.Call(other)
	b.runPosted()
	if len(notified) != 0 {
		t.Fatalf("stale focus notification = %v", notified)
	}

	procSetFocus.Call(hwnd)
	s.message(hwnd, wmSetFocus, 0, 0)
	s.access = nil
	b.runPosted()
	if len(notified) != 0 {
		t.Fatalf("removed tree sent a notification = %v", notified)
	}

	s.access = tree
	s.message(hwnd, wmSetFocus, 0, 0)
	listening = func() bool { return false }
	b.runPosted()
	if len(notified) != 0 {
		t.Fatalf("notification without listeners = %v", notified)
	}
	listening = func() bool { return true }

	s.message(hwnd, wmSetFocus, 0, 0)
	w.closed = true
	b.runPosted()
	if len(notified) != 0 {
		t.Fatalf("closed window sent a notification = %v", notified)
	}
}
