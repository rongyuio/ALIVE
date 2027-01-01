//go:build !js

package e2e

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// screenPixel returns the color the display shows at (x, y), in DIPs, of
// a window of native UI, web views under it included, where a platform
// can read it.
func screenPixel(w *mygo.Window, x, y float64) (r, g, b uint8, ok bool) {
	if r, g, b, ok := screenColor(w, x, y); ok {
		return r, g, b, true
	}
	data, ok := surfaceOnScreen(w)
	if !ok || data == nil {
		return 0, 0, 0, false
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, 0, 0, false
	}
	s := deviceScale(w)
	c := img.At(int(x*s), int(y*s))
	if !(image.Point{int(x * s), int(y * s)}).In(img.Bounds()) {
		return 0, 0, 0, false
	}
	cr, cg, cb, _ := c.RGBA()
	return uint8(cr >> 8), uint8(cg >> 8), uint8(cb >> 8), true
}

func reddish(r, g, b uint8) bool { return r > 180 && g < 80 && b < 80 }

func greenish(r, g, b uint8) bool { return g > 150 && r < 80 && b < 80 }

func blueish(r, g, b uint8) bool { return r < 80 && g < 80 && b > 150 }

func orangish(r, g, b uint8) bool { return r > 190 && g > 90 && g < 200 && b < 80 }

// pixelReader reads the color the screen shows at (x, y), in DIPs, of a
// window showing native UI, as GetPixel does, 0x00BBGGRR.
type pixelReader func(x, y float64) (uint32, bool)

