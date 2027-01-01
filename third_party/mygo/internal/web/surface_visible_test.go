//go:build js

package web

import (
	"syscall/js"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// A window that fills the page keeps to the part of it that shows, over the
// keyboard of an iPhone, and has all of it again as the keyboard goes.
func TestWindowFollowsVisiblePage(t *testing.T) {
	object := func() js.Value { return js.Global().Get("Object").New() }
	listeners := map[string]js.Value{}
	listen := js.FuncOf(func(_ js.Value, args []js.Value) any {
		listeners[args[0].String()] = args[1]
		return nil
	})
	defer listen.Release()
	shown := object()
	shown.Set("addEventListener", listen)
	doc, root := object(), object()
	root.Set("clientHeight", 753)
	doc.Set("documentElement", root)
	for name, v := range map[string]js.Value{"visualViewport": shown, "document": doc} {
		old := js.Global().Get(name)
		js.Global().Set(name, v)
		defer js.Global().Set(name, old)
	}
	show := func(offsetTop, height, scale float64) {
		shown.Set("offsetTop", offsetTop)
		shown.Set("height", height)
		shown.Set("scale", scale)
	}
	b := &Backend{tasks: make(chan func())}
	defer close(b.tasks)
	go func() { // as Run does
		for task := range b.tasks {
			task()
		}
	}()
	newSurface := func(embedded bool) (*surface, js.Value) {
		el, style := object(), object()
		el.Set("style", style)
		s := &surface{w: &window{b: b, el: el, embedded: embedded}}
		s.followVisible()
		return s, style
	}

	show(0, 753, 1)
	s, style := newSurface(false)
	for _, tc := range []struct {
		name, event              string
		offsetTop, height, scale float64
		wantTop, wantHeight      string
	}{
		{"the keyboard shows", "resize", 0, 436.5, 1, "0px", "436.5px"},
		{"Safari moves to the caret", "scroll", 120, 436.5, 1, "120px", "436.5px"},
		{"the keyboard goes", "resize", 0, 753, 1, "", ""},
		{"the page's height is rounded", "resize", 0, 752.6, 1, "", ""},
		{"the page is made larger", "resize", 200, 376.5, 2, "", ""},
		{"zero visible height is ignored", "resize", 0, 0, 1, "", ""},
	} {
		show(tc.offsetTop, tc.height, tc.scale)
		f, ok := listeners[tc.event]
		if !ok {
			t.Fatalf("%s: nothing listens to %s", tc.name, tc.event)
		}
		f.Invoke(object())
		if top, height := style.Get("top").String(), style.Get("height").String(); top != tc.wantTop || height != tc.wantHeight {
			t.Errorf("%s: top %q, height %q, want %q, %q", tc.name, top, height, tc.wantTop, tc.wantHeight)
		}
	}

	// The listeners go with the window.
	if n := len(s.global); n != 2 {
		t.Errorf("%d listeners to remove as the window closes, want 2", n)
	}
	for _, f := range s.funcs {
		f.Release()
	}

	// One opened with the keyboard up starts over it.
	show(0, 400, 1)
	s, style = newSurface(false)
	if h := style.Get("height").String(); h != "400px" {
		t.Errorf("opened with the keyboard up: height %q, want 400px", h)
	}
	for _, f := range s.funcs {
		f.Release()
	}

	// A visible window measures and requests a frame right away when its
	// height changes, rather than waiting a frame for ResizeObserver, and
	// does not re-measure when only offsetTop scrolls.
	var measures, frames int
	oldRAF := js.Global().Get("requestAnimationFrame")
	raf := js.FuncOf(func(js.Value, []js.Value) any {
		frames++
		return frames
	})
	defer raf.Release()
	js.Global().Set("requestAnimationFrame", raf)
	defer js.Global().Set("requestAnimationFrame", oldRAF)
	canvasH := 753.0
	canvas := object()
	getRect := js.FuncOf(func(js.Value, []js.Value) any {
		measures++
		r := object()
		r.Set("width", 390)
		r.Set("height", canvasH)
		return r
	})
	defer getRect.Release()
	canvas.Set("getBoundingClientRect", getRect)
	show(0, 753, 1)
	el, visStyle := object(), object()
	el.Set("style", visStyle)
	rec := &pointerEventRecorder{}
	vis := &surface{w: &window{b: b, h: rec, el: el, visible: true}, canvas: canvas, width: 390, height: 753, scale: 1}
	vis.followVisible()
	canvasH = 436.5
	show(0, 436.5, 1)
	listeners["resize"].Invoke(object())
	if measures != 1 || frames != 1 || rec.event.Kind != platform.SurfaceResize || vis.height != 436.5 {
		t.Errorf("keyboard resize: measures=%d frames=%d event=%v height=%v, want 1, 1, SurfaceResize, 436.5", measures, frames, rec.event.Kind, vis.height)
	}
	show(120, 436.5, 1)
	listeners["scroll"].Invoke(object())
	if measures != 1 || frames != 1 {
		t.Errorf("scroll without height change: measures=%d frames=%d, want 1, 1", measures, frames)
	}
	for _, f := range vis.funcs {
		f.Release()
	}

	// A window among a page's own content has the size the page gives it.
	clear(listeners)
	if _, style = newSurface(true); len(listeners) != 0 || !style.Get("height").IsUndefined() {
		t.Error("a window in a page's element follows what shows of the page")
	}
}
