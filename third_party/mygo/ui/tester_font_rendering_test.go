package ui

import (
	"bytes"
	"fmt"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"
	"weak"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
)

// TesterOptions.FontRendering applies desktop font rendering settings to a
// Tester before its first frame on Linux (Pango), while leaving other engines
// unaffected, and the text system pool resets them for the next Tester (#4390).
func TestTesterFontRendering(t *testing.T) {
	const family = "MyGo Tester FontRendering"
	if err := RegisterFont(goregular.TTF, family); err != nil {
		t.Fatal(err)
	}
	words := []string{"1", "Cancel", "Save changes", "The quick brown fox"}
	whole := func(v float32) bool { return v == float32(math.Round(float64(v))) }

	var measuredW, measuredH float32
	view := func() {
		l := Current().ShapeText("Cancel", style.Of(style.Font(family), style.FontSize(14)), 300)
		measuredW, measuredH = l.Width, l.Height
		Column().Style(style.Align(style.Start)).Children(func() {
			for _, w := range words {
				Text(w).Style(style.Font(family), style.FontSize(14))
			}
		})
	}

	// Zero value works everywhere; on Linux it uses GTK 4's automatic
	// (unhinted) rendering.
	auto := NewTester(view, 300, 200)
	defer auto.Close()
	if runtime.GOOS == "linux" {
		if whole(measuredW) && whole(measuredH) {
			t.Errorf("default Tester MeasureText = %v×%v (whole pixels), want unhinted", measuredW, measuredH)
		}
		fractional := 0
		for _, w := range words {
			r, ok := auto.Find(w)
			if !ok {
				t.Fatalf("missing %q", w)
			}
			if !whole(r.W) || !whole(r.H) {
				fractional++
			}
		}
		if fractional == 0 {
			t.Error("default Tester laid out all words in whole pixels, want unhinted")
		}
	}

	// HintMetrics: true gives whole-pixel layout on Linux, visible even to
	// MeasureText during the view's first run.
	hinted := NewTesterWith(view, 300, 200, TesterOptions{
		FontRendering: FontRendering{Antialias: "gray", Hinting: "slight", HintMetrics: true},
	})
	defer hinted.Close()
	if runtime.GOOS == "linux" {
		if !whole(measuredW) || !whole(measuredH) {
			t.Errorf("hinted Tester MeasureText = %v×%v, want whole pixels", measuredW, measuredH)
		}
		for _, w := range words {
			r, ok := hinted.Find(w)
			if !ok {
				t.Fatalf("missing %q", w)
			}
			if !whole(r.W) || !whole(r.H) {
				t.Errorf("hinted Tester %q box = %v×%v, want whole pixels", w, r.W, r.H)
			}
		}
	}

	// HintMetrics alone (fontconfig defaults for antialias/hinting) also
	// lays text out in whole pixels on Linux.
	hintOnly := NewTesterWith(view, 300, 200, TesterOptions{
		FontRendering: FontRendering{HintMetrics: true},
	})
	defer hintOnly.Close()
	if runtime.GOOS == "linux" {
		if !whole(measuredW) || !whole(measuredH) {
			t.Errorf("HintMetrics-only Tester MeasureText = %v×%v, want whole pixels", measuredW, measuredH)
		}
		for _, w := range words {
			r, ok := hintOnly.Find(w)
			if !ok {
				t.Fatalf("missing %q", w)
			}
			if !whole(r.W) || !whole(r.H) {
				t.Errorf("HintMetrics-only Tester %q box = %v×%v, want whole pixels", w, r.W, r.H)
			}
		}
	}

	// Subpixel antialiasing draws into the color atlas on an opaque background.
	subpixel := NewTesterWith(func() {
		Column().Style(style.Background(style.RGB(255, 255, 255)), style.Padding(8)).Children(func() {
			Text("Cancel").Style(style.Font(family), style.FontSize(14), style.TextColor(style.RGB(0, 0, 0)))
		})
	}, 200, 80, TesterOptions{
		FontRendering: FontRendering{Antialias: "subpixel", Hinting: "slight", Subpixels: "rgb", HintMetrics: true},
	})
	defer subpixel.Close()
	if runtime.GOOS == "linux" {
		if subpixel.e.text.ColorAtlas.Version() == 0 {
			t.Error("subpixel Tester did not rasterize into ColorAtlas")
		}
	}
}