// TestContentWindowWebViewGrowsCovered grows a red page's web view in a
// transparent window over a blue one, at once, in steps, and by resizing
// the host window: the area its hole gains shows the page or the web view's
// own background, never the window behind it (#2870).
func TestContentWindowWebViewGrowsCovered(t *testing.T) {
	newWindow(t, mygo.WindowOptions{X: 40, Y: 40, Width: 400, Height: 500, Frameless: true, Content: ui.View(func() {
		setBackground(style.RGB(0, 0, 255))
	})})
	view := ui.NewSignal[*mygo.WebView](nil)
	top := ui.NewSignal(float32(0))
	height := ui.NewSignal(float32(100))
	// A footer right below the web view: at the probe, it tells the hole's
	// bottom on screen, so blue there is the window behind showing through,
	// not a hole that has not grown yet.
	w := newWindow(t, mygo.WindowOptions{X: 40, Y: 40, Width: 400, Height: 300, Frameless: true,
		Transparent: true, AlwaysOnTop: true, Content: ui.View(func() {
			clearBackground()
			ui.Box().Style(fill).Children(func() {
				ui.Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(style.Fill), style.Height(top.Get()), style.Background(style.RGB(255, 140, 0)))
				}))
				webViewSlot(view, style.Dynamic(func() style.Attr {
					return style.Height(height.Get())
				}))
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 140, 0)))
			})
		})})
	v, err := w.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	setOnMain(view, v)
	v.Page().LoadHTML(`<!doctype html><body style="margin:0;height:100vh;background:#f00">
<script>requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))</script></body>`, "")
	waitForPage(t, v.Page(), "window.ready")
	w.Focus()
	// Only a window of Windows composites what is behind it into what the
	// screen reads; the ARM64 runners' GDI never shows what DirectComposition
	// composes, as in TestContentWindowTransparent.
	noRedirect, _, onWindows := composition(w)
	if !onWindows {
		t.Skip("reads the screen through a window of Windows")
	}
	if !canCompose() {
		t.Skip("no DirectComposition: the window keeps its bitmap")
	}
	if !noRedirect {
		t.Fatal("a transparent window of native UI has a redirection bitmap")
	}
	// Some displays never show GDI what DirectComposition composes: without
	// the footer reading, nothing tells a growing hole from an unread one.
	if !wait.Poll(func() bool {
		r, g, b, ok := screenPixel(w, 200, 160)
		return ok && orangish(r, g, b)
	}) {
		t.Skip("the screen does not show the window's footer: not reading what it composites")
	}
	read := newScreenSampler(w)
	if read == nil {
		t.Skip("the screen is not readable without the main thread")
	}
	// sampleUntil polls (200, y) tightly off the main thread until want holds,
	// failing immediately if the blue backdrop behind the transparent window
	// ever shows through.
	sampleUntil := func(what string, y float64, want func(r, g, b uint8) bool) {
		t.Helper()
		deadline := time.Now().Add(wait.Guard)
		var seen string
		for time.Now().Before(deadline) {
			px, ok := read(200, y)
			if !ok {
				runtime.Gosched()
				continue
			}
			r, g, b := uint8(px), uint8(px>>8), uint8(px>>16)
			seen = fmt.Sprintf("#%02x%02x%02x", r, g, b)
			if blueish(r, g, b) {
				t.Fatalf("%s at y=%.0f: display showed backdrop %s", what, y, seen)
			}
			if want(r, g, b) {
				return
			}
		}
		t.Fatalf("%s at y=%.0f never settled (last %s)", what, y, seen)
	}
	grow := func(to float32, probeY float64) {
		t.Helper()
		setOnMain(height, to)
		sampleUntil(fmt.Sprintf("growing to %v", to), probeY, reddish)
	}
	waitOrange := func(what string) {
		t.Helper()
		wait.Until(t, what, func() bool {
			r, g, b, ok := screenPixel(w, 200, 120)
			return ok && orangish(r, g, b)
		})
	}
	grow(260, 120)
	for range 3 {
		setOnMain(height, 100)
		waitOrange("footer to return after shrink")
		for h := float32(120); h <= 260; h += 20 {
			grow(h, float64(h)-10)
		}
	}
	// Host-window resize growth: start at 200px tall (webview 100px, footer
	// 100..200) and grow both window and webview at once and in steps.
	mygo.RunOnMain(func() {
		w.SetSize(400, 200)
		height.Set(100)
	})
	waitOrange("host to reset to 200")
	mygo.RunOnMain(func() {
		w.SetSize(400, 420)
		height.Set(340)
	})
	sampleUntil("resizing host to 420", 120, reddish)
	mygo.RunOnMain(func() {
		w.SetSize(400, 200)
		height.Set(100)
	})
	waitOrange("host to reset to 200 (stepped)")
	for h := 240; h <= 440; h += 40 {
		mygo.RunOnMain(func() {
			w.SetSize(400, h)
			height.Set(float32(h) - 80)
		})
		sampleUntil(fmt.Sprintf("resizing host to %d", h), float64(h)-100, reddish)
	}
	// Resizing the host while keeping a web view at a fixed, non-zero offset
	// must undo any temporary WM_SIZE stretch once the new frame lands, rather
	// than leaving clipVis shifted down and exposing the backdrop at its top.
	mygo.RunOnMain(func() {
		w.SetSize(400, 200)
		top.Set(40)
		height.Set(100)
	})
	wait.Until(t, "fixed offset web view to settle", func() bool {
		tr, tg, tb, tok := screenPixel(w, 200, 20)
		r, g, b, ok := screenPixel(w, 200, 50)
		return tok && orangish(tr, tg, tb) && ok && reddish(r, g, b)
	})
	mygo.RunOnMain(func() { w.SetSize(400, 420) })
	wait.Until(t, "host resize footer to show at y=350", func() bool {
		r, g, b, ok := screenPixel(w, 200, 350)
		return ok && orangish(r, g, b)
	})
	if r, g, b, ok := screenPixel(w, 200, 50); !ok || !reddish(r, g, b) {
		t.Fatalf("after host resize with fixed web view at y=40..140: (200, 50) = #%02x%02x%02x (ok=%v), want red", r, g, b, ok)
	}
}

