//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// TestDMTracker feeds the tracker of a DirectManipulation viewport what
// Windows tells of a touchpad's gestures: a scroll follows the content's
// moves, goes on as momentum once the fingers leave, and ends with the
// content put back; fingers landing during the inertia begin a new
// scroll; a pinch stays one to its end; a transform that did not change,
// or a scale of 0, sends nothing. A scroll of the fingers begins with its
// first move and ends as they leave, or as it turns into a pinch.
func TestDMTracker(t *testing.T) {
	type want struct {
		g          dmGesture
		phase      platform.ScrollPhase
		dx, dy, by float32
	}
	const (
		none    = platform.ScrollNoPhase
		began   = platform.ScrollBegan
		moved   = platform.ScrollMoved
		ended   = platform.ScrollEnded
		enabled = 1
	)
	tr := newDMTracker()
	content := func(scale, x, y float32, w want) {
		t.Helper()
		g, phase, dx, dy, by := tr.content(scale, x, y)
		if g != w.g || phase != w.phase || dx != w.dx || dy != w.dy || by != w.by {
			t.Errorf("content(%v, %v, %v) = %v, %v, %v, %v, %v, want %+v", scale, x, y, g, phase, dx, dy, by, w)
		}
	}
	status := func(current, previous int32, reset, ended bool) {
		t.Helper()
		if r, e := tr.status(current, previous); r != reset || e != ended {
			t.Errorf("status(%d, %d) resets %v and ends %v, want %v and %v", current, previous, r, e, reset, ended)
		}
	}

	// A scroll, then its inertia, then its end.
	status(dmRunning, enabled, false, false)
	content(1, 0, -10, want{dmScroll, began, 0, -10, 1})
	content(1, 0, -10, want{dmIdle, none, 0, 0, 1}) // unchanged
	content(1, 2, -25, want{dmScroll, moved, 2, -15, 1})
	status(dmInertia, dmRunning, false, true) // the fingers left
	content(1, 2, -40, want{dmFling, none, 0, -15, 1})
	status(dmReady, dmInertia, true, false)
	status(dmReady, dmReady, false, false)
	// Put back, the content starts from 0 again.
	content(1, 0, 5, want{dmScroll, began, 0, 5, 1})
	// Fingers land during the inertia: a new scroll.
	status(dmRunning, enabled, false, false)
	status(dmInertia, dmRunning, false, true)
	content(1, 0, 20, want{dmFling, none, 0, 15, 1})
	status(dmRunning, dmInertia, false, false)
	content(1, 0, 22, want{dmScroll, began, 0, 2, 1})
	status(dmReady, dmRunning, true, true) // left without inertia
	// A ready viewport not moved has nothing to put back, nor fingers
	// that did not scroll a scroll to end.
	status(dmRunning, dmReady, false, false)
	status(dmReady, dmRunning, false, false)

	// A pinch, which may begin as a scroll, which ends, and does not go
	// on as momentum.
	status(dmRunning, dmReady, false, false)
	content(1, 1, 1, want{dmScroll, began, 1, 1, 1})
	content(2, 1, 1, want{dmPinch, ended, 0, 0, 2})
	content(3, 1, 1, want{dmPinch, none, 0, 0, 1.5})
	content(3, 1, 1, want{dmIdle, none, 0, 0, 1})
	status(dmInertia, dmRunning, false, false)
	content(3, 1, 3, want{dmPinch, none, 0, 2, 1})
	content(0, 1, 9, want{dmIdle, none, 0, 0, 1}) // scale 0
	status(dmReady, dmInertia, true, false)
	content(1, 0, 1, want{dmScroll, began, 0, 1, 1})
}

// TestDMViewportTimer runs the timer that updates a viewport's content
// through the lifetime of a touchpad's gesture: a contact arms it, ticks
// that come while it runs re-arm it not, the gesture's inertia keeps it,
// and its end, or the window's destruction, stops it, so that a window
// that settled arms no timer. WM_TIMER drives the updates on the main
// thread: a goroutine's ticker stalled there after Modern Standby, its
// updates bunched at the gesture's end (#4386).
func TestDMViewportTimer(t *testing.T) {
	runtime.LockOSThread() // the timer runs on the thread that owns its window
	defer runtime.UnlockOSThread()
	registerClasses()
	registerSurfaceClass()
	hwnd := createWindow(0, windowClass, "test", wsOverlappedWindow|wsClipChildren, 0, 0, 300, 200, 0)
	if hwnd == 0 {
		t.Fatal("createWindow failed")
	}
	defer procDestroyWindow.Call(hwnd)
	w := &window{b: &Backend{}, h: &recordingWindowHandler{}, hwnd: hwnd}
	s := &surface{w: w, hwnd: createWindow(0, surfaceClass, "", wsChild|wsVisible|wsClipSiblings, 0, 0, 0, 0, hwnd)}
	if s.hwnd == 0 {
		t.Fatal("createWindow of the surface failed")
	}
	defer procDestroyWindow.Call(s.hwnd)

	// The update manager, which counts the updates WM_TIMER drives; its
	// Release lets close let go of it.
	var updates int
	var vtbl [dmUpdate + 1]uintptr
	vtbl[2] = syscall.NewCallback(func(this uintptr) uintptr { return sOK })
	vtbl[dmUpdate] = syscall.NewCallback(func(this, wait uintptr) uintptr {
		updates++
		return sOK
	})
	update := &vtbl[0]
	var pinner runtime.Pinner
	pinner.Pin(&vtbl[0])
	pinner.Pin(&update)
	defer pinner.Unpin()
	d := &dmViewport{s: s, update: uintptr(unsafe.Pointer(&update)), tracker: newDMTracker()}
	s.dm = d
	armed := func() bool {
		// KillTimer takes the timer and tells whether one was armed.
		r, _, _ := procKillTimer.Call(s.hwnd, timerDManip)
		return r != 0
	}

	// A viewport that is idle arms no timer.
	d.tick()
	if armed() {
		t.Fatal("tick armed a timer while the viewport was idle")
	}

	// A contact arms it, and ticks that come while it runs re-arm it not.
	d.interacting = true
	d.tick()
	if !armed() {
		t.Fatal("tick armed no timer while a contact was on the touchpad")
	}
	d.tick()
	if armed() {
		t.Fatal("tick re-armed a timer that was already armed")
	}

	d.interacting = false
	d.tick()
	if d.ticking || armed() {
		t.Error("the timer stayed armed after the contact left")
	}

	d.statusChanged(dmRunning, dmReady)
	d.statusChanged(dmInertia, dmRunning)
	if !d.ticking {
		t.Error("the timer stopped during inertia")
	}
	d.statusChanged(dmReady, dmInertia)
	if armed() {
		t.Error("the timer stayed armed after the gesture and its inertia ended")
	}

	d.statusChanged(dmRunning, dmReady)
	if res, handled := s.message(s.hwnd, wmTimer, timerDManip, 0); !handled || res != 0 {
		t.Fatalf("WM_TIMER = (%d, %v), want (0, true)", res, handled)
	}
	if updates != 1 {
		t.Errorf("WM_TIMER ran %d updates, want 1", updates)
	}
	if _, handled := s.message(s.hwnd, wmTimer, timerDManip, 0); !handled || updates != 2 {
		t.Fatalf("a second WM_TIMER ran %d updates, want 2", updates)
	}

	d.close()
	if armed() {
		t.Error("the timer stayed armed after the window was destroyed")
	}
}
