//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

type nopResizeHandler struct{ platform.WindowHandler }

func (nopResizeHandler) Resized() {}

// Regression test for window size negotiation on show (#3019).
func TestLaidOutAndWillShowAsked(t *testing.T) {
	savedVisible, savedMapped, savedResizable := gtkWidgetGetVisible, gtkWidgetGetMapped, gtkWindowGetResizable
	savedWidth, savedHeight, savedDefaultSize := gtkWidgetGetWidth, gtkWidgetGetHeight, gtkWindowSetDefaultSize
	savedUnminimize := gtkWindowUnminimize
	savedXlib := xlib
	t.Cleanup(func() {
		gtkWidgetGetVisible, gtkWidgetGetMapped, gtkWindowGetResizable = savedVisible, savedMapped, savedResizable
		gtkWidgetGetWidth, gtkWidgetGetHeight, gtkWindowSetDefaultSize = savedWidth, savedHeight, savedDefaultSize
		gtkWindowUnminimize = savedUnminimize
		xlib = savedXlib
	})

	xlib.ok = true
	xlib.wmName = func(ptr) ptr { return 0 } // goStr(0) != "unknown"
	gtkWidgetGetVisible = func(ptr) bool { return false }
	gtkWidgetGetMapped = func(ptr) bool { return false }
	gtkWindowGetResizable = func(ptr) bool { return true }
	gtkWidgetGetWidth = func(ptr) int32 { return 1280 }
	gtkWidgetGetHeight = func(ptr) int32 { return 775 }
	gtkWindowUnminimize = func(ptr) {}

	for _, tc := range []struct {
		name  string
		asked [][2]int32
	}{
		{"clamped on initial show", nil},
		{"stale asked cleared on reshow", [][2]int32{{1280, 775}, {1280, 820}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gtkWindowSetDefaultSize = func(_ ptr, width, height int32) {
				t.Fatalf("unexpected gtkWindowSetDefaultSize(%d, %d)", width, height)
			}
			w := &window{
				b:      &Backend{onX11: true},
				h:      nopResizeHandler{},
				opts:   &platform.WindowOptions{},
				width:  1280,
				height: 820,
				asked:  append([][2]int32(nil), tc.asked...),
			}
			w.willShow()
			if w.requested == nil || len(w.asked) != 0 || !w.placeAgain {
				t.Fatalf("after willShow: requested=%v, asked=%v, placeAgain=%v", w.requested, w.asked, w.placeAgain)
			}
			w.laidOut()
			if w.requested != nil || w.width != 1280 || w.height != 775 {
				t.Fatalf("after laidOut: requested=%v, size=%dx%d", w.requested, w.width, w.height)
			}
		})
	}

	t.Run("pending request keeps asked", func(t *testing.T) {
		w := &window{
			b:         &Backend{onX11: true},
			opts:      &platform.WindowOptions{},
			requested: &platform.Rect{Width: 600, Height: 600},
			asked:     [][2]int32{{600, 450}, {600, 600}},
		}
		w.willShow()
		if len(w.asked) != 2 {
			t.Fatalf("willShow cleared asked while request was pending: %v", w.asked)
		}
	})
}

// A window shown again that the window manager places elsewhere than it
// was is asked once to move back: the places the window manager gave it
// keep the request until it gets there, and a place it never had, the
// user's, ends it.
func TestShownElsewhereMovesBackOnceThenTakesTheUsersPlace(t *testing.T) {
	shown := &window{b: &Backend{}, requested: &platform.Rect{X: 40, Y: 166}, placeAgain: true}
	shown.shownElsewhere(300, 200)
	if shown.requested == nil || !shown.movedAgain {
		t.Fatalf("placed elsewhere: requested=%v, movedAgain=%v", shown.requested, shown.movedAgain)
	}
	shown.shownElsewhere(300, 200)
	shown.shownElsewhere(301, 220) // the same place, the frame's origin reported apart
	shown.shownElsewhere(300, 200)
	if shown.requested == nil {
		t.Fatal("a place the window manager gave the window before dropped the request")
	}
	shown.shownElsewhere(520, 310)
	if shown.requested != nil || shown.placeAgain {
		t.Fatalf("the user's place kept the request %v", *shown.requested)
	}
}

type movedHandler struct {
	platform.WindowHandler
	moved int
}

func (*movedHandler) Resized() {}
func (h *movedHandler) Moved() { h.moved++ }