// A pooled text system whose previous Tester set TesterOptions.FontRendering
// resets back to GTK 4's automatic rendering for the next Tester (#4390).
func TestReusedTextSystemResetsFontRendering(t *testing.T) {
	const family = "MyGo Tester Pool FontRendering"
	if err := RegisterFont(goregular.TTF, family); err != nil {
		t.Fatal(err)
	}
	view := func() {
		Column().Style(style.Background(style.RGB(255, 255, 255)), style.Padding(8), style.Align(style.Start)).Children(func() {
			Text("The quick brown fox").Style(style.Font(family), style.FontSize(14), style.TextColor(style.RGB(0, 0, 0)))
		})
	}
	keepIdleTesterTexts(t, 1<<20)
	before := NewTester(view, 300, 80)
	beforeRect, _ := before.Find("The quick brown fox")
	beforePix := slices.Clone(before.Image().Pix)
	before.Close()

	left := func() weak.Pointer[text.System] {
		tt := NewTesterWith(view, 300, 80, TesterOptions{
			FontRendering: FontRendering{Antialias: "subpixel", Hinting: "full", Subpixels: "rgb", HintMetrics: true},
		})
		s := tt.e.text
		tt.Close()
		return weak.Make(s)
	}()
	wait.Until(t, "the text system of an unreachable Tester to be idle", func() bool {
		runtime.GC()
		return testerTextIdle(left.Value())
	})
	// Force the next Tester to take the exact text system left behind.
	s := left.Value()
	testerTexts.mu.Lock()
	i := slices.Index(testerTexts.idle, s)
	testerTexts.idle = append(slices.Delete(testerTexts.idle, i, i+1), s)
	testerTexts.mu.Unlock()

	after := NewTester(view, 300, 80)
	defer after.Close()
	if after.e.text != s {
		t.Fatal("the Tester did not take the text system left")
	}
	afterRect, _ := after.Find("The quick brown fox")
	if afterRect != beforeRect {
		t.Errorf("reused text system box = %v, want %v (from fresh Tester)", afterRect, beforeRect)
	}
	if !bytes.Equal(beforePix, after.Image().Pix) {
		t.Error("reused text system drew different pixels than a fresh Tester")
	}
}

// Sliding unhinted text on Linux rasterizes glyphs at up to four subpixel
// positions; doing so must not incur thousands of per-glyph allocations (#4943).
func TestSlidingTextGlyphAllocs(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux Pango font rendering")
	}
	if raceEnabled {
		t.Skip("race detector allocates")
	}
	const family = "MyGo Tester Sliding Allocs"
	if err := RegisterFont(goregular.TTF, family); err != nil {
		t.Fatal(err)
	}
	run := func(mode string, fr FontRendering) uint64 {
		x := NewSignal(float32(0))
		view := func() {
			Column().Children(func() {
				for i := range 20 {
					row := Box().Children(func() {
						Text(fmt.Sprintf("Row %d: The quick brown fox jumps over the lazy dog 0123456789", i)).Style(style.Font(family))
					})
					if mode == "offset" {
						row.Style(style.Left(x.Get))
					} else {
						row.Style(LivePose(func() style.Transform { return style.Transform{X: x.Get()} }))
					}
				}
			})
		}
		w := NewTesterWith(view, 800, 600, TesterOptions{FontRendering: fr})
		defer w.Close()
		w.Frame()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for i := range 40 {
			x.Set(float32(i) * 0.3)
			w.Advance(16 * time.Millisecond)
		}
		runtime.ReadMemStats(&after)
		return after.Mallocs - before.Mallocs
	}
	hinted := FontRendering{Antialias: "gray", Hinting: "medium", HintMetrics: true}
	for _, mode := range []string{"offset", "pose"} {
		h := run(mode, hinted)
		u := run(mode, FontRendering{})
		// Unhinted rasterizes 3 extra subpixel phases per glyph; with
		// zero-alloc rasterization and slab-allocated atlas entries, the
		// overhead over hinted is a few dozen allocations at most, not
		// thousands.
		if u > h+100 {
			t.Errorf("%s sliding text: unhinted=%d allocs, hinted=%d allocs (delta %d > 100)", mode, u, h, int64(u)-int64(h))
		}
	}
}
