//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// imFocusSink notes the surface events and lets a test stand in for the
// engine's handler of one.
type imFocusSink struct {
	platform.WindowHandler
	events  []platform.SurfaceEvent
	onEvent func(platform.SurfaceEvent)
}

func (s *imFocusSink) SurfaceEvent(ev platform.SurfaceEvent) bool {
	s.events = append(s.events, ev)
	if s.onEvent != nil {
		s.onEvent(ev)
	}
	return false
}

// imFocusSurface returns a surface with the GTK input context calls
// recorded instead of made.
func imFocusSurface(t *testing.T) (s *surface, sink *imFocusSink, calls *[]string) {
	t.Helper()
	oldIn, oldOut, oldReset, oldLoc := gtkIMContextFocusIn, gtkIMContextFocusOut, gtkIMContextReset, gtkIMContextSetCursorLoc
	t.Cleanup(func() {
		gtkIMContextFocusIn, gtkIMContextFocusOut, gtkIMContextReset, gtkIMContextSetCursorLoc = oldIn, oldOut, oldReset, oldLoc
	})
	calls = new([]string)
	gtkIMContextFocusIn = func(ptr) { *calls = append(*calls, "in") }
	gtkIMContextFocusOut = func(ptr) { *calls = append(*calls, "out") }
	gtkIMContextReset = func(ptr) {}
	gtkIMContextSetCursorLoc = func(ptr, *gdkRectangle) {}
	sink = &imFocusSink{}
	s = &surface{w: &window{h: sink}, im: 1}
	return s, sink, calls
}

// TestIMFocusAfterTextInputDuringFocusIn: the engine's handler of the
// surface's focus event can make a text input active while GTK still
// reports the widget as unfocused inside the focus-in signal. The input
// context must still receive its focus after that state is in place, once,
// and lose it on blur.
func TestIMFocusAfterTextInputDuringFocusIn(t *testing.T) {
	s, sink, calls := imFocusSurface(t)
	sink.onEvent = func(ev platform.SurfaceEvent) {
		if ev.Kind == platform.SurfaceFocus {
			s.SetTextInput(platform.TextInputState{Active: true})
		}
	}
	s.focusIn()
	if want := []string{"in"}; !slices.Equal(*calls, want) {
		t.Fatalf("after focus-in the IM context calls are %v, want %v", *calls, want)
	}
	if !s.imActive || !s.textInput {
		t.Fatalf("after focus-in: imActive %v, textInput %v; want both true", s.imActive, s.textInput)
	}
	// Another focus-in while active does not focus the context twice.
	s.focusIn()
	if want := []string{"in"}; !slices.Equal(*calls, want) {
		t.Fatalf("after a second focus-in the IM context calls are %v, want %v", *calls, want)
	}
	// Blur: the engine clears the text input state as the surface sends
	// the blur event, and the context loses its focus once.
	sink.onEvent = func(ev platform.SurfaceEvent) {
		if ev.Kind == platform.SurfaceBlur {
			s.SetTextInput(platform.TextInputState{})
		}
	}
	s.focusOut()
	if want := []string{"in", "out"}; !slices.Equal(*calls, want) {
		t.Fatalf("after blur the IM context calls are %v, want %v", *calls, want)
	}
	if s.imActive || s.textInput {
		t.Fatalf("after blur: imActive %v, textInput %v; want both false", s.imActive, s.textInput)
	}
}

// TestIMFocusFollowsWidgetAndTextInputState: with the surface focused, a
// text input takes the context's focus once, NoInputMethod or an inactive
// state gives it up, and coming back focuses it again.
func TestIMFocusFollowsWidgetAndTextInputState(t *testing.T) {
	s, _, calls := imFocusSurface(t)
	s.focusIn()
	s.SetTextInput(platform.TextInputState{Active: true})
	s.SetTextInput(platform.TextInputState{Active: true})
	s.SetTextInput(platform.TextInputState{Active: true, NoInputMethod: true})
	if s.imActive {
		t.Fatal("the IM context kept its focus with NoInputMethod")
	}
	s.SetTextInput(platform.TextInputState{Active: true})
	s.SetTextInput(platform.TextInputState{Active: false})
	if want := []string{"in", "out", "in", "out"}; !slices.Equal(*calls, want) {
		t.Fatalf("IM context calls are %v, want %v", *calls, want)
	}
}

// TestIMFocusNeedsWidgetFocus: SetTextInput active before the surface has
// focus does not focus the IM context; a later focus-in with no text input
// leaves it unfocused; a blur without it focused does not unfocus it.
func TestIMFocusNeedsWidgetFocus(t *testing.T) {
	s, sink, calls := imFocusSurface(t)
	s.SetTextInput(platform.TextInputState{Active: true})
	if s.imActive || len(*calls) != 0 {
		t.Fatalf("unfocused surface focused the IM context: imActive %v, calls %v", s.imActive, *calls)
	}
	s.focusOut()
	if len(*calls) != 0 {
		t.Fatalf("blur unfocused the IM context: calls %v", *calls)
	}
	if len(sink.events) != 1 || sink.events[0].Kind != platform.SurfaceBlur {
		t.Fatalf("blur sent events %+v, want one SurfaceBlur", sink.events)
	}

	s, sink, calls = imFocusSurface(t)
	s.focusIn()
	if len(*calls) != 0 || s.imActive {
		t.Fatalf("focus-in with no text input focused the IM context: imActive %v, calls %v", s.imActive, *calls)
	}
	if len(sink.events) != 1 || sink.events[0].Kind != platform.SurfaceFocus {
		t.Fatalf("focus-in sent events %+v, want one SurfaceFocus", sink.events)
	}
}