// A window manager that places windows itself (Sway centers floating X11
// windows, #3582) answers SetBounds elsewhere than asked: once it answered
// the move, X's origin is the window's, rather than the request's forever.
func TestSetBoundsTakesTheWindowManagersPlace(t *testing.T) {
	saved := []any{gtkWidgetGetVisible, gtkWidgetGetMapped, gtkWindowGetResizable, gtkWidgetGetWidth, gtkWidgetGetHeight,
		gtkWidgetGetNative, gtkNativeGetSurface, gdkDisplayGetDefault}
	savedXlib := xlib
	t.Cleanup(func() {
		gtkWidgetGetVisible = saved[0].(func(ptr) bool)
		gtkWidgetGetMapped = saved[1].(func(ptr) bool)
		gtkWindowGetResizable = saved[2].(func(ptr) bool)
		gtkWidgetGetWidth = saved[3].(func(ptr) int32)
		gtkWidgetGetHeight = saved[4].(func(ptr) int32)
		gtkWidgetGetNative = saved[5].(func(ptr) ptr)
		gtkNativeGetSurface = saved[6].(func(ptr) ptr)
		gdkDisplayGetDefault = saved[7].(func() ptr)
		xlib = savedXlib
	})
	var width, height, originX, originY int32
	gtkWidgetGetVisible = func(ptr) bool { return true }
	gtkWidgetGetMapped = func(ptr) bool { return true }
	gtkWindowGetResizable = func(ptr) bool { return false }
	gtkWidgetGetWidth = func(ptr) int32 { return width }
	gtkWidgetGetHeight = func(ptr) int32 { return height }
	gtkWidgetGetNative = func(ptr) ptr { return 1 }
	gtkNativeGetSurface = func(ptr) ptr { return 1 }
	gdkDisplayGetDefault = func() ptr { return 0 } // X's scale 1
	xlib.ok = true
	// No window manager's frame: _NET_FRAME_EXTENTS is not there.
	savedAtoms := xatoms
	xatoms = map[string]uint64{}
	t.Cleanup(func() { xatoms = savedAtoms })
	xlib.atom = func(ptr, *byte) uint64 { return 1 }
	xlib.errorTrapPush = func(ptr) {}
	xlib.errorTrapPop = func(ptr) int32 { return 0 }
	xlib.getWindowProperty = func(ptr, uint64, uint64, int64, int64, bool, uint64, *uint64, *int32, *uint64, *uint64, *ptr) int32 {
		return 1
	}
	xlib.translateCoordinates = func(_ ptr, _, _ uint64, _, _ int32, x, y *int32, _ *uint64) bool {
		*x, *y = originX, originY
		return true
	}

	// newWindow is a frameless 400x300 window at (520, 300), asked for r
	// with the move of serial 100.
	newWindow := func(r platform.Rect) (*window, *movedHandler) {
		h := &movedHandler{}
		b := &Backend{onX11: true}
		b.x11ID = func(ptr) ptr { return 7 }
		width, height, originX, originY = 400, 300, 520, 300
		w := &window{b: b, h: h, win: 1, opts: &platform.WindowOptions{Frameless: true},
			x: int32(r.X), y: int32(r.Y), width: 400, height: 300, previous: [2]int32{400, 300},
			requested: &r, moveSerial: 100}
		return w, h
	}

	t.Run("moved and resized elsewhere", func(t *testing.T) {
		w, h := newWindow(platform.Rect{X: 245, Y: 624, Width: 949, Height: 280})
		w.asked = [][2]int32{{949, 280}}
		originX, originY = 245, 310
		w.xConfigured(true, 99) // from before the window manager took the move
		w.xConfigured(false, 100)
		if w.requested == nil {
			t.Fatal("the request ended before the window had its size")
		}
		width, height = 949, 280
		w.laidOut()
		if w.requested != nil || h.moved != 1 {
			t.Fatalf("laid out at the size asked for: requested=%v, moved=%d", w.requested, h.moved)
		}
		if got, want := w.Bounds(), (platform.Rect{X: 245, Y: 310, Width: 949, Height: 280}); got != want {
			t.Errorf("Bounds() = %v, want %v", got, want)
		}
	})

	t.Run("moved alone, not there", func(t *testing.T) {
		w, h := newWindow(platform.Rect{X: 245, Y: 624, Width: 400, Height: 300})
		w.xConfigured(true, 99)
		if w.requested == nil {
			t.Fatal("a notify from before the move ended the request")
		}
		w.xConfigured(true, 101)
		if w.requested != nil || h.moved != 1 {
			t.Fatalf("after the window manager's answer: requested=%v, moved=%d", w.requested, h.moved)
		}
		if got, want := w.Bounds(), (platform.Rect{X: 520, Y: 300, Width: 400, Height: 300}); got != want {
			t.Errorf("Bounds() = %v, want %v", got, want)
		}
	})

	t.Run("moved where asked", func(t *testing.T) {
		w, h := newWindow(platform.Rect{X: 245, Y: 624, Width: 400, Height: 300})
		originX, originY = 245, 624
		w.xConfigured(true, 100)
		if w.requested != nil || h.moved != 0 {
			t.Fatalf("requested=%v, moved=%d", w.requested, h.moved)
		}
	})

	t.Run("shown again", func(t *testing.T) {
		// A window shown again is placed by shownElsewhere, not taken
		// where the window manager put it.
		w, _ := newWindow(platform.Rect{X: 245, Y: 624, Width: 400, Height: 300})
		w.placeAgain, w.movedAgain = true, true
		w.placedAt = [][2]int32{{520, 300}}
		w.xConfigured(false, 101)
		if w.requested == nil {
			t.Fatal("a window shown again took the window manager's place")
		}
	})
}

