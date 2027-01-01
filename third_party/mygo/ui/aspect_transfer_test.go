package ui

import (
	"image/color"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// MinHeight and MaxHeight bound the width a column stretches an element
// with an AspectRatio to, as CSS transfers min and max sizes through an
// aspect ratio to an automatic size (css-sizing-4 §4.4): the sizes
// Chrome lays out alike. A definite width
// is not bounded so (the note of §4.4), and a transferred least size
// gives way to a MaxWidth, a transferred most to a MinWidth.
func TestAspectRatioTransfersHeightBounds(t *testing.T) {
	for _, c := range []struct {
		name string
		row  bool
		s    sty.Attr
		w, h float32
	}{
		// WPT css-sizing/aspect-ratio/block-aspect-ratio-020: a box as wide as
		// its container, its height bounded, is as wide as that height makes it.
		{"stretched, most", false, sty.Of(sty.MaxHeight(100), sty.AspectRatio(2)), 200, 100},
		{"stretched, most not reached", false, sty.Of(sty.MaxHeight(1000), sty.AspectRatio(2)), 1000, 500},
		{"stretched, least", false, sty.Of(sty.MinHeight(300), sty.AspectRatio(4)), 1200, 300},
		{"least capped by MaxWidth", false, sty.Of(sty.MinHeight(300), sty.MaxWidth(500), sty.AspectRatio(2)), 500, 300},
		{"most floored by MinWidth", false, sty.Of(sty.MaxHeight(100), sty.MinWidth(500), sty.AspectRatio(2)), 500, 100},
		{"most below MaxWidth", false, sty.Of(sty.MaxHeight(100), sty.MaxWidth(600), sty.AspectRatio(2)), 200, 100},
		{"definite width", false, sty.Of(sty.Width(sty.Percent(100)), sty.MaxHeight(100), sty.AspectRatio(2)), 1000, 100},
		{"definite DIPs", false, sty.Of(sty.Width(600), sty.MaxHeight(100), sty.AspectRatio(2)), 600, 100},
		// In a row, an element is as wide as the row makes it, and its
		// ratio gives its height, as before 1.0 (TestLayoutFuzz), where CSS
		// would bound its width too (flex-aspect-ratio-039).
		{"grown in a row", true, sty.Of(sty.Grow(1), sty.MaxHeight(100), sty.AspectRatio(2)), 1000, 100},
	} {
		t.Run(c.name, func(t *testing.T) {
			tt := NewTester(func() {
				box := Column().Style(sty.Width(1000), sty.Height(800))
				if c.row {
					box = Row().Style(sty.Width(1000), sty.Height(800), sty.Align(sty.Start))
				}
				box.Children(func() { Box().Label("it").Style(c.s) })
			}, 1000, 800)
			wantBox(t, tt, "it", c.w, c.h)
		})
	}
}

// An Image at its picture's size that its style bounds keeps the
// picture's shape within them, as CSS's replaced elements do (CSS 2
// §10.4, the table of constraint violations): an <img> with max-width:
// 100% and max-height: 640px.
func TestBoundedImageKeepsItsShape(t *testing.T) {
	for _, c := range []struct {
		name   string
		pw, ph int
		room   float32
		s      sty.Attr
		w, h   float32
	}{
		{"unbounded", 800, 400, 1000, sty.Of(), 800, 400},
		{"too high", 800, 400, 1000, sty.Of(sty.MaxWidth(sty.Percent(100)), sty.MaxHeight(100)), 200, 100},
		{"too wide", 800, 400, 300, sty.Of(sty.MaxWidth(sty.Percent(100)), sty.MaxHeight(640)), 300, 150},
		{"both, the height more", 3000, 2000, 1000, sty.Of(sty.MaxWidth(sty.Percent(100)), sty.MaxHeight(200)), 300, 200},
		{"both, the width more", 3000, 1000, 600, sty.Of(sty.MaxWidth(sty.Percent(100)), sty.MaxHeight(640)), 600, 200},
		{"too small", 80, 40, 1000, sty.Of(sty.MinWidth(200)), 200, 100},
		{"too short", 80, 40, 1000, sty.Of(sty.MinHeight(100)), 200, 100},
		// Sized by the app, it is as its style says.
		{"sized", 800, 400, 1000, sty.Of(sty.Width(100), sty.MaxHeight(100)), 100, 100},
		{"its own ratio", 800, 400, 1000, sty.Of(sty.AspectRatio(1), sty.MaxHeight(100)), 800, 100},
	} {
		t.Run(c.name, func(t *testing.T) {
			tt := NewTester(func() {
				Column().Style(sty.Width(c.room), sty.Height(800), sty.Align(sty.Start)).Children(func() {
					Image(solidBitmap(c.pw, c.ph, color.RGBA{A: 255})).Label("it").Style(c.s)
				})
			}, 1000, 800)
			wantBox(t, tt, "it", c.w, c.h)
		})
	}
}

// A picture fitted to a card by its bounds alone, as wide as the card at
// most and 640 high at most, at its shape: on its first frame, as the
// card is resized and as the picture changes, without making a node.
func TestAPictureFitsACardByItsBounds(t *testing.T) {
	wide, tall := solidBitmap(3000, 1000, color.RGBA{A: 255}), solidBitmap(1000, 3000, color.RGBA{A: 255})
	pic := NewSignal[ImageSource](wide)
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Padding(20)).Children(func() {
			Image(pic.Get).Label("pic").Style(sty.MaxWidth(sty.Percent(100)), sty.MaxHeight(640))
		})
	}, 1040, 900)
	r := box(t, tt, "pic")
	if r.W != 1000 || r.H < 333.3 || r.H > 333.4 {
		t.Errorf("first frame: %v, want 1000×333.3", r)
	}
	made := tt.Stats().Made
	tt.Resize(640, 900)
	if r := box(t, tt, "pic"); r.W != 600 || r.H != 200 {
		t.Errorf("resized: %v, want 600×200", r)
	}
	pic.Set(tall)
	tt.Frame()
	if r := box(t, tt, "pic"); r.H != 640 || r.W < 213.3 || r.W > 213.4 {
		t.Errorf("a tall picture: %v, want 213.3×640", r)
	}
	tt.Resize(160, 900)
	if r := box(t, tt, "pic"); r.W != 120 || r.H != 360 {
		t.Errorf("a tall picture in a narrow card: %v, want 120×360", r)
	}
	if n := tt.Stats().Made - made; n != 0 {
		t.Errorf("made %d nodes", n)
	}
}

// The frame of the layout guide: as wide as its column, 640 high at most.
func TestAFrameAsWideAsItsColumn(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill)).Children(func() {
			Box().Label("frame").Style(sty.MaxHeight(640), sty.AspectRatio(16.0/9))
		})
	}, 800, 900)
	wantBox(t, tt, "frame", 800, 450)
	tt.Resize(1600, 900)
	r := box(t, tt, "frame")
	if r.H != 640 || r.W < 1137.7 || r.W > 1137.8 {
		t.Errorf("in a wide window: %v, want 1137.8×640", r)
	}
}