// TestContentWindowWebViewRoundedScaled shows a red page in a rounded web
// view over a window of native UI with nothing painted around it, as a
// peek panel over a live window does, in a panel that then scales by
// half: the page shows inside its corners only, keeps its layout as it
// shows scaled, and takes clicks where it shows, at its own coordinates,
// but in the corners cut off.
func TestContentWindowWebViewRoundedScaled(t *testing.T) {
	view := ui.NewSignal[*mygo.WebView](nil)
	scale := ui.NewSignal(float32(1))
	var panel ui.Element // main thread only
	// Frames painting the panel since the web view went in it, whose
	// placement such a frame tells the window.
	var painted atomic.Int32
	w := newWindow(t, mygo.WindowOptions{Title: "Web view rounded", Width: 400, Height: 300, Content: ui.View(func() {
		clearBackground()
		// A patch of native UI, where the display is read to tell it can
		// be.
		ui.Box().Style(style.Position(style.Absolute), style.Left(4), style.Top(4), style.Width(40), style.Height(40), style.Background(style.RGB(0, 200, 0)))
		panel = ui.Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(60), style.Top(50), style.Width(280), style.Height(200),
				style.Pose(style.Transform{Scale: scale.Get(), OriginX: style.Frac(0), OriginY: style.Frac(0)}))
		})).Draw(countFrames(&painted)).Children(func() {
			webViewSlot(view, style.Of(style.Grow(1), style.Radius(40)))
		})
	})})
	v, err := w.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { painted.Store(0); view.Set(v) })
	// The page notes its sizes as it resizes, with what the test was
	// doing then.
	v.Page().LoadHTML(`<!doctype html><body style="margin:0;height:100vh;background:#f00"
	onmousedown="window.downs.push([event.clientX, event.clientY])">
<script>
window.downs = []; window.resizes = []; window.phase = "loading"
onresize = () => window.resizes.push(window.phase + " " + innerWidth + "x" + innerHeight + "@" + devicePixelRatio)
requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))
</script></body>`, "")
	waitForPage(t, v.Page(), "window.ready")
	w.Focus()
	at := func(want float32) ui.Rect {
		t.Helper()
		var f ui.Rect
		eventually(t, "the web view placed", func() bool {
			if painted.Load() == 0 {
				return false
			}
			f = onMain(panel.Bounds)
			return math.Abs(float64(f.W-280*want)) < 0.5
		})
		return f
	}
	// The display is read as it shows the native UI around the page, which
	// goes the same way to the screen: where it cannot be read (macOS
	// here; the Windows ARM64 runners, whose GDI never sees what
	// DirectComposition composes, as in TestContentWindowTransparent),
	// the patch never reads green, and what the page shows is not
	// compared.
	var patch string
	readable := false
	for deadline := time.Now().Add(3 * time.Second); !readable && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		r, g, b, ok := screenPixel(w, 24, 24)
		patch = fmt.Sprintf("#%02x%02x%02x (read %v)", r, g, b, ok)
		readable = ok && greenish(r, g, b)
	}
	if !readable {
		t.Logf("the display shows %s where the window paints native UI green: not reading what the page shows", patch)
	}
	shows := func(what string, f ui.Rect) {
		t.Helper()
		if !readable {
			return
		}
		points := [][2]float32{{f.X + f.W/2, f.Y + f.H/2}, {f.X + 3, f.Y + 3}, {f.X + f.W - 4, f.Y + 3}, {f.X + f.W - 4, f.Y + f.H - 4}, {f.X + 3, f.Y + f.H - 4}}
		var seen string
		if !wait.Poll(func() bool {
			seen = ""
			good := true
			for i, p := range points {
				r, g, b, _ := screenPixel(w, float64(p[0]), float64(p[1]))
				seen += fmt.Sprintf(" (%.0f, %.0f) #%02x%02x%02x", p[0], p[1], r, g, b)
				good = good && reddish(r, g, b) == (i == 0)
			}
			return good
		}) {
			t.Fatalf("%s: the display shows%s: want the page red in the middle, not in its corners", what, seen)
		}
	}
	downs := func() [][2]float64 {
		d, _ := mygo.EvalAs[[][2]float64](v.Page(), "window.downs")
		return d
	}
	// The page's frames up to now drawn, with the resizes they bring.
	drawn := func() {
		t.Helper()
		if _, err := v.Page().Eval("window.drawn = false; requestAnimationFrame(() => requestAnimationFrame(() => { window.drawn = true }))"); err != nil {
			t.Fatal(err)
		}
		waitForPage(t, v.Page(), "window.drawn")
	}
	resizes := func() []string {
		r, _ := mygo.EvalAs[[]string](v.Page(), "window.resizes")
		return r
	}

	f := at(1)
	shows("unscaled", f)
	if !click(w, float64(f.X+f.W/2), float64(f.Y+f.H/2)) {
		t.Skip("click automation not available on this platform")
	}
	eventually(t, "the click on the page", func() bool { return len(downs()) == 1 })
	drawn()
	before := len(resizes())
	if _, err := v.Page().Eval(`window.phase = "scaled"`); err != nil {
		t.Fatal(err)
	}

	w.Update(func() { scale.Set(0.5) })
	f = at(0.5)
	shows("scaled by half", f)
	drawn()
	if n, _ := mygo.EvalAs[float64](v.Page(), "innerWidth"); n != 280 {
		t.Errorf("scaled by half, the page is %v wide: want 280, as unscaled", n)
	}
	// WebKitGTK zooms the page to show it scaled, which lays it out again
	// at the same width, telling it of a resize.
	if r := resizes(); len(r) > before && runtime.GOOS != "linux" {
		t.Errorf("scaled by half, the page resized: %q: want it only shown smaller", r[before:])
	}
	// A click a quarter of the way in lands a quarter of the way into the
	// page, at its own coordinates.
	click(w, float64(f.X+f.W/4), float64(f.Y+f.H/4))
	eventually(t, "the click on the scaled page", func() bool { return len(downs()) == 2 })
	if d := downs()[1]; math.Abs(d[0]-70) > 2 || math.Abs(d[1]-50) > 2 {
		t.Errorf("the click a quarter of the way into the scaled page reached it at %v: want 70, 50", d)
	}
	// In a corner cut off, the click is the content's.
	click(w, float64(f.X+2), float64(f.Y+2))
	click(w, float64(f.X+f.W/2), float64(f.Y+f.H/2))
	eventually(t, "the click after the one in the corner", func() bool { return len(downs()) >= 3 })
	if n := len(downs()); n != 3 {
		t.Errorf("the page got %d clicks: want none in its corner cut off", n-2)
	}
}