func TestWindowCapabilitiesAndGestures(t *testing.T) {
	savedResizable, savedDeletable := gtkWindowGetResizable, gtkWindowGetDeletable
	savedIsMax, savedMax, savedUnmax := gtkWindowIsMaximized, gtkWindowMaximize, gtkWindowUnmaximize
	savedNative, savedSurface, savedBeginMove := gtkWidgetGetNative, gtkNativeGetSurface, gdkToplevelBeginMove
	t.Cleanup(func() {
		gtkWindowGetResizable, gtkWindowGetDeletable = savedResizable, savedDeletable
		gtkWindowIsMaximized, gtkWindowMaximize, gtkWindowUnmaximize = savedIsMax, savedMax, savedUnmax
		gtkWidgetGetNative, gtkNativeGetSurface, gdkToplevelBeginMove = savedNative, savedSurface, savedBeginMove
	})

	resizable, deletable, maximized := true, true, false
	var maximizes, unmaximizes, beginMoves int
	gtkWindowGetResizable = func(ptr) bool { return resizable }
	gtkWindowGetDeletable = func(ptr) bool { return deletable }
	gtkWindowIsMaximized = func(ptr) bool { return maximized }
	gtkWindowMaximize = func(ptr) { maximizes++; maximized = true }
	gtkWindowUnmaximize = func(ptr) { unmaximizes++; maximized = false }
	gtkWidgetGetNative = func(ptr) ptr { return 1 }
	gtkNativeGetSurface = func(ptr) ptr { return 1 }
	gdkToplevelBeginMove = func(ptr, ptr, int32, float64, float64, uint32) { beginMoves++ }

	newWin := func(o platform.WindowOptions) *window {
		return &window{
			b:           &Backend{},
			win:         1,
			opts:        &o,
			movable:     o.Movable,
			minimizable: o.Minimizable,
			maximizable: o.Maximizable,
		}
	}

	t.Run("title-bar double-click honors maximizable", func(t *testing.T) {
		maximizes, unmaximizes, resizable, maximized = 0, 0, true, false
		w := newWin(platform.WindowOptions{Frameless: true, Panel: true, Resizable: true, Movable: true, Closable: true})
		if w.IsMaximizable() || w.IsMinimizable() {
			t.Fatalf("panel capabilities = min:%v max:%v, want false false", w.IsMinimizable(), w.IsMaximizable())
		}
		w.TitleBarDoubleClicked()
		if maximizes != 0 || maximized {
			t.Fatalf("panel double-click maximized the window: maximizes=%d", maximizes)
		}

		// Enabling maximize allows double-click to maximize and then restore.
		w.SetMaximizable(true)
		if !w.IsMaximizable() {
			t.Fatal("SetMaximizable(true) did not take effect")
		}
		w.TitleBarDoubleClicked()
		if maximizes != 1 || !maximized {
			t.Fatalf("double-click did not maximize: maximizes=%d maximized=%v", maximizes, maximized)
		}
		w.TitleBarDoubleClicked()
		if unmaximizes != 1 || maximized {
			t.Fatalf("double-click did not unmaximize: unmaximizes=%d maximized=%v", unmaximizes, maximized)
		}

		// Runtime SetMaximizable(false) blocks double-click maximizing again.
		w.SetMaximizable(false)
		if w.IsMaximizable() {
			t.Fatal("SetMaximizable(false) did not take effect")
		}
		w.TitleBarDoubleClicked()
		if maximizes != 1 || maximized {
			t.Fatalf("double-click maximized after SetMaximizable(false): maximizes=%d", maximizes)
		}

		// Non-resizable windows are never maximizable even if maximizable is true.
		w.SetMaximizable(true)
		resizable = false
		if w.IsMaximizable() {
			t.Fatal("non-resizable window reported IsMaximizable() == true")
		}
		w.TitleBarDoubleClicked()
		if maximizes != 1 || maximized {
			t.Fatalf("double-click maximized a non-resizable window: maximizes=%d", maximizes)
		}
	})

	t.Run("StartDrag and checkDragStart honor movable", func(t *testing.T) {
		beginMoves, resizable = 0, true
		w := newWin(platform.WindowOptions{Frameless: true, Movable: false, Minimizable: true, Maximizable: true})
		w.press.hasPressed = true
		w.press.button = 1
		w.StartDrag()
		if w.dragPending || beginMoves != 0 {
			t.Fatalf("immovable frameless window started drag: pending=%v moves=%d", w.dragPending, beginMoves)
		}

		// Decorated immovable window also refuses immediate beginMove.
		decorated := newWin(platform.WindowOptions{Movable: false})
		decorated.press.hasPressed = true
		decorated.StartDrag()
		if beginMoves != 0 {
			t.Fatalf("immovable decorated window called beginMove: moves=%d", beginMoves)
		}

		// Enabling movable allows drag to arm and start after threshold.
		w.SetMovable(true)
		if !w.IsMovable() {
			t.Fatal("SetMovable(true) did not take effect")
		}
		w.StartDrag()
		if !w.dragPending {
			t.Fatal("movable frameless window did not arm dragPending")
		}
		// Disabling movable while a drag is pending cancels it.
		w.SetMovable(false)
		if w.dragPending {
			t.Fatal("SetMovable(false) did not cancel dragPending")
		}
		w.checkDragStart(50, 50, 1<<8)
		if beginMoves != 0 {
			t.Fatalf("checkDragStart moved after SetMovable(false): moves=%d", beginMoves)
		}

		// Re-enabling movable lets checkDragStart call beginMove.
		w.SetMovable(true)
		w.StartDrag()
		w.checkDragStart(50, 50, 1<<8)
		if beginMoves != 1 {
			t.Fatalf("checkDragStart beginMoves = %d, want 1", beginMoves)
		}
	})

	t.Run("popover capabilities are always false", func(t *testing.T) {
		resizable = true
		p := newWin(platform.WindowOptions{Movable: true, Minimizable: true, Maximizable: true})
		p.popover = true
		p.SetMovable(true)
		p.SetMinimizable(true)
		p.SetMaximizable(true)
		if p.IsMovable() || p.IsMinimizable() || p.IsMaximizable() {
			t.Fatalf("popover capabilities = move:%v min:%v max:%v, want all false",
				p.IsMovable(), p.IsMinimizable(), p.IsMaximizable())
		}
	})

	t.Run("motifFunctions reflects all five capabilities", func(t *testing.T) {
		resizable, deletable = true, true
		w := newWin(platform.WindowOptions{Resizable: true, Movable: true, Minimizable: true, Maximizable: true, Closable: true})
		if got := w.motifFunctions(); got != mwmFuncStandard {
			t.Fatalf("default motifFunctions = %#x, want %#x", got, mwmFuncStandard)
		}
		w.SetMovable(false)
		w.SetMinimizable(false)
		w.SetMaximizable(false)
		if got, want := w.motifFunctions(), uint64(mwmFuncResize|mwmFuncClose); got != want {
			t.Fatalf("disabled move/min/max motifFunctions = %#x, want %#x", got, want)
		}
		w.SetMovable(true)
		resizable = false
		deletable = false
		if got, want := w.motifFunctions(), uint64(mwmFuncMove); got != want {
			t.Fatalf("move-only motifFunctions = %#x, want %#x", got, want)
		}
	})
}

