//go:build darwin && !ios

package darwin

import (
	"runtime"
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/platform"
)

type titleBarEventHandler struct {
	platform.WindowHandler
	events []string
}

func (h *titleBarEventHandler) TitleBarChanged()   { h.events = append(h.events, "titleBar") }
func (h *titleBarEventHandler) Resized()           { h.events = append(h.events, "resized") }
func (h *titleBarEventHandler) EnteredFullScreen() { h.events = append(h.events, "entered") }
func (h *titleBarEventHandler) LeftFullScreen()    { h.events = append(h.events, "left") }

var testTitleBarStyleMask uint

// TestTitleBarFullScreenSync checks that windowDidResize: reports
// TitleBarChanged before Resized when a hidden-title-bar window enters or
// leaves full screen, stays quiet on ordinary resizes, and keeps its tracked
// state in sync when a transition finishes without resizing or fails.
func TestTitleBarFullScreenSync(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	load()
	if !hasClass("MyGoWindowDelegate") {
		registerWindowClasses()
	}
	if objc.GetClass("MyGoTestTitleBarWindow") == 0 {
		classDef("MyGoTestTitleBarWindow", "NSObject", nil, []objc.MethodDef{
			method("styleMask", func(self id, _ objc.SEL) uint { return testTitleBarStyleMask }),
			method("isZoomed", func(self id, _ objc.SEL) bool { return false }),
		})
	}

	b := New()
	previous := theBackend
	theBackend = b
	delegate := alloc("MyGoWindowDelegate")
	win := alloc("MyGoTestTitleBarWindow")
	t.Cleanup(func() {
		withPool(func() {
			drainMainQueue()
			release(win)
			release(delegate)
		})
		theBackend = previous
		testTitleBarStyleMask = 0
	})

	setup := func(opts platform.WindowOptions) (*window, *titleBarEventHandler) {
		h := &titleBarEventHandler{}
		w := &window{b: b, h: h, win: win, delegate: delegate, opts: &opts}
		b.byDelegate[delegate] = w
		testTitleBarStyleMask = 0
		return w, h
	}

	t.Run("resize across full screen", func(t *testing.T) {
		w, h := setup(platform.WindowOptions{TitleBarStyle: "hidden"})

		// Ordinary resize: no title-bar change.
		send(delegate, "windowDidResize:", 0)
		if !slices.Equal(h.events, []string{"resized"}) {
			t.Fatalf("ordinary resize events = %v, want [resized]", h.events)
		}

		// Entering full screen: TitleBarChanged fires before Resized.
		h.events = nil
		testTitleBarStyleMask = styleFullScreen
		send(delegate, "windowDidResize:", 0)
		if !slices.Equal(h.events, []string{"titleBar", "resized"}) {
			t.Fatalf("enter resize events = %v, want [titleBar resized]", h.events)
		}
		if !w.titleBarFullScreen {
			t.Fatal("titleBarFullScreen = false after enter resize")
		}

		// Another resize while still in full screen: no duplicate TitleBarChanged.
		h.events = nil
		send(delegate, "windowDidResize:", 0)
		if !slices.Equal(h.events, []string{"resized"}) {
			t.Fatalf("in-full-screen resize events = %v, want [resized]", h.events)
		}

		// Leaving full screen: TitleBarChanged fires before Resized.
		h.events = nil
		testTitleBarStyleMask = 0
		send(delegate, "windowDidResize:", 0)
		if !slices.Equal(h.events, []string{"titleBar", "resized"}) {
			t.Fatalf("exit resize events = %v, want [titleBar resized]", h.events)
		}
		if w.titleBarFullScreen {
			t.Fatal("titleBarFullScreen = true after exit resize")
		}
	})

	t.Run("non-hidden title bar stays quiet", func(t *testing.T) {
		for _, opts := range []platform.WindowOptions{
			{TitleBarStyle: "default"},
			{TitleBarStyle: "hidden", Frameless: true},
		} {
			_, h := setup(opts)
			testTitleBarStyleMask = styleFullScreen
			send(delegate, "windowDidResize:", 0)
			testTitleBarStyleMask = 0
			send(delegate, "windowDidResize:", 0)
			if !slices.Equal(h.events, []string{"resized", "resized"}) {
				t.Fatalf("opts %+v events = %v, want [resized resized]", opts, h.events)
			}
		}
	})

	t.Run("enter without resize still notifies on exit resize", func(t *testing.T) {
		w, h := setup(platform.WindowOptions{TitleBarStyle: "hidden"})

		// Window already filled the screen: enters full screen without windowDidResize:.
		testTitleBarStyleMask = styleFullScreen
		send(delegate, "windowDidEnterFullScreen:", 0)
		if !w.titleBarFullScreen {
			t.Fatal("titleBarFullScreen = false after windowDidEnterFullScreen:")
		}

		// Leaving full screen resizes: TitleBarChanged must fire before Resized.
		h.events = nil
		testTitleBarStyleMask = 0
		send(delegate, "windowDidResize:", 0)
		if !slices.Equal(h.events, []string{"titleBar", "resized"}) {
			t.Fatalf("exit resize after no-resize enter: events = %v, want [titleBar resized]", h.events)
		}
	})

	t.Run("exit without resize still notifies on next enter resize", func(t *testing.T) {
		w, h := setup(platform.WindowOptions{TitleBarStyle: "hidden"})
		w.titleBarFullScreen = true

		// Exits full screen without windowDidResize:.
		testTitleBarStyleMask = 0
		send(delegate, "windowDidExitFullScreen:", 0)
		if w.titleBarFullScreen {
			t.Fatal("titleBarFullScreen = true after windowDidExitFullScreen:")
		}

		// Re-entering full screen resizes: TitleBarChanged must fire before Resized.
		h.events = nil
		testTitleBarStyleMask = styleFullScreen
		send(delegate, "windowDidResize:", 0)
		if !slices.Equal(h.events, []string{"titleBar", "resized"}) {
			t.Fatalf("enter resize after no-resize exit: events = %v, want [titleBar resized]", h.events)
		}
	})

	t.Run("failed transition restores title bar state", func(t *testing.T) {
		w, h := setup(platform.WindowOptions{TitleBarStyle: "hidden"})

		// Resize observed styleFullScreen, then entry failed without resizing back.
		testTitleBarStyleMask = styleFullScreen
		send(delegate, "windowDidResize:", 0)
		h.events = nil
		testTitleBarStyleMask = 0
		send(delegate, "windowDidFailToEnterFullScreen:", 0)
		if !slices.Equal(h.events, []string{"titleBar"}) || w.titleBarFullScreen {
			t.Fatalf("after failed enter: events = %v, titleBarFullScreen = %v; want [titleBar], false", h.events, w.titleBarFullScreen)
		}

		// Resize observed exit, then exit failed without resizing back.
		w.titleBarFullScreen = true
		testTitleBarStyleMask = 0
		send(delegate, "windowDidResize:", 0)
		h.events = nil
		testTitleBarStyleMask = styleFullScreen
		send(delegate, "windowDidFailToExitFullScreen:", 0)
		if !slices.Equal(h.events, []string{"titleBar"}) || !w.titleBarFullScreen {
			t.Fatalf("after failed exit: events = %v, titleBarFullScreen = %v; want [titleBar], true", h.events, w.titleBarFullScreen)
		}
	})
}
