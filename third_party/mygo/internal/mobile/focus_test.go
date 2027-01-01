package mobile

import (
	"slices"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// focusWindow tracks WindowHandler focus/blur callbacks and SurfaceFocus /
// SurfaceBlur events, optionally mirroring ui's unfocused + updateTextInput
// state machine (ui/windowstate.go + ui/input.go + ui/textinput.go).
type focusWindow struct {
	platform.WindowHandler
	w         *window
	mu        sync.Mutex
	events    []platform.SurfaceEventKind
	unfocused bool
	hasEditor bool
}

func (fw *focusWindow) Focused() {}

func (fw *focusWindow) Blurred() {
	// Mirror ui/windowstate.go activeChanged(): becoming inactive marks
	// unfocused true and deactivates text input if SurfaceBlur did not yet.
	if !fw.unfocused {
		fw.unfocused = true
		fw.updateTextInput()
	}
}

func (fw *focusWindow) Resized() {}
func (fw *focusWindow) Closed()  {}

func (fw *focusWindow) SurfaceEvent(ev platform.SurfaceEvent) bool {
	fw.mu.Lock()
	fw.events = append(fw.events, ev.Kind)
	fw.mu.Unlock()
	switch ev.Kind {
	case platform.SurfaceBlur:
		fw.unfocused = true
		fw.updateTextInput()
	case platform.SurfaceFocus:
		fw.unfocused = false
		fw.updateTextInput()
	}
	return false
}

func (fw *focusWindow) updateTextInput() {
	if fw.w == nil || fw.w.s == nil {
		return
	}
	if !fw.hasEditor || fw.unfocused {
		fw.w.s.SetTextInput(platform.TextInputState{})
		return
	}
	fw.w.s.SetTextInput(platform.TextInputState{Active: true, Client: &textClient{}})
}

func (fw *focusWindow) focusEvents() []platform.SurfaceEventKind {
	fw.mu.Lock()
	defer fw.mu.Unlock()
	var out []platform.SurfaceEventKind
	for _, k := range fw.events {
		if k == platform.SurfaceFocus || k == platform.SurfaceBlur {
			out = append(out, k)
		}
	}
	return out
}

func (fw *focusWindow) clearEvents() {
	fw.mu.Lock()
	fw.events = nil
	fw.mu.Unlock()
}

type noopTabsHandler struct{}

func (noopTabsHandler) TabSelected(int) {}

type textInputCall struct {
	id     int
	active bool
	show   int
}

func textInputCalls(h *fakeHost) []textInputCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []textInputCall
	for i, op := range h.calls {
		if op != wire.CallSetTextInput {
			continue
		}
		r := wire.Reader{Buf: h.msgs[i]}
		r.Uvarint()
		out = append(out, textInputCall{id: r.Int(), active: r.Bool(), show: r.Int()})
	}
	return out
}

func clearHostCalls(h *fakeHost) {
	h.mu.Lock()
	h.calls = nil
	h.msgs = nil
	h.mu.Unlock()
}

func encodeTabSelected(tabID, index int) []byte {
	return encodeEvent(func(w *wire.Writer) {
		w.Uvarint(wire.EventTabSelected)
		w.Int(tabID)
		w.Int(index)
	})
}

func encodeWindowFront(id int) []byte {
	return encodeEvent(func(w *wire.Writer) {
		w.Uvarint(wire.EventWindowFront)
		w.Int(id)
	})
}