// TestContentWindowWebViewFades shows a red page in a web view its element
// holds at half opacity over a transparent window, over a blue one: the
// page itself fades, showing the window behind it through, instead of
// covering it at full strength.
func TestContentWindowWebViewFades(t *testing.T) {
	newWindow(t, mygo.WindowOptions{X: 40, Y: 40, Width: 400, Height: 300, Frameless: true, Content: ui.View(func() {
		setBackground(style.RGB(0, 0, 255))
	})})
	view := ui.NewSignal[*mygo.WebView](nil)
	w := newWindow(t, mygo.WindowOptions{X: 40, Y: 40, Width: 400, Height: 300, Frameless: true, Transparent: true, AlwaysOnTop: true, Content: ui.View(func() {
		clearBackground()
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Opacity(0.5)).Children(func() {
			webViewSlot(view, style.Grow(1))
		})
	})})
	v, err := w.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { view.Set(v) })
	v.Page().LoadHTML(`<!doctype html><body style="margin:0;height:100vh;background:#f00">
	<script>
	requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))
	</script></body>`, "")
	waitForPage(t, v.Page(), "window.ready")
	w.Focus()
	// Only a window of Windows composites what is behind it into what the
	// screen reads; the ARM64 runners' GDI never shows what DirectComposition
	// composes, as in TestContentWindowTransparent.
	noRedirect, _, onWindows := composition(w)
	if !onWindows {
		t.Skip("reads the screen through a window of Windows")
	}
	if !canCompose() {
		t.Skip("no DirectComposition: the window keeps its bitmap")
	}
	if !noRedirect {
		t.Fatal("a transparent window of native UI has a redirection bitmap")
	}
	// Some displays, as the Windows ARM64 runners', never show GDI what
	// DirectComposition composes: there the page never reads, and nothing
	// tells it apart from a page not shown yet.
	var seen string
	readable := false
	for deadline := time.Now().Add(3 * time.Second); !readable && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		r, g, b, ok := screenPixel(w, 200, 150)
		seen = fmt.Sprintf("#%02x%02x%02x (read %v)", r, g, b, ok)
		readable = ok && r > 90 && g < 80
	}
	if !readable {
		t.Skipf("the screen does not show the page: not reading what it composites (%s)", seen)
	}
	if !wait.Poll(func() bool {
		r, g, b, _ := screenPixel(w, 200, 150)
		seen = fmt.Sprintf("#%02x%02x%02x", r, g, b)
		// Half the red page over the blue window behind: a purple of the
		// two, neither one's alone.
		return r > 90 && r < 200 && g < 60 && b > 90 && b < 200
	}) {
		t.Fatalf("the page at half opacity shows %s: want red mixed with the blue window behind it", seen)
	}
}

