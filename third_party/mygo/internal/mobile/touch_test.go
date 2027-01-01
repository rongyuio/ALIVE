package mobile

import (
	"reflect"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

func touchEventsOf(events []platform.SurfaceEvent) []platform.SurfaceEvent {
	var out []platform.SurfaceEvent
	for _, ev := range events {
		switch ev.Kind {
		case platform.TouchDown, platform.TouchMove, platform.TouchUp, platform.TouchCancel:
			out = append(out, ev)
		}
	}
	return out
}

func TestTouchEventsSingleFinger(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	onMain(b, func() {
		// Android pointer IDs start at 0.
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 0, Phase: "down", Kind: "touch", X: 10, Y: 20, Pressure: 0.4, Time: 1.5, Mods: int(platform.ModShift)})
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 0, Phase: "move", Kind: "touch", X: 15, Y: 25, Pressure: 0.6, Time: 1.55, Mods: int(platform.ModShift)})
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 0, Phase: "up", Kind: "touch", X: 20, Y: 30, Pressure: 0, Time: 1.6, Mods: int(platform.ModShift)})
	})

	wh.mu.Lock()
	got := slices.Clone(wh.events)
	wh.mu.Unlock()

	wantKinds := []platform.SurfaceEventKind{
		platform.TouchDown, platform.PointerMove, platform.PointerDown,
		platform.TouchMove, platform.PointerMove,
		platform.TouchUp, platform.PointerUp, platform.PointerLeave,
	}
	gotKinds := make([]platform.SurfaceEventKind, len(got))
	for i, ev := range got {
		gotKinds[i] = ev.Kind
	}
	if !slices.Equal(gotKinds, wantKinds) {
		t.Fatalf("event order = %v, want %v", gotKinds, wantKinds)
	}

	touches := touchEventsOf(got)
	want := []platform.SurfaceEvent{
		{Kind: platform.TouchDown, ID: 0, X: 10, Y: 20, Pressure: 0.4, TouchTime: 1.5, Time: 1500, Mods: platform.ModShift},
		{Kind: platform.TouchMove, ID: 0, X: 15, Y: 25, Pressure: 0.6, TouchTime: 1.55, Time: 1550, Mods: platform.ModShift},
		{Kind: platform.TouchUp, ID: 0, X: 20, Y: 30, Pressure: 0, TouchTime: 1.6, Time: 1600, Mods: platform.ModShift},
	}
	if !reflect.DeepEqual(touches, want) {
		t.Fatalf("touch events = %+v, want %+v", touches, want)
	}
}

func TestTouchEventsMultiTouchAndPinch(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	onMain(b, func() {
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 1, Phase: "down", Kind: "touch", X: 10, Y: 10, Time: 2.0})
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 2, Phase: "down", Kind: "touch", X: 50, Y: 10, Time: 2.125})
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 2, Phase: "move", Kind: "touch", X: 70, Y: 10, Time: 2.25})
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 3, Phase: "down", Kind: "touch", X: 90, Y: 10, Time: 2.375})
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 3, Phase: "move", Kind: "touch", X: 95, Y: 15, Time: 2.5})
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 3, Phase: "up", Kind: "touch", X: 95, Y: 15, Time: 2.625})
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 2, Phase: "cancel", Kind: "touch", X: 70, Y: 10, Time: 2.75})
		w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: 1, Phase: "up", Kind: "touch", X: 10, Y: 10, Time: 2.875})
	})

	wh.mu.Lock()
	got := slices.Clone(wh.events)
	wh.mu.Unlock()

	touches := touchEventsOf(got)
	want := []platform.SurfaceEvent{
		{Kind: platform.TouchDown, ID: 1, X: 10, Y: 10, TouchTime: 2.0, Time: 2000},
		{Kind: platform.TouchDown, ID: 2, X: 50, Y: 10, TouchTime: 2.125, Time: 2125},
		{Kind: platform.TouchMove, ID: 2, X: 70, Y: 10, TouchTime: 2.25, Time: 2250},
		{Kind: platform.TouchDown, ID: 3, X: 90, Y: 10, TouchTime: 2.375, Time: 2375},
		{Kind: platform.TouchMove, ID: 3, X: 95, Y: 15, TouchTime: 2.5, Time: 2500},
		{Kind: platform.TouchUp, ID: 3, X: 95, Y: 15, TouchTime: 2.625, Time: 2625},
		{Kind: platform.TouchCancel, ID: 2, X: 70, Y: 10, TouchTime: 2.75, Time: 2750},
		{Kind: platform.TouchUp, ID: 1, X: 10, Y: 10, TouchTime: 2.875, Time: 2875},
	}
	if !reflect.DeepEqual(touches, want) {
		t.Fatalf("touch events = %+v, want %+v", touches, want)
	}
	// Pinching still cancels the synthesized primary pointer press and emits PointerZoom.
	if wh.kinds(platform.PointerZoom) != 1 {
		t.Fatalf("PointerZoom count = %d, want 1", wh.kinds(platform.PointerZoom))
	}
}

func TestTouchEventsCancelSingleFinger(t *testing.T) {
	handler := &surfaceEvents{}
	s := newSurface(&window{h: handler})
	s.touch(&wire.TouchEvent{Pointer: 4, Phase: "down", Kind: "touch", X: 30, Y: 40, Time: 3.0})
	s.touch(&wire.TouchEvent{Pointer: 4, Phase: "cancel", Kind: "touch", X: 30, Y: 40, Time: 3.1})

	wantKinds := []platform.SurfaceEventKind{
		platform.TouchDown, platform.PointerMove, platform.PointerDown,
		platform.TouchCancel, platform.PointerUp, platform.PointerLeave,
	}
	gotKinds := make([]platform.SurfaceEventKind, len(handler.events))
	for i, ev := range handler.events {
		gotKinds[i] = ev.Kind
	}
	if !slices.Equal(gotKinds, wantKinds) {
		t.Fatalf("event order = %v, want %v", gotKinds, wantKinds)
	}
	if ev := handler.events[3]; ev.ID != 4 || ev.TouchTime != 3.1 || ev.Time != 3100 {
		t.Fatalf("TouchCancel = %+v", ev)
	}
	if !handler.events[4].Canceled {
		t.Fatalf("PointerUp after cancel not marked Canceled: %+v", handler.events[4])
	}
}

func TestTouchEventsUnknownFingerAndNonTouch(t *testing.T) {
	handler := &surfaceEvents{}
	s := newSurface(&window{h: handler})
	// Stray move/up/cancel for a finger that never went down emit nothing.
	for _, phase := range []string{"move", "up", "cancel"} {
		s.touch(&wire.TouchEvent{Pointer: 99, Phase: phase, Kind: "touch", X: 1, Y: 2, Time: 4.0})
	}
	if len(handler.events) != 0 {
		t.Fatalf("unknown finger emitted %+v, want none", handler.events)
	}

	// Mouse and pen events must not emit Touch* events.
	for _, kind := range []string{"mouse", "pen"} {
		for _, phase := range []string{"down", "move", "up", "cancel"} {
			s.touch(&wire.TouchEvent{Pointer: 1, Phase: phase, Kind: kind, X: 5, Y: 6, Time: 5.0})
		}
	}
	if touches := touchEventsOf(handler.events); len(touches) != 0 {
		t.Fatalf("mouse/pen emitted touch events: %+v", touches)
	}
}