// Regression test for X11 initial show clearing w.requested before real
// _NET_FRAME_EXTENTS arrives (#4899), which caused StateKey windows to grow by
// the frame top height on every restart.
func TestX11InitialShowWaitsForFrameExtents(t *testing.T) {
	saved := []any{
		gtkWidgetGetVisible, gtkWidgetGetMapped, gtkWindowGetResizable,
		gtkWidgetGetWidth, gtkWidgetGetHeight, gtkWindowSetDefaultSize,
		gtkWidgetMeasure, gtkWidgetGetNative, gtkNativeGetSurface,
		gdkDisplayGetDefault, gtkWindowUnminimize,
	}
	savedXlib := xlib
	savedAtoms := xatoms
	t.Cleanup(func() {
		gtkWidgetGetVisible = saved[0].(func(ptr) bool)
		gtkWidgetGetMapped = saved[1].(func(ptr) bool)
		gtkWindowGetResizable = saved[2].(func(ptr) bool)
		gtkWidgetGetWidth = saved[3].(func(ptr) int32)
		gtkWidgetGetHeight = saved[4].(func(ptr) int32)
		gtkWindowSetDefaultSize = saved[5].(func(ptr, int32, int32))
		gtkWidgetMeasure = saved[6].(func(ptr, int32, int32, *int32, *int32, *int32, *int32))
		gtkWidgetGetNative = saved[7].(func(ptr) ptr)
		gtkNativeGetSurface = saved[8].(func(ptr) ptr)
		gdkDisplayGetDefault = saved[9].(func() ptr)
		gtkWindowUnminimize = saved[10].(func(ptr))
		xlib = savedXlib
		xatoms = savedAtoms
	})

	const (
		rootWin         = 1
		winXID          = 7
		atomFrameExtent = 100
		atomSupported   = 101
	)
	xatoms = map[string]uint64{
		"_NET_FRAME_EXTENTS": atomFrameExtent,
		"_NET_SUPPORTED":     atomSupported,
	}

	var (
		visible, mapped  bool
		width, height    int32
		originX, originY int32
		supported        []uint64
		frameExtents     []uint64
		defaultSizeCalls [][2]int32
		moveCalls        [][2]int32
		nextReqSerial    uint64 = 10
	)

	gtkWidgetGetVisible = func(ptr) bool { return visible }
	gtkWidgetGetMapped = func(ptr) bool { return mapped }
	gtkWindowGetResizable = func(ptr) bool { return true }
	gtkWidgetGetWidth = func(ptr) int32 { return width }
	gtkWidgetGetHeight = func(ptr) int32 { return height }
	gtkWindowSetDefaultSize = func(_ ptr, w, h int32) {
		defaultSizeCalls = append(defaultSizeCalls, [2]int32{w, h})
	}
	gtkWidgetMeasure = func(_ ptr, _ int32, _ int32, minOut, natOut, _, _ *int32) {
		if minOut != nil {
			*minOut = 1
		}
		if natOut != nil {
			*natOut = 1
		}
	}
	gtkWidgetGetNative = func(ptr) ptr { return 1 }
	gtkNativeGetSurface = func(ptr) ptr { return 1 }
	gdkDisplayGetDefault = func() ptr { return 0 } // X scale 1
	gtkWindowUnminimize = func(ptr) {}

	xlib.ok = true
	xlib.root = rootWin
	xlib.wmName = func(ptr) ptr { return 0 } // goStr(0) != "unknown"
	xlib.errorTrapPush = func(ptr) {}
	xlib.errorTrapPop = func(ptr) int32 { return 0 }
	xlib.free = func(ptr) int32 { return 0 }
	xlib.flush = func(ptr) int32 { return 0 }
	xlib.nextRequest = func(ptr) uint64 { nextReqSerial++; return nextReqSerial }
	xlib.moveWindow = func(_ ptr, _ uint64, x, y int32) int32 {
		moveCalls = append(moveCalls, [2]int32{x, y})
		return 1
	}
	xlib.translateCoordinates = func(_ ptr, _, _ uint64, _, _ int32, x, y *int32, _ *uint64) bool {
		*x, *y = originX, originY
		return true
	}
	xlib.getWindowProperty = func(_ ptr, win, prop uint64, _, _ int64, _ bool, _ uint64, _ *uint64, actualFormat *int32, nitems, _ *uint64, data *ptr) int32 {
		var vals []uint64
		switch {
		case win == rootWin && prop == atomSupported:
			vals = supported
		case win == winXID && prop == atomFrameExtent:
			vals = frameExtents
		}
		if len(vals) == 0 {
			return 1
		}
		*actualFormat = 32
		*nitems = uint64(len(vals))
		*data = ptr(unsafe.Pointer(&vals[0]))
		return 0
	}

	newWindow := func(opts platform.WindowOptions) *window {
		b := &Backend{onX11: true, x11ID: func(ptr) ptr { return winXID }}
		visible, mapped = false, false
		width, height = 800, 800
		originX, originY = 100, 100
		defaultSizeCalls = nil
		moveCalls = nil
		return &window{
			b:      b,
			h:      &movedHandler{},
			win:    1,
			box:    2,
			opts:   &opts,
			x:      100,
			y:      100,
			width:  800,
			height: 800,
		}
	}

	t.Run("waits through early layout and configures until _NET_FRAME_EXTENTS arrives", func(t *testing.T) {
		supported = []uint64{atomFrameExtent}
		frameExtents = nil
		w := newWindow(platform.WindowOptions{Resizable: true})
		w.willShow()
		visible, mapped = true, true

		// Early GTK layout at pre-reparent (100, 100) before WM frames window.
		w.laidOut()
		if w.requested == nil {
			t.Fatal("laidOut cleared requested before _NET_FRAME_EXTENTS arrived")
		}

		// Non-synthetic ConfigureNotify from applyX11Hints xMove before reparent.
		w.xConfigured(false, 1)
		if w.requested == nil {
			t.Fatal("non-synthetic ConfigureNotify cleared requested before _NET_FRAME_EXTENTS arrived")
		}

		// Synthetic ConfigureNotify after reparent (client at y=130) but before
		// _NET_FRAME_EXTENTS is written: must neither clear requested nor trigger
		// shownElsewhere.
		originX, originY = 100, 130
		w.xConfigured(true, 2)
		if w.requested == nil || w.movedAgain || len(moveCalls) != 0 {
			t.Fatalf("synthetic ConfigureNotify without _NET_FRAME_EXTENTS: requested=%v movedAgain=%v moves=%v",
				w.requested, w.movedAgain, moveCalls)
		}

		// Real _NET_FRAME_EXTENTS arrives (top=30): shrinks client height to 770.
		frameExtents = []uint64{0, 0, 30, 0}
		w.xConfigured(true, 0)
		if w.requested == nil {
			t.Fatal("xConfigured cleared requested before GTK shrunk to 800x770")
		}
		if len(defaultSizeCalls) != 1 || defaultSizeCalls[0] != [2]int32{800, 770} {
			t.Fatalf("gtkWindowSetDefaultSize calls = %v, want [[800 770]]", defaultSizeCalls)
		}
		if got, want := w.Bounds(), (platform.Rect{X: 100, Y: 100, Width: 800, Height: 800}); got != want {
			t.Fatalf("Bounds while resizing = %+v, want %+v", got, want)
		}

		// GTK lays out at the shrunk client size 800x770 -> request completes.
		width, height = 800, 770
		w.laidOut()
		if w.requested != nil {
			t.Fatalf("requested still pending after shrunk layout: %+v", *w.requested)
		}
		if got, want := w.Bounds(), (platform.Rect{X: 100, Y: 100, Width: 800, Height: 800}); got != want {
			t.Fatalf("final Bounds() = %+v, want %+v", got, want)
		}
	})

	t.Run("laidOut does not clear requested if server has new _NET_FRAME_EXTENTS before PropertyNotify", func(t *testing.T) {
		supported = []uint64{atomFrameExtent}
		frameExtents = nil
		w := newWindow(platform.WindowOptions{Resizable: true})
		w.willShow()
		visible, mapped = true, true

		// Synthetic ConfigureNotify arrives without _NET_FRAME_EXTENTS yet.
		originX, originY = 100, 130
		w.xConfigured(true, 2)
		if w.requested == nil {
			t.Fatal("expected requested to stay pending")
		}

		// WM writes _NET_FRAME_EXTENTS on the server, but GTK's laidOut runs
		// before PropertyNotify(_NET_FRAME_EXTENTS) is dispatched.
		frameExtents = []uint64{0, 0, 30, 0}
		w.laidOut()
		if w.requested == nil {
			t.Fatal("laidOut cleared requested when frame extents differed from requestFrame")
		}

		// PropertyNotify(_NET_FRAME_EXTENTS) arrives and shrinks to 800x770.
		w.xConfigured(true, 0)
		if len(defaultSizeCalls) != 1 || defaultSizeCalls[0] != [2]int32{800, 770} {
			t.Fatalf("gtkWindowSetDefaultSize calls = %v, want [[800 770]]", defaultSizeCalls)
		}
		width, height = 800, 770
		w.laidOut()
		if w.requested != nil {
			t.Fatalf("requested still pending after shrunk layout: %+v", *w.requested)
		}
		if got, want := w.Bounds(), (platform.Rect{X: 100, Y: 100, Width: 800, Height: 800}); got != want {
			t.Fatalf("final Bounds() = %+v, want %+v", got, want)
		}
	})

	t.Run("_NET_FRAME_EXTENTS before first layout retries shrink on first layout", func(t *testing.T) {
		supported = []uint64{atomFrameExtent}
		frameExtents = []uint64{0, 0, 30, 0}
		w := newWindow(platform.WindowOptions{Resizable: true})
		w.willShow()
		visible, mapped = true, true
		// GTK has not laid out the window yet.
		width, height = 0, 0
		originX, originY = 100, 130

		w.xConfigured(true, 0)
		if !w.relayout {
			t.Fatal("expected relayout to be armed when frame shrink happens before first layout")
		}
		if len(defaultSizeCalls) != 1 || defaultSizeCalls[0] != [2]int32{800, 770} {
			t.Fatalf("gtkWindowSetDefaultSize calls = %v, want [[800 770]]", defaultSizeCalls)
		}

		// GTK's first layout drops the pre-layout default size and reports 800x800:
		// relayout re-requests 800x770.
		width, height = 800, 800
		w.laidOut()
		if w.requested == nil {
			t.Fatal("first layout at stale 800x800 cleared requested")
		}
		if len(defaultSizeCalls) != 2 || defaultSizeCalls[1] != [2]int32{800, 770} {
			t.Fatalf("gtkWindowSetDefaultSize calls after relayout = %v, want second call [800 770]", defaultSizeCalls)
		}

		width, height = 800, 770
		w.laidOut()
		if w.requested != nil {
			t.Fatalf("requested still pending after 800x770 layout: %+v", *w.requested)
		}
		if got, want := w.Bounds(), (platform.Rect{X: 100, Y: 100, Width: 800, Height: 800}); got != want {
			t.Fatalf("final Bounds() = %+v, want %+v", got, want)
		}
	})

	t.Run("UseContentSize keeps client size when _NET_FRAME_EXTENTS arrives", func(t *testing.T) {
		supported = []uint64{atomFrameExtent}
		frameExtents = nil
		w := newWindow(platform.WindowOptions{Resizable: true, UseContentSize: true})
		w.willShow()
		visible, mapped = true, true

		w.laidOut()
		if w.requested == nil {
			t.Fatal("laidOut cleared requested before _NET_FRAME_EXTENTS arrived")
		}

		originX, originY = 100, 130
		frameExtents = []uint64{0, 0, 30, 0}
		w.xConfigured(true, 0)
		if len(defaultSizeCalls) != 0 {
			t.Fatalf("UseContentSize unexpectedly resized client: %v", defaultSizeCalls)
		}
		if w.requested != nil {
			t.Fatalf("requested still pending after _NET_FRAME_EXTENTS with UseContentSize: %+v", *w.requested)
		}
		if got, want := w.Bounds(), (platform.Rect{X: 100, Y: 100, Width: 800, Height: 830}); got != want {
			t.Fatalf("Bounds() = %+v, want %+v", got, want)
		}
	})

	t.Run("WM without _NET_FRAME_EXTENTS support completes on layout", func(t *testing.T) {
		supported = nil
		frameExtents = nil
		w := newWindow(platform.WindowOptions{Resizable: true})
		w.willShow()
		visible, mapped = true, true

		w.laidOut()
		if w.requested != nil {
			t.Fatalf("requested stalled on WM without _NET_FRAME_EXTENTS: %+v", *w.requested)
		}
	})

	t.Run("frameless window does not wait for _NET_FRAME_EXTENTS", func(t *testing.T) {
		supported = []uint64{atomFrameExtent}
		frameExtents = nil
		w := newWindow(platform.WindowOptions{Resizable: true, Frameless: true})
		w.willShow()
		visible, mapped = true, true

		w.laidOut()
		if w.requested != nil {
			t.Fatalf("frameless window stalled waiting for _NET_FRAME_EXTENTS: %+v", *w.requested)
		}
	})
}