// TestContentWindowWebViewResizedWhileHidden shows a web view at one size,
// hides it, and shows it again larger and then smaller at another place:
// the page takes the new size each time instead of keeping the one it had
// before hiding.
func TestContentWindowWebViewResizedWhileHidden(t *testing.T) {
	view := ui.NewSignal[*mygo.WebView](nil)
	rect := ui.NewSignal(ui.Rect{X: 20, Y: 20, W: 200, H: 150})
	var frames atomic.Int32
	w := newWindow(t, mygo.WindowOptions{Title: "Web view hidden resize", Width: 500, Height: 400, Content: ui.View(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 255))).Draw(countFrames(&frames)).Children(func() {
			ui.Dynamic(func() {
				if f, wv := rect.Get(), view.Get(); wv != nil && f.W > 0 {
					ui.WebView(wv).Style(style.Position(style.Absolute), style.Left(f.X), style.Top(f.Y), style.Width(f.W), style.Height(f.H))
				}
			})
		})
	})})
	v, err := w.NewWebView(mygo.WebViewOptions{BackgroundColor: "#ff0000"})
	if err != nil {
		t.Fatal(err)
	}
	afterChange(t, "a frame showing the web view", &frames, func() { view.Set(v) })
	v.Page().LoadHTML(`<!doctype html><body style="margin:0;height:100vh;background:#f00">
<script>requestAnimationFrame(() => requestAnimationFrame(() => { window.ready = true }))</script></body>`, "")
	waitForPage(t, v.Page(), "window.ready")

	var patch string
	readable := false
	for deadline := time.Now().Add(3 * time.Second); !readable && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		r, g, b, ok := screenPixel(w, 8, 8)
		patch = fmt.Sprintf("#%02x%02x%02x (read %v)", r, g, b, ok)
		readable = ok && blueish(r, g, b)
	}
	if !readable {
		t.Logf("the display shows %s where the window paints native UI blue: not reading what the page shows", patch)
	}

	expectSize := func(what string, wantW, wantH int) {
		t.Helper()
		var gotW, gotH float64
		if !wait.Poll(func() bool {
			gotW, _ = mygo.EvalAs[float64](v.Page(), "innerWidth")
			gotH, _ = mygo.EvalAs[float64](v.Page(), "innerHeight")
			return int(math.Round(gotW)) == wantW && int(math.Round(gotH)) == wantH
		}) {
			t.Fatalf("%s: page size is %vx%v, want %dx%d", what, gotW, gotH, wantW, wantH)
		}
	}
	expectPixels := func(what string, points [][2]float64, wantRed []bool) {
		t.Helper()
		if !readable {
			return
		}
		var seen string
		if !wait.Poll(func() bool {
			seen = ""
			good := true
			for i, p := range points {
				r, g, b, _ := screenPixel(w, p[0], p[1])
				seen += fmt.Sprintf(" (%.0f, %.0f) #%02x%02x%02x", p[0], p[1], r, g, b)
				if wantRed[i] {
					good = good && reddish(r, g, b)
				} else {
					good = good && blueish(r, g, b)
				}
			}
			return good
		}) {
			t.Fatalf("%s: the display shows%s", what, seen)
		}
	}

	expectSize("initial", 200, 150)
	expectPixels("initial", [][2]float64{{120, 95}, {350, 250}}, []bool{true, false})

	afterChange(t, "a frame hiding the web view", &frames, func() { rect.Set(ui.Rect{}) })
	expectPixels("hidden", [][2]float64{{120, 95}}, []bool{false})

	afterChange(t, "a frame showing the web view larger", &frames, func() { rect.Set(ui.Rect{X: 20, Y: 20, W: 400, H: 300}) })
	expectSize("shown larger after hiding", 400, 300)
	expectPixels("shown larger after hiding", [][2]float64{{120, 95}, {350, 250}, {460, 360}}, []bool{true, true, false})

	afterChange(t, "a frame hiding the web view again", &frames, func() { rect.Set(ui.Rect{}) })
	expectPixels("hidden again", [][2]float64{{350, 250}}, []bool{false})

	afterChange(t, "a frame showing the web view smaller", &frames, func() { rect.Set(ui.Rect{X: 220, Y: 180, W: 160, H: 120}) })
	expectSize("shown smaller after hiding", 160, 120)
	expectPixels("shown smaller after hiding", [][2]float64{{300, 240}, {100, 100}}, []bool{true, false})
}
