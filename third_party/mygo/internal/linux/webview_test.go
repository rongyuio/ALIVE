//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestWebViewAt checks where the surface passes the pointer through to the
// web views under it (its contains): over what shows of a page, the last
// placed on top, but where native UI covers it or a rounded corner cuts it
// off, and never over a closed web view.
func TestWebViewAt(t *testing.T) {
	under, over, closed := &window{}, &window{}, &window{closed: true}
	s := &surface{placed: []platform.WebViewPlacement{
		{
			WebView: under,
			Frame:   platform.RectF{X: 10, Y: 20, W: 60, H: 40},
			// Partly scrolled out: the clip is what shows of the frame.
			Clip:   platform.RectF{X: 10.5, Y: 20, W: 59.5, H: 40},
			Covers: []platform.RectF{{X: 30.5, Y: 30, W: 10, H: 5}},
		},
		{
			// A page 120 by 80 shown at half its size, its corners rounded
			// by 20 of its DIPs but the bottom-left one.
			WebView: over,
			Frame:   platform.RectF{X: 60, Y: 20, W: 60, H: 40}, Clip: platform.RectF{X: 60, Y: 20, W: 60, H: 40},
			Width: 120, Height: 80, Radii: [4]float64{20, 20, 20, 0},
		},
		{WebView: closed, Frame: platform.RectF{X: 0, Y: 70, W: 10, H: 10}, Clip: platform.RectF{X: 0, Y: 70, W: 10, H: 10}},
	}}
	for _, c := range []struct {
		x, y float64
		want *window
	}{
		{0, 0, nil},         // the content around the pages
		{10.2, 30, nil},     // scrolled out
		{11, 30, under},     // the page
		{35, 34, nil},       // a cover over it
		{41, 34, under},     // past the cover
		{60.5, 20.5, under}, // cut off by the top-left corner of the page on top
		{65, 25, over},      // inside its curve, over the page under it
		{60.5, 59.5, over},  // the bottom-left corner is square
		{119.5, 59.5, nil},  // the bottom-right is round
		{5, 75, nil},        // a closed web view
	} {
		if got := s.webViewAt(c.x, c.y); got != c.want {
			t.Errorf("webViewAt(%v, %v) = %p, want %p", c.x, c.y, got, c.want)
		}
	}
}

// TestPlaceWebViewsShowsBeforeSizing checks that placeWebViews makes a hidden
// clip visible before calling gtk_widget_set_size_request: GTK ignores resize
// queues on hidden widgets, which otherwise leaves the clip at its old size.
func TestPlaceWebViewsShowsBeforeSizing(t *testing.T) {
	savedGetVisible := gtkWidgetGetVisible
	savedSetVisible := gtkWidgetSetVisible
	savedFixedMove := gtkFixedMove
	savedSizeRequest := gtkWidgetSetSizeRequest
	savedOpacity := gtkWidgetSetOpacity
	savedQueueDraw := gtkWidgetQueueDraw
	t.Cleanup(func() {
		gtkWidgetGetVisible = savedGetVisible
		gtkWidgetSetVisible = savedSetVisible
		gtkFixedMove = savedFixedMove
		gtkWidgetSetSizeRequest = savedSizeRequest
		gtkWidgetSetOpacity = savedOpacity
		gtkWidgetQueueDraw = savedQueueDraw
	})

	visible := false
	var sizedWhileHidden bool
	var gotW, gotH int32
	gtkWidgetGetVisible = func(ptr) bool { return visible }
	gtkWidgetSetVisible = func(_ ptr, v bool) { visible = v }
	gtkFixedMove = func(ptr, ptr, float64, float64) {}
	gtkWidgetSetSizeRequest = func(_ ptr, w, h int32) {
		if !visible {
			sizedWhileHidden = true
		}
		gotW, gotH = w, h
	}
	gtkWidgetSetOpacity = func(ptr, float64) {}
	gtkWidgetQueueDraw = func(ptr) {}

	host := &window{}
	v := &window{host: host, clip: 1, web: 2}
	host.webViews = []*window{v}
	s := &surface{
		w:    host,
		web:  3,
		area: 4,
		placed: []platform.WebViewPlacement{{
			WebView: v,
			Frame:   platform.RectF{X: 20, Y: 20, W: 800, H: 600},
			Clip:    platform.RectF{X: 20, Y: 20, W: 800, H: 600},
			Opacity: 1,
		}},
	}
	s.placeWebViews()
	if !visible {
		t.Error("clip was not shown")
	}
	if sizedWhileHidden {
		t.Error("gtk_widget_set_size_request was called while clip was still hidden")
	}
	if gotW != 800 || gotH != 600 {
		t.Errorf("size request = %dx%d, want 800x600", gotW, gotH)
	}
}

