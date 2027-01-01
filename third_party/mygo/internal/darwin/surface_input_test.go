//go:build darwin && !ios

package darwin

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

type stubTextClient struct {
	sel      platform.TextSelection
	inserted []string
}

func (c *stubTextClient) TextForRange(r platform.TextRange) (string, platform.TextRange) {
	return "", r
}
func (c *stubTextClient) Selection() platform.TextSelection       { return c.sel }
func (c *stubTextClient) MarkedRange() (platform.TextRange, bool) { return platform.TextRange{}, false }
func (c *stubTextClient) ReplaceText(_ *platform.TextRange, s string) {
	c.inserted = append(c.inserted, s)
}
func (c *stubTextClient) SetMarkedText(_ *platform.TextRange, _ string, _ platform.TextRange) {
}
func (c *stubTextClient) UnmarkText() {}
func (c *stubTextClient) BoundsForRange(r platform.TextRange) (platform.RectF, platform.TextRange, bool) {
	return platform.RectF{X: 10, Y: 20, W: 1, H: 16}, r, true
}
func (c *stubTextClient) IndexForPoint(_, _ float64) (int, bool) { return 0, false }

func TestSurfaceInsertTextWhileBlurred(t *testing.T) {
	client := &stubTextClient{sel: platform.TextSelection{Range: platform.TextRange{Start: 3, End: 5}}}
	s := &surface{
		blurred: platform.TextInputState{Active: true, Client: client},
	}

	if got := s.selectedRange(); got != (nsRange{Location: 3, Length: 2}) {
		t.Fatalf("selectedRange while blurred = %+v, want {3 2}", got)
	}

	s.insertText("😀", nsRange{Location: nsNotFound})
	if len(client.inserted) != 1 || client.inserted[0] != "😀" {
		t.Fatalf("insertText while blurred delivered %q, want [😀]", client.inserted)
	}

	// Clearing blurred (e.g. on resignFirstResponder) disables fallback.
	s.blurred = platform.TextInputState{}
	if got := s.selectedRange(); got.Location != nsNotFound {
		t.Fatalf("selectedRange after clearing blurred = %+v, want nsNotFound", got)
	}
}

type keyDownHandler struct {
	platform.WindowHandler
	onEvent func(platform.SurfaceEvent) bool
}

func (h *keyDownHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if h.onEvent != nil {
		return h.onEvent(ev)
	}
	return false
}

// Moving focus into a text input inside an unhandled KeyPressed handler must
// route that same key event to the input method (or raw typing), and moving
// focus out of a text input must not route it (#4954).
func TestKeyDownReReadsTextInputAfterFocusMove(t *testing.T) {
	origInterpret := interpretKeys
	t.Cleanup(func() { interpretKeys = origInterpret })

	t.Run("focus moves into IME text input", func(t *testing.T) {
		var interpreted int
		interpretKeys = func(_, _ id) { interpreted++ }
		var s *surface
		h := &keyDownHandler{onEvent: func(ev platform.SurfaceEvent) bool {
			if ev.Kind == platform.KeyPressed {
				s.input = platform.TextInputState{Active: true}
			}
			return false
		}}
		s = &surface{w: &window{h: h}}
		s.handleKeyDown(0, 0, platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyP}, func() string { return "p" })
		if interpreted != 1 {
			t.Fatalf("interpretKeys called %d times, want 1", interpreted)
		}
	})

	t.Run("focus moves into NoInputMethod text input", func(t *testing.T) {
		var interpreted int
		interpretKeys = func(_, _ id) { interpreted++ }
		var gotText string
		var s *surface
		h := &keyDownHandler{onEvent: func(ev platform.SurfaceEvent) bool {
			switch ev.Kind {
			case platform.KeyPressed:
				s.input = platform.TextInputState{Active: true, NoInputMethod: true}
			case platform.TextInput:
				gotText += ev.Text
			}
			return false
		}}
		s = &surface{w: &window{h: h}}
		s.handleKeyDown(0, 0, platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyP}, func() string { return "p" })
		if interpreted != 0 || gotText != "p" {
			t.Fatalf("interpreted=%d text=%q, want 0 and %q", interpreted, gotText, "p")
		}
	})

	t.Run("handled key does not invoke IME", func(t *testing.T) {
		var interpreted int
		interpretKeys = func(_, _ id) { interpreted++ }
		var s *surface
		h := &keyDownHandler{onEvent: func(ev platform.SurfaceEvent) bool {
			if ev.Kind == platform.KeyPressed {
				s.input = platform.TextInputState{Active: true}
				*ev.Handled = true
				return true
			}
			return false
		}}
		s = &surface{w: &window{h: h}}
		s.handleKeyDown(0, 0, platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeySlash}, func() string { return "/" })
		if interpreted != 0 {
			t.Fatalf("interpretKeys called %d times, want 0", interpreted)
		}
	})

	t.Run("focus leaves text input", func(t *testing.T) {
		var interpreted int
		interpretKeys = func(_, _ id) { interpreted++ }
		var s *surface
		h := &keyDownHandler{onEvent: func(ev platform.SurfaceEvent) bool {
			if ev.Kind == platform.KeyPressed {
				s.input = platform.TextInputState{}
			}
			return false
		}}
		s = &surface{w: &window{h: h}, input: platform.TextInputState{Active: true}}
		s.handleKeyDown(0, 0, platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyP}, func() string { return "p" })
		if interpreted != 0 {
			t.Fatalf("interpretKeys called %d times, want 0", interpreted)
		}
	})
}
