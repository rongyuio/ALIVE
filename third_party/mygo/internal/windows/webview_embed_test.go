//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestWebViewBackgroundColor checks the color that covers a web view
// before its page paints and while WebView2's visuals catch up with a size
// grown to: its DefaultBackgroundColor, which the backing matches.
func TestWebViewBackgroundColor(t *testing.T) {
	blue := platform.Color{R: 10, G: 20, B: 30, A: 255}
	clear := platform.Color{A: 0}
	opts := func(transparent bool) *platform.WindowOptions {
		return &platform.WindowOptions{Transparent: transparent}
	}
	for _, c := range []struct {
		name string
		w    window
		want uint32
	}{
		{"default", window{opts: opts(false)}, 0xFFFFFFFF},
		{"a background", window{opts: opts(false), bg: &blue}, 0xFF | 10<<8 | 20<<16 | 30<<24},
		{"a transparent background", window{opts: opts(false), bg: &clear}, 0},
		{"a material", window{opts: opts(false), vibrancy: "sidebar"}, 0},
		{"a transparent page", window{opts: opts(true)}, 0},
		{"a transparent page with a background", window{opts: opts(true),
			bg: &blue, noRedirect: true}, 0xFF | 10<<8 | 20<<16 | 30<<24},
	} {
		if got := c.w.webViewBackgroundColor(); got != c.want {
			t.Errorf("%s: %#x, want %#x", c.name, got, c.want)
		}
	}
}

// TestWebStretch checks how a window's client area resized stretches the
// web views its last placement laid out: every size until the next one
// stretches that placement, never an intermediate size, and none at all
// for a window gone away or a change of DPI (#2870).
func TestWebStretch(t *testing.T) {
	const dpi = 144
	for _, c := range []struct {
		name       string
		dpi        int
		webW, webH int32
		nw, nh     int32
		sx, sy     float64
		ok         bool
	}{
		{"the same size", dpi, 400, 300, 400, 300, 0, 0, false},
		{"grown", dpi, 400, 300, 600, 300, 1.5, 1, true},
		{"shrunk", dpi, 400, 300, 400, 150, 1, 0.5, true},
		{"resized twice without a placement", dpi, 400, 300, 800, 600, 2, 2, true},
		{"minimized", dpi, 400, 300, 0, 0, 0, 0, false},
		{"no area placed", dpi, 0, 300, 400, 300, 0, 0, false},
		{"a change of DPI", 192, 400, 300, 800, 600, 0, 0, false},
	} {
		sx, sy, ok := webStretch(c.dpi, dpi, c.webW, c.webH, c.nw, c.nh)
		if ok != c.ok || sx != c.sx || sy != c.sy {
			t.Errorf("%s: %v, %v, %v: want %v, %v, %v", c.name, sx, sy, ok, c.sx, c.sy, c.ok)
		}
	}
}

// TestSetBackgroundColorUpdatesWebBG checks that changing an embedded web
// view's background color updates webBG and refreshes the backing right away,
// even before WebView2 finishes creating its controller.
func TestSetBackgroundColorUpdatesWebBG(t *testing.T) {
	prev := refreshBackingFn
	refreshed := 0
	refreshBackingFn = func(*window) { refreshed++ }
	defer func() { refreshBackingFn = prev }()

	w := &window{host: &window{}, opts: &platform.WindowOptions{}}
	w.webBG = w.webViewBackgroundColor()
	if w.webBG != 0xFFFFFFFF {
		t.Fatalf("initial webBG = %#x, want 0xffffffff", w.webBG)
	}
	w.SetBackgroundColor(platform.Color{R: 10, G: 20, B: 30, A: 255})
	want := uint32(0xFF | 10<<8 | 20<<16 | 30<<24)
	if w.webBG != want || refreshed != 1 {
		t.Fatalf("after opaque SetBackgroundColor: webBG=%#x (want %#x), refreshed=%d", w.webBG, want, refreshed)
	}
	w.SetBackgroundColor(platform.Color{A: 0})
	if w.webBG != 0 || refreshed != 2 {
		t.Fatalf("after transparent SetBackgroundColor: webBG=%#x (want 0), refreshed=%d", w.webBG, refreshed)
	}
}