// TestTabSwitchSurfaceFocus verifies #4986: NewTabs focuses the front tab and
// blurs non-front tabs, switching tabs dispatches SurfaceBlur to the old tab
// and SurfaceFocus to the newly selected tab so ui clears e.unfocused and
// text inputs keep opening the soft keyboard, and programmatic Select sends
// SelectTab before reactivating text input on the target tab.
func TestTabSwitchSurfaceFocus(t *testing.T) {
	b, h := startBackend(t)
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallCreateWindow {
			var w wire.Writer
			w.String("")
			w.Int(0)
			return w.Buf
		}
		return nil
	}

	fw1, fw2, fw3 := &focusWindow{}, &focusWindow{hasEditor: true}, &focusWindow{}
	var bar *tabBar
	onMain(b, func() {
		var err error
		for _, fw := range []*focusWindow{fw1, fw2, fw3} {
			fw.w, err = b.newWindow(&platform.WindowOptions{Surface: true}, fw)
			if err != nil {
				t.Fatal(err)
			}
		}
		tb, err := b.NewTabs([]platform.Tab{
			{Title: "One", Window: fw1.w},
			{Title: "Two", Window: fw2.w},
			{Title: "Three", Window: fw3.w},
		}, noopTabsHandler{})
		if err != nil {
			t.Fatal(err)
		}
		bar = tb.(*tabBar)
	})
	t.Cleanup(func() {
		onMain(b, func() {
			fw1.w.Close()
			fw2.w.Close()
			fw3.w.Close()
		})
	})
	h.onUI(func() {})

	if got := fw1.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceFocus}) {
		t.Fatalf("after NewTabs, tab 1 = %v, want [SurfaceFocus]", got)
	}
	if got := fw2.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceBlur}) {
		t.Fatalf("after NewTabs, tab 2 = %v, want [SurfaceBlur]", got)
	}
	if got := fw3.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceBlur}) {
		t.Fatalf("after NewTabs, tab 3 = %v, want [SurfaceBlur]", got)
	}
	// Hidden tab 2 (with an AutoFocus editor) must not steal text input while tab 1 is in front.
	if calls := textInputCalls(h); slices.ContainsFunc(calls, func(c textInputCall) bool { return c.id == fw2.w.id && c.active }) {
		t.Fatalf("hidden tab 2 stole text input before being selected: %+v", calls)
	}
	clearHostCalls(h)

	// Focus an editor in Tab 1: keyboard opens.
	onMain(b, func() {
		fw1.hasEditor = true
		fw1.updateTextInput()
	})
	h.onUI(func() {})
	if calls := textInputCalls(h); !slices.ContainsFunc(calls, func(c textInputCall) bool { return c.id == fw1.w.id && c.active }) {
		t.Fatalf("tab 1 editor did not activate text input: %+v", calls)
	}
	clearHostCalls(h)

	// Switch to Tab 3 via host tab bar selection: Tab 1 blurs (closes keyboard),
	// Tab 3 focuses so focusing an editor there activates text input.
	deliver(encodeTabSelected(bar.id, 2), false)
	settle(h)
	h.onUI(func() {})
	if calls := textInputCalls(h); !slices.ContainsFunc(calls, func(c textInputCall) bool { return c.id == fw1.w.id && !c.active }) {
		t.Fatalf("switching to tab 3 did not deactivate tab 1 text input: %+v", calls)
	}
	clearHostCalls(h)

	onMain(b, func() {
		fw3.hasEditor = true
		fw3.updateTextInput()
	})
	h.onUI(func() {})
	if calls := textInputCalls(h); !slices.ContainsFunc(calls, func(c textInputCall) bool { return c.id == fw3.w.id && c.active }) {
		t.Fatalf("initially non-front tab 3 did not activate text input: %+v", calls)
	}
	clearHostCalls(h)

	// Switch back to Tab 1 via host tab bar selection: Tab 3 blurs, Tab 1 focuses
	// and reactivates its editor.
	deliver(encodeTabSelected(bar.id, 0), false)
	settle(h)
	h.onUI(func() {})
	gotBack := textInputCalls(h)
	if !slices.ContainsFunc(gotBack, func(c textInputCall) bool { return c.id == fw3.w.id && !c.active }) {
		t.Fatalf("switching back to tab 1 did not deactivate tab 3 text input: %+v", gotBack)
	}
	if !slices.ContainsFunc(gotBack, func(c textInputCall) bool { return c.id == fw1.w.id && c.active }) {
		t.Fatalf("switching back to tab 1 did not reactivate tab 1 text input: %+v", gotBack)
	}
	clearHostCalls(h)

	// Programmatic Select(1) sends CallSelectTab BEFORE Tab 2's CallSetTextInput(Active: true)
	// so the native host makes Tab 2's view visible before requesting IME focus.
	onMain(b, func() { bar.Select(1) })
	h.onUI(func() {})
	h.mu.Lock()
	selectIdx, tab2ActiveIdx := -1, -1
	for i, op := range h.calls {
		if op == wire.CallSelectTab && selectIdx < 0 {
			selectIdx = i
		}
		if op == wire.CallSetTextInput {
			r := wire.Reader{Buf: h.msgs[i]}
			r.Uvarint()
			id, active := r.Int(), r.Bool()
			if id == fw2.w.id && active && tab2ActiveIdx < 0 {
				tab2ActiveIdx = i
			}
		}
	}
	h.mu.Unlock()
	if selectIdx < 0 || tab2ActiveIdx < 0 || selectIdx > tab2ActiveIdx {
		t.Fatalf("Select(1) call order: selectIdx=%d tab2ActiveIdx=%d, want select before active text input", selectIdx, tab2ActiveIdx)
	}
}