// TestMakeLayersWithoutOffload checks that makeLayers detaches s.area from
// its parent (either the window's box or a hidden title bar's overlay)
// before adding it to s.layers when GTK has no GtkGraphicsOffload (< 4.14):
// gtk_overlay_add_overlay rejects a child that still has a parent.
func TestMakeLayersWithoutOffload(t *testing.T) {
	origGetParent := gtkWidgetGetParent
	origHasFocus := gtkWidgetHasFocus
	origOverlayNew := gtkOverlayNew
	origSetVexpand := gtkWidgetSetVexpand
	origSetHexpand := gtkWidgetSetHexpand
	origOverlaySetChild := gtkOverlaySetChild
	origBoxNew := gtkBoxNew
	origFixedNew := gtkFixedNew
	origOverlayAddOverlay := gtkOverlayAddOverlay
	origOverlaySetClip := gtkOverlaySetClipOverlay
	origRef := gObjectRef
	origUnref := gObjectUnref
	origBoxInsertAfter := gtkBoxInsertChildAfter
	origBoxRemove := gtkBoxRemove
	origGrabFocus := gtkWidgetGrabFocus
	t.Cleanup(func() {
		gtkWidgetGetParent = origGetParent
		gtkWidgetHasFocus = origHasFocus
		gtkOverlayNew = origOverlayNew
		gtkWidgetSetVexpand = origSetVexpand
		gtkWidgetSetHexpand = origSetHexpand
		gtkOverlaySetChild = origOverlaySetChild
		gtkBoxNew = origBoxNew
		gtkFixedNew = origFixedNew
		gtkOverlayAddOverlay = origOverlayAddOverlay
		gtkOverlaySetClipOverlay = origOverlaySetClip
		gObjectRef = origRef
		gObjectUnref = origUnref
		gtkBoxInsertChildAfter = origBoxInsertAfter
		gtkBoxRemove = origBoxRemove
		gtkWidgetGrabFocus = origGrabFocus
	})

	for _, tc := range []struct {
		name      string
		inOverlay bool
	}{
		{"box parent", false},
		{"titlebar overlay parent", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const (
				areaPtr    ptr = 0x100
				boxPtr     ptr = 0x200
				tbOverlay  ptr = 0x300
				layersPtr  ptr = 0x400
				fixedPtr   ptr = 0x500
				emptyBox   ptr = 0x600
			)
			parentOf := map[ptr]ptr{}
			if tc.inOverlay {
				parentOf[areaPtr] = tbOverlay
			} else {
				parentOf[areaPtr] = boxPtr
			}
			refs := map[ptr]int{areaPtr: 1}
			var addedArea bool

			gtkWidgetGetParent = func(w ptr) ptr { return parentOf[w] }
			gtkWidgetHasFocus = func(ptr) bool { return false }
			gtkOverlayNew = func() ptr { return layersPtr }
			gtkWidgetSetVexpand = func(ptr, bool) {}
			gtkWidgetSetHexpand = func(ptr, bool) {}
			gtkBoxNew = func(int32, int32) ptr { return emptyBox }
			gtkFixedNew = func() ptr { return fixedPtr }
			gtkOverlaySetClipOverlay = func(ptr, ptr, bool) {}
			gtkWidgetGrabFocus = func(ptr) bool { return true }
			gObjectRef = func(o ptr) ptr {
				refs[o]++
				return o
			}
			gObjectUnref = func(o ptr) {
				refs[o]--
				if refs[o] < 0 {
					t.Fatalf("unref below zero for %#x", o)
				}
			}
			gtkBoxInsertChildAfter = func(box, child, sibling ptr) {
				if sibling == areaPtr && parentOf[areaPtr] != box {
					t.Fatalf("box insert sibling %#x is not in box %#x", sibling, box)
				}
				parentOf[child] = box
			}
			gtkBoxRemove = func(box, child ptr) {
				if parentOf[child] != box {
					t.Fatalf("box remove child %#x not in box %#x", child, box)
				}
				delete(parentOf, child)
				refs[child]--
			}
			gtkOverlaySetChild = func(overlay, child ptr) {
				for w, p := range parentOf {
					if p == overlay && w == areaPtr {
						delete(parentOf, w)
						refs[w]--
					}
				}
				if child != 0 {
					parentOf[child] = overlay
				}
			}
			gtkOverlayAddOverlay = func(overlay, child ptr) {
				if child == areaPtr {
					if p := parentOf[child]; p != 0 {
						t.Fatalf("s.area still has parent %#x when added to s.layers", p)
					}
					if refs[child] <= 0 {
						t.Fatalf("s.area was freed before adding to s.layers (refs=%d)", refs[child])
					}
					addedArea = true
				}
				parentOf[child] = overlay
				refs[child]++
			}

			s := &surface{w: &window{box: boxPtr}, area: areaPtr}
			s.makeLayers()
			if !addedArea {
				t.Fatal("s.area was not added to s.layers")
			}
			if parentOf[areaPtr] != layersPtr {
				t.Fatalf("s.area parent = %#x, want %#x", parentOf[areaPtr], layersPtr)
			}
			if refs[areaPtr] != 1 {
				t.Fatalf("s.area final refcount = %d, want 1", refs[areaPtr])
			}
		})
	}
}