// Regression test for #5043: GTK 4's gtk_window_minimize sets its internal
// minimize_initially flag even on an already-mapped window and never clears it
// on map, unmap or present, so hiding and re-showing a once-minimized window
// would send xdg_toplevel.set_minimized again. Hiding and showing an unmapped
// GtkWindow must clear that flag via gtk_window_unminimize while unmapped.
func TestHideAndShowClearInitialMinimize(t *testing.T) {
	savedVisible := gtkWidgetGetVisible
	savedSetVisible := gtkWidgetSetVisible
	savedPresent := gtkWindowPresent
	savedMinimize := gtkWindowMinimize
	savedUnminimize := gtkWindowUnminimize
	savedNative := gtkWidgetGetNative
	savedPopdown := gtkPopoverPopdown
	savedPopup := gtkPopoverPopup
	savedAutohide := gtkPopoverSetAutohide
	savedGetAutohide := gtkPopoverGetAutohide
	t.Cleanup(func() {
		gtkWidgetGetVisible = savedVisible
		gtkWidgetSetVisible = savedSetVisible
		gtkWindowPresent = savedPresent
		gtkWindowMinimize = savedMinimize
		gtkWindowUnminimize = savedUnminimize
		gtkWidgetGetNative = savedNative
		gtkPopoverPopdown = savedPopdown
		gtkPopoverPopup = savedPopup
		gtkPopoverSetAutohide = savedAutohide
		gtkPopoverGetAutohide = savedGetAutohide
	})

	type winState struct {
		visible           bool
		minimizeInitially bool
		mappedMinimized   int
		unminimizeCalls   int
		popover           bool
	}
	states := map[ptr]*winState{}
	stateOf := func(p ptr) *winState {
		s := states[p]
		if s == nil {
			t.Fatalf("unknown widget ptr %d", p)
		}
		return s
	}

	gtkWidgetGetVisible = func(p ptr) bool { return stateOf(p).visible }
	gtkWidgetSetVisible = func(p ptr, v bool) {
		s := stateOf(p)
		wasVisible := s.visible
		s.visible = v
		if !wasVisible && v && s.minimizeInitially {
			s.mappedMinimized++
		}
	}
	gtkWindowPresent = func(p ptr) {
		s := stateOf(p)
		if !s.visible {
			gtkWidgetSetVisible(p, true)
		}
	}
	gtkWindowMinimize = func(p ptr) {
		s := stateOf(p)
		if s.popover {
			t.Fatal("gtk_window_minimize called on popover")
		}
		// Matches GTK 4's gtk_window_minimize: sets minimize_initially even
		// when the window is already visible/mapped.
		s.minimizeInitially = true
	}
	gtkWindowUnminimize = func(p ptr) {
		s := stateOf(p)
		if s.popover {
			t.Fatal("gtk_window_unminimize called on popover")
		}
		if s.visible {
			t.Fatal("clearInitialMinimize called gtk_window_unminimize while window was visible")
		}
		s.unminimizeCalls++
		s.minimizeInitially = false
	}
	gtkWidgetGetNative = func(ptr) ptr { return 0 }
	gtkPopoverPopdown = func(p ptr) { stateOf(p).visible = false }
	gtkPopoverPopup = func(p ptr) { stateOf(p).visible = true }
	gtkPopoverSetAutohide = func(ptr, bool) {}
	gtkPopoverGetAutohide = func(ptr) bool { return false }

	newWin := func(id ptr, opts platform.WindowOptions, popover bool) (*window, *winState) {
		s := &winState{visible: true, popover: popover}
		states[id] = s
		b := &Backend{windows: map[int]*window{}}
		w := &window{
			b:       b,
			id:      int(id),
			win:     id,
			opts:    &opts,
			popover: popover,
		}
		if opts.Flyout != nil {
			w.flyout = *opts.Flyout
		}
		b.windows[w.id] = w
		return w, s
	}

	for _, tc := range []struct {
		name   string
		reopen func(w *window)
	}{
		{"Show", func(w *window) { w.Show() }},
		{"Focus", func(w *window) { w.Focus() }},
		{"ShowInactive", func(w *window) { w.ShowInactive() }},
		{"App.Unhide", func(w *window) { appController{w.b}.Unhide() }},
	} {
		t.Run("Minimize_Show_Hide_"+tc.name, func(t *testing.T) {
			w, s := newWin(1, platform.WindowOptions{Focusable: true}, false)
			w.Minimize()
			if !s.minimizeInitially {
				t.Fatal("expected minimize_initially to be set after Minimize")
			}
			// Re-activating while still visible does not call gtk_window_unminimize.
			w.Show()
			if s.unminimizeCalls != 0 {
				t.Fatalf("Show on visible window called gtk_window_unminimize %d times", s.unminimizeCalls)
			}
			w.Hide()
			if s.visible || s.minimizeInitially {
				t.Fatalf("after Hide: visible=%v minimizeInitially=%v, want false false", s.visible, s.minimizeInitially)
			}
			tc.reopen(w)
			if !s.visible || s.mappedMinimized != 0 {
				t.Fatalf("after %s: visible=%v mappedMinimized=%d, want true 0", tc.name, s.visible, s.mappedMinimized)
			}
		})

		t.Run("Minimize_WhileHidden_"+tc.name, func(t *testing.T) {
			w, s := newWin(2, platform.WindowOptions{Focusable: true}, false)
			w.Hide()
			w.Minimize()
			if !s.minimizeInitially {
				t.Fatal("expected minimize_initially to be set")
			}
			tc.reopen(w)
			if !s.visible || s.minimizeInitially || s.mappedMinimized != 0 {
				t.Fatalf("after %s: visible=%v minimizeInitially=%v mappedMinimized=%d",
					tc.name, s.visible, s.minimizeInitially, s.mappedMinimized)
			}
		})
	}

	t.Run("App.Hide clears minimize_initially and skips popovers and closed windows", func(t *testing.T) {
		b := &Backend{windows: map[int]*window{}}
		topState := &winState{visible: true, minimizeInitially: true}
		popState := &winState{visible: true, popover: true}
		closedState := &winState{visible: false, minimizeInitially: true}
		states[10] = topState
		states[11] = popState
		states[12] = closedState
		b.windows[10] = &window{b: b, id: 10, win: 10, opts: &platform.WindowOptions{Focusable: true}}
		b.windows[11] = &window{b: b, id: 11, win: 11, opts: &platform.WindowOptions{}, popover: true}
		b.windows[12] = &window{b: b, id: 12, win: 12, opts: &platform.WindowOptions{}, closed: true}

		appController{b}.Hide()
		if topState.visible || topState.minimizeInitially {
			t.Fatalf("toplevel after App.Hide: visible=%v minimizeInitially=%v", topState.visible, topState.minimizeInitially)
		}
		if popState.visible || popState.unminimizeCalls != 0 {
			t.Fatalf("popover after App.Hide: visible=%v unminimizeCalls=%d", popState.visible, popState.unminimizeCalls)
		}
		if closedState.unminimizeCalls != 0 {
			t.Fatalf("closed window after App.Hide: unminimizeCalls=%d", closedState.unminimizeCalls)
		}

		appController{b}.Unhide()
		if !topState.visible || topState.mappedMinimized != 0 {
			t.Fatalf("toplevel after App.Unhide: visible=%v mappedMinimized=%d", topState.visible, topState.mappedMinimized)
		}
	})

	t.Run("tray flyout clears minimize_initially while popover does not", func(t *testing.T) {
		trayWin, trayState := newWin(20, platform.WindowOptions{Flyout: &platform.Flyout{Focusable: true}}, false)
		trayWin.Minimize()
		trayWin.Hide()
		if trayState.visible || trayState.minimizeInitially {
			t.Fatalf("tray flyout after Hide: visible=%v minimizeInitially=%v", trayState.visible, trayState.minimizeInitially)
		}
		trayWin.Show()
		if !trayState.visible || trayState.mappedMinimized != 0 {
			t.Fatalf("tray flyout after Show: visible=%v mappedMinimized=%d", trayState.visible, trayState.mappedMinimized)
		}

		popWin, popState := newWin(21, platform.WindowOptions{Flyout: &platform.Flyout{Focusable: true}}, true)
		popWin.Hide()
		popWin.Show()
		if popState.unminimizeCalls != 0 {
			t.Fatalf("popover flyout called gtk_window_unminimize %d times", popState.unminimizeCalls)
		}
	})
}