// TestSurfaceFocusBlurAcrossNavigation verifies that Show, Hide, PushWindow,
// PresentSheet, Close, and EventWindowFront dispatch SurfaceBlur and SurfaceFocus
// to surface windows when focus moves between them.
func TestSurfaceFocusBlurAcrossNavigation(t *testing.T) {
	b, h := startBackend(t)
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallCreateWindow {
			var w wire.Writer
			w.String("")
			w.Int(0)
			return w.Buf
		}
		return nil
	}

	root, pushed, sheet, other := &focusWindow{}, &focusWindow{}, &focusWindow{}, &focusWindow{}
	onMain(b, func() {
		var err error
		for _, pair := range []struct {
			fw   *focusWindow
			opts platform.WindowOptions
		}{
			{root, platform.WindowOptions{Surface: true}},
			{pushed, platform.WindowOptions{Surface: true}},
			{sheet, platform.WindowOptions{Surface: true}},
			{other, platform.WindowOptions{Surface: true, OwnScene: true}},
		} {
			pair.fw.w, err = b.newWindow(&pair.opts, pair.fw)
			if err != nil {
				t.Fatal(err)
			}
		}

		// Show root -> SurfaceFocus.
		root.w.Show()
		if got := root.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceFocus}) {
			t.Fatalf("after Show(root): %v, want [SurfaceFocus]", got)
		}
		root.clearEvents()

		// Push child over root -> root blurs, pushed focuses.
		b.PushWindow(root.w, pushed.w, false)
		if got := root.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceBlur}) {
			t.Fatalf("after PushWindow, root = %v, want [SurfaceBlur]", got)
		}
		if got := pushed.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceFocus}) {
			t.Fatalf("after PushWindow, pushed = %v, want [SurfaceFocus]", got)
		}
		root.clearEvents()
		pushed.clearEvents()

		// Present sheet over pushed -> pushed blurs, sheet focuses.
		b.PresentSheet(pushed.w, sheet.w, platform.SheetOptions{Detents: []float64{1}}, false, nil)
		if got := pushed.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceBlur}) {
			t.Fatalf("after PresentSheet, pushed = %v, want [SurfaceBlur]", got)
		}
		if got := sheet.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceFocus}) {
			t.Fatalf("after PresentSheet, sheet = %v, want [SurfaceFocus]", got)
		}
		pushed.clearEvents()
		sheet.clearEvents()

		// Dismissing/closing sheet restores focus to pushed.
		sheet.w.Close()
		if got := pushed.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceFocus}) {
			t.Fatalf("after sheet.Close, pushed = %v, want [SurfaceFocus]", got)
		}
		pushed.clearEvents()

		// Popping/closing pushed restores focus to root.
		pushed.w.Close()
		if got := root.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceFocus}) {
			t.Fatalf("after pushed.Close, root = %v, want [SurfaceFocus]", got)
		}
		root.clearEvents()

		// Show another scene window -> root blurs, other focuses.
		other.w.Show()
		if got := root.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceBlur}) {
			t.Fatalf("after other.Show, root = %v, want [SurfaceBlur]", got)
		}
		if got := other.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceFocus}) {
			t.Fatalf("after other.Show, other = %v, want [SurfaceFocus]", got)
		}
		root.clearEvents()
		other.clearEvents()
	})

	// Host brings root scene back to front -> other blurs, root focuses.
	deliver(encodeWindowFront(root.w.id), false)
	settle(h)
	if got := other.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceBlur}) {
		t.Fatalf("after EventWindowFront(root), other = %v, want [SurfaceBlur]", got)
	}
	if got := root.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceFocus}) {
		t.Fatalf("after EventWindowFront(root), root = %v, want [SurfaceFocus]", got)
	}

	onMain(b, func() {
		root.clearEvents()
		other.clearEvents()
		// Hiding root blurs it and restores focus to other.
		root.w.Hide()
		if got := root.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceBlur}) {
			t.Fatalf("after root.Hide, root = %v, want [SurfaceBlur]", got)
		}
		if got := other.focusEvents(); !slices.Equal(got, []platform.SurfaceEventKind{platform.SurfaceFocus}) {
			t.Fatalf("after root.Hide, other = %v, want [SurfaceFocus]", got)
		}
		root.w.Close()
		other.w.Close()
	})
}