// TestTabOutSwallowsDuplicateTabPress checks that tabOut swallows only the
// exact duplicate Tab press GTK before 4.14 delivers to the newly focused
// surface, while letting a later Tab, a Shift+Tab in the opposite direction,
// or any other key reach the surface normally.
func TestTabOutSwallowsDuplicateTabPress(t *testing.T) {
	origKeyval := gdkKeyEventGetKeyval
	origKeycode := gdkKeyEventGetKeycode
	origMods := gdkEventGetModifierState
	origTime := gdkEventGetTime
	origGrab := gtkWidgetGrabFocus
	origIdle := gIdleAddFull
	t.Cleanup(func() {
		gdkKeyEventGetKeyval = origKeyval
		gdkKeyEventGetKeycode = origKeycode
		gdkEventGetModifierState = origMods
		gdkEventGetTime = origTime
		gtkWidgetGrabFocus = origGrab
		gIdleAddFull = origIdle
	})

	type fakeKey struct {
		keyval, keycode, state, time uint32
	}
	events := map[ptr]fakeKey{}
	gdkKeyEventGetKeyval = func(e ptr) uint32 { return events[e].keyval }
	gdkKeyEventGetKeycode = func(e ptr) uint32 { return events[e].keycode }
	gdkEventGetModifierState = func(e ptr) uint32 { return events[e].state }
	gdkEventGetTime = func(e ptr) uint32 { return events[e].time }
	gtkWidgetGrabFocus = func(ptr) bool { return true }
	var idlePriority int32
	gIdleAddFull = func(prio int32, fn, data, notify ptr) uint32 {
		idlePriority = prio
		return 1
	}

	var got []platform.SurfaceEvent
	host := &window{id: 1, h: surfaceRecorder{fn: func(ev platform.SurfaceEvent) bool {
		got = append(got, ev)
		return true
	}}}
	s := &surface{w: host, area: 0x10}
	host.surface = s
	wv := &window{id: 2, host: host}

	// Forward Tab on web view triggers tabOut: exact duplicate press is swallowed.
	events[1] = fakeKey{keyval: 0xff09, keycode: 23, state: 0, time: 500}
	wv.lastTabTime, wv.lastTabKeycode, wv.hasLastTab = 500, 23, true
	wv.tabOut(false)
	if idlePriority != 200 {
		t.Fatalf("tabOut idle priority = %d, want 200 (G_PRIORITY_DEFAULT_IDLE)", idlePriority)
	}
	if !s.keyEvent(gdkKeyPress, 1) {
		t.Fatal("duplicate Tab press was not swallowed")
	}
	if len(got) != 1 || got[0].Kind != platform.WebViewTabOut {
		t.Fatalf("events after duplicate Tab = %+v, want only WebViewTabOut", got)
	}

	// A subsequent real Shift+Tab (opposite direction / newer timestamp) is not swallowed.
	got = nil
	events[2] = fakeKey{keyval: 0xfe20, keycode: 23, state: 1, time: 510}
	wv.lastTabTime, wv.lastTabKeycode, wv.hasLastTab = 500, 23, true
	wv.tabOut(false)
	s.keyEvent(gdkKeyPress, 2)
	if len(got) != 2 || got[1].Kind != platform.KeyPressed || got[1].Key != platform.KeyTab {
		t.Fatalf("real Shift+Tab was not delivered: %+v", got)
	}
	if s.swallowTab.active {
		t.Fatal("swallowTab remained active after non-matching key press")
	}

	// Backward Shift+Tab duplicate press (ISO_Left_Tab) is swallowed too.
	got = nil
	events[3] = fakeKey{keyval: 0xfe20, keycode: 23, state: 1, time: 600}
	wv.lastTabTime, wv.lastTabKeycode, wv.hasLastTab = 600, 23, true
	wv.tabOut(true)
	if !s.keyEvent(gdkKeyPress, 3) {
		t.Fatal("duplicate Shift+Tab press was not swallowed")
	}
	if len(got) != 1 || got[0].Kind != platform.WebViewTabOut || got[0].Mods != platform.ModShift {
		t.Fatalf("events after duplicate Shift+Tab = %+v, want only WebViewTabOut+Shift", got)
	}
}

type surfaceRecorder struct {
	platform.WindowHandler
	fn func(platform.SurfaceEvent) bool
}

func (r surfaceRecorder) SurfaceEvent(ev platform.SurfaceEvent) bool { return r.fn(ev) }
