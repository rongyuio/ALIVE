//go:build js

package web

import (
	"math"
	"reflect"
	"syscall/js"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// pinchRecorder records the events the content gets but those of each
// finger, which OnTouch hears whatever the pinch does.
type pinchRecorder struct {
	platform.WindowHandler
	events []platform.SurfaceEvent
}

func (h *pinchRecorder) SurfaceEvent(ev platform.SurfaceEvent) bool {
	switch ev.Kind {
	case platform.TouchDown, platform.TouchMove, platform.TouchUp, platform.TouchCancel:
	default:
		h.events = append(h.events, ev)
	}
	return true
}

// Two fingers on a touchscreen pinch, as browsers but Safari tell of the
// fingers alone, and end the press of the first; Safari's own events of the
// same fingers add nothing.
func TestTwoFingersPinch(t *testing.T) {
	object := func() js.Value { return js.Global().Get("Object").New() }
	listeners := map[string]js.Value{}
	listen := js.FuncOf(func(_ js.Value, args []js.Value) any {
		listeners[args[0].String()] = args[1]
		return nil
	})
	defer listen.Release()
	nothing := js.FuncOf(func(js.Value, []js.Value) any { return nil })
	defer nothing.Release()
	rect := js.FuncOf(func(js.Value, []js.Value) any { return map[string]any{"left": 10, "top": 20} })
	defer rect.Release()
	canvas, input, page := object(), object(), object()
	canvas.Set("addEventListener", listen)
	canvas.Set("getBoundingClientRect", rect)
	canvas.Set("setPointerCapture", nothing)
	input.Set("focus", nothing)
	for _, v := range []js.Value{input, page} {
		v.Set("addEventListener", nothing)
	}
	for name, v := range map[string]js.Value{"document": page, "addEventListener": nothing.Value} {
		old := js.Global().Get(name)
		js.Global().Set(name, v)
		defer js.Global().Set(name, old)
	}

	b := &Backend{tasks: make(chan func())}
	defer close(b.tasks)
	go func() { // as Run does
		for task := range b.tasks {
			task()
		}
	}()
	h := &pinchRecorder{}
	s := &surface{w: &window{b: b, h: h}, canvas: canvas, input: input}
	s.listen()
	defer func() {
		for _, f := range s.funcs {
			f.Release()
		}
	}()

	fire := func(event string, props map[string]any) {
		e := js.ValueOf(props)
		e.Set("type", event)
		e.Set("preventDefault", nothing)
		for _, k := range []string{"shiftKey", "ctrlKey", "altKey", "metaKey"} {
			e.Set(k, false)
		}
		listeners[event].Invoke(e)
	}
	finger := func(event string, id int, x, y float64) {
		button := 0
		if event == "pointermove" {
			button = -1
		}
		fire(event, map[string]any{"pointerType": "touch", "pointerId": id, "isPrimary": id == 1, "clientX": x + 10, "clientY": y + 20,
			"button": button, "buttons": 1, "timeStamp": 0})
	}
	// zooms returns the scales and places of the zooms since the last call,
	// and kinds the kinds of all events.
	type zoom struct{ x, y, scale float64 }
	taken := func() (kinds []platform.SurfaceEventKind, zooms []zoom) {
		for _, ev := range h.events {
			kinds = append(kinds, ev.Kind)
			if ev.Kind == platform.PointerZoom {
				zooms = append(zooms, zoom{ev.X, ev.Y, math.Round(ev.Scale*1000) / 1000})
			}
		}
		h.events = nil
		return kinds, zooms
	}
	check := func(what string, wantKinds []platform.SurfaceEventKind, wantZooms []zoom) {
		t.Helper()
		kinds, zooms := taken()
		if !reflect.DeepEqual(kinds, wantKinds) || !reflect.DeepEqual(zooms, wantZooms) {
			t.Errorf("%s: kinds %v, zooms %v, want %v, %v", what, kinds, zooms, wantKinds, wantZooms)
		}
	}
	type kinds = []platform.SurfaceEventKind

	finger("pointerdown", 1, 100, 100)
	check("a finger lands", kinds{platform.PointerDown}, nil)
	finger("pointerdown", 2, 200, 100)
	if n := len(h.events); n == 0 || !h.events[0].Canceled {
		t.Errorf("a second finger did not end the press of the first: %+v", h.events)
	}
	check("a second lands", kinds{platform.PointerUp, platform.PointerLeave}, nil)
	finger("pointermove", 2, 300, 100)
	check("the second moves away", kinds{platform.PointerZoom}, []zoom{{200, 100, 2}})
	finger("pointermove", 1, 200, 100)
	check("the first moves closer", kinds{platform.PointerZoom}, []zoom{{250, 100, 0.5}})
	fire("gesturestart", map[string]any{"scale": 1, "clientX": 260, "clientY": 120})
	fire("gesturechange", map[string]any{"scale": 1.5, "clientX": 260, "clientY": 120})
	check("Safari tells of the same fingers", nil, nil)
	finger("pointerdown", 3, 250, 200)
	finger("pointermove", 2, 320, 100)
	finger("pointerup", 3, 250, 200)
	check("a third finger pauses the pinch", nil, nil)
	finger("pointermove", 2, 440, 100)
	check("pinch resumes from where the two fingers are", kinds{platform.PointerZoom}, []zoom{{320, 100, 2}})
	finger("pointerup", 1, 200, 100)
	finger("pointermove", 2, 350, 100)
	fire("gesturechange", map[string]any{"scale": 1.6, "clientX": 260, "clientY": 120})
	finger("pointerup", 2, 350, 100)
	check("the fingers lift", nil, nil)

	// Lifting the second finger first leaves the first suppressed until it lifts.
	finger("pointerdown", 1, 100, 100)
	finger("pointerdown", 2, 200, 100)
	check("a second pinch starts", kinds{platform.PointerDown, platform.PointerUp, platform.PointerLeave}, nil)
	finger("pointerup", 2, 200, 100)
	finger("pointermove", 1, 140, 100)
	finger("pointerup", 1, 140, 100)
	check("the first finger stays suppressed after the second lifts", nil, nil)

	finger("pointerdown", 1, 50, 50)
	finger("pointermove", 1, 60, 50)
	finger("pointerup", 1, 60, 50)
	check("a finger alone presses again", kinds{platform.PointerDown, platform.PointerMove, platform.PointerUp}, nil)

	// A Mac's touchpad: no finger is down.
	fire("gesturestart", map[string]any{"scale": 1, "clientX": 260, "clientY": 120})
	fire("gesturechange", map[string]any{"scale": 1.5, "clientX": 260, "clientY": 120})
	check("a touchpad pinches in Safari", kinds{platform.PointerZoom}, []zoom{{250, 100, 1.5}})
}
