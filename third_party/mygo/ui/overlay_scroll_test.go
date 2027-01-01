package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestOverlayDecorationLetsWheelThrough reproduces #4957: a plain
// full-window decoration Box in ui.Overlay (or over a ScrollView in the
// same tree) takes no scroll handler and has no scroll container, so
// wheel, keyboard and touch scrolling reach the ScrollView underneath
// just as clicks and hover already do.
func TestOverlayDecorationLetsWheelThrough(t *testing.T) {
	var content Element
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				content = Box().Style(style.Height(2000), style.NoShrink(true))
			})
			Overlay(func() {
				Box().Style(
					style.Position(style.Absolute),
					style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
					style.BorderWidth(1),
				)
			})
		})
	}, 400, 300)
	tt.Frame()
	before := content.Bounds().Y
	tt.Wheel(Point{X: 200, Y: 150}, 0, 120, false, 0)
	tt.Advance(time.Second)
	if got := content.Bounds().Y; got >= before {
		t.Fatalf("wheel over Overlay decoration box: content Y = %v, want < %v", got, before)
	}

	// Precise scroll also reaches the ScrollView underneath.
	afterWheel := content.Bounds().Y
	tt.Scroll(Point{X: 200, Y: 150}, 0, 80)
	if got := content.Bounds().Y; got >= afterWheel {
		t.Fatalf("precise scroll over Overlay decoration box: content Y = %v, want < %v", got, afterWheel)
	}

	// Keyboard scrolling over the pointer also reaches the ScrollView.
	afterPrecise := content.Bounds().Y
	tt.MoveTo(Point{X: 200, Y: 150})
	tt.Key(0, KeyPageDown)
	if got := content.Bounds().Y; got >= afterPrecise {
		t.Fatalf("PageDown over Overlay decoration box: content Y = %v, want < %v", got, afterPrecise)
	}

	// Touch panning also reaches the ScrollView underneath.
	afterKey := content.Bounds().Y
	tt.FingerDown(Point{X: 200, Y: 200})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{X: 200, Y: 120})
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{X: 200, Y: 120})
	tt.Frame()
	if got := content.Bounds().Y; got >= afterKey {
		t.Fatalf("touch pan over Overlay decoration box: content Y = %v, want < %v", got, afterKey)
	}
}

// TestSiblingDecorationLetsWheelThrough checks that a plain decoration
// Box positioned over a ScrollView in the same tree (e.g. a border or
// fade gradient in a ZStack) also lets the wheel reach the ScrollView.
func TestSiblingDecorationLetsWheelThrough(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		ZStack().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
			Box().Style(
				style.Position(style.Absolute),
				style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.BorderWidth(1),
			)
		})
	}, 400, 300)
	tt.Scroll(Point{X: 200, Y: 150}, 0, 120)
	if s.Y() != 120 {
		t.Fatalf("scroll over sibling decoration box: y = %v, want 120", s.Y())
	}
}

// TestOverlayScrollLayerBoundaries checks that modal layers, anchored
// panels, and an Overlay's own scroll containers still keep the wheel
// from scrolling what is behind them, while a decoration Overlay above a
// Dialog reaches the Dialog's ScrollView and an Overlay OnScroll handler
// controls whether the wheel passes on.
func TestOverlayScrollLayerBoundaries(t *testing.T) {
	t.Run("modal dialog blocks wheel behind it", func(t *testing.T) {
		bg := NewScrollState()
		open := NewSignal(true)
		tt := NewTester(func() {
			ScrollView().TrackScroll(bg).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
			Dialog(open, func(panel Element) {
				Text("Confirm?")
				Button("OK")
			})
		}, 400, 300)
		tt.Scroll(Point{X: 20, Y: 20}, 0, 120)
		tt.Scroll(Point{X: 200, Y: 150}, 0, 120)
		if bg.Y() != 0 {
			t.Fatalf("wheel over modal Dialog scrolled background to %v", bg.Y())
		}
	})

	t.Run("decoration overlay above modal dialog scrolls dialog", func(t *testing.T) {
		bg, dlg := NewScrollState(), NewScrollState()
		open := NewSignal(true)
		tt := NewTester(func() {
			ScrollView().TrackScroll(bg).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
			Dialog(open, func(panel Element) {
				ScrollView().TrackScroll(dlg).Style(style.Width(200), style.Height(150)).Children(func() {
					Box().Style(style.Height(1000), style.NoShrink(true))
				})
			})
			Overlay(func() {
				Box().Style(
					style.Position(style.Absolute),
					style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
					style.BorderWidth(1),
				)
			})
		}, 400, 300)
		tt.Scroll(Point{X: 200, Y: 150}, 0, 80)
		if dlg.Y() != 80 || bg.Y() != 0 {
			t.Fatalf("wheel over dialog under decoration overlay: dlg=%v bg=%v, want 80, 0", dlg.Y(), bg.Y())
		}
		// Outside the dialog panel (on the modal backdrop), background still stays blocked.
		tt.Scroll(Point{X: 10, Y: 10}, 0, 80)
		if bg.Y() != 0 {
			t.Fatalf("wheel over modal backdrop under decoration overlay scrolled bg to %v", bg.Y())
		}
	})

	t.Run("popover blocks wheel inside panel and passes outside", func(t *testing.T) {
		bg := NewScrollState()
		open := NewSignal(true)
		var panelBox Element
		tt := NewTester(func() {
			ScrollView().TrackScroll(bg).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				anchor := Button("More").Style(style.Width(80), style.Height(30))
				Popover(anchor, open, func(panel Element) {
					panelBox = panel.Style(style.Width(160), style.Height(100))
					Text("Popover content")
				})
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
		}, 400, 300)
		pb := panelBox.Bounds()
		tt.Scroll(pb.Center(), 0, 100)
		if bg.Y() != 0 {
			t.Fatalf("wheel inside Popover panel scrolled background to %v", bg.Y())
		}
		tt.Scroll(Point{X: 350, Y: 250}, 0, 100)
		if bg.Y() != 100 {
			t.Fatalf("wheel outside Popover panel scrolled background to %v, want 100", bg.Y())
		}
	})

	t.Run("overlay scroll view takes wheel and stops at its end", func(t *testing.T) {
		bg, fg := NewScrollState(), NewScrollState()
		tt := NewTester(func() {
			ScrollView().TrackScroll(bg).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
			Overlay(func() {
				ScrollView().TrackScroll(fg).Style(
					style.Position(style.Absolute),
					style.Left(50), style.Top(50), style.Width(200), style.Height(100),
				).Children(func() {
					Box().Style(style.Height(200), style.NoShrink(true))
				})
			})
		}, 400, 300)
		tt.Scroll(Point{X: 100, Y: 100}, 0, 80)
		if fg.Y() != 80 || bg.Y() != 0 {
			t.Fatalf("wheel in overlay ScrollView: fg=%v bg=%v, want 80, 0", fg.Y(), bg.Y())
		}
		// Reaching the bottom of fg must not leak scroll to bg.
		tt.Scroll(Point{X: 100, Y: 100}, 0, 50)
		tt.Scroll(Point{X: 100, Y: 100}, 0, 50)
		if fg.Y() != 100 || bg.Y() != 0 {
			t.Fatalf("wheel past overlay ScrollView end: fg=%v bg=%v, want 100, 0", fg.Y(), bg.Y())
		}
		// Outside fg, bg scrolls.
		tt.Scroll(Point{X: 10, Y: 10}, 0, 60)
		if bg.Y() != 60 {
			t.Fatalf("wheel outside overlay ScrollView: bg=%v, want 60", bg.Y())
		}
	})

	t.Run("overlay OnScroll takes when returning true and passes when false", func(t *testing.T) {
		bg := NewScrollState()
		take := NewSignal(true)
		var saw int
		tt := NewTester(func() {
			ScrollView().TrackScroll(bg).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
			Overlay(func() {
				Box().Style(
					style.Position(style.Absolute),
					style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				).OnScroll(func(ScrollEvent) bool {
					saw++
					return take.Peek()
				})
			})
		}, 400, 300)
		tt.Scroll(Point{X: 200, Y: 150}, 0, 100)
		if saw != 1 || bg.Y() != 0 {
			t.Fatalf("overlay OnScroll returned true: saw=%d bg=%v, want 1, 0", saw, bg.Y())
		}
		take.Set(false)
		tt.Scroll(Point{X: 200, Y: 150}, 0, 100)
		if saw != 2 || bg.Y() != 100 {
			t.Fatalf("overlay OnScroll returned false: saw=%d bg=%v, want 2, 100", saw, bg.Y())
		}
	})

	t.Run("disabled overlay scroll view blocks background scroll", func(t *testing.T) {
		bg, fg := NewScrollState(), NewScrollState()
		tt := NewTester(func() {
			ScrollView().TrackScroll(bg).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
			Overlay(func() {
				ScrollView().TrackScroll(fg).Disabled(true).Style(
					style.Position(style.Absolute),
					style.Left(50), style.Top(50), style.Width(200), style.Height(100),
				).Children(func() {
					Box().Style(style.Height(500), style.NoShrink(true))
				})
			})
		}, 400, 300)
		tt.Scroll(Point{X: 100, Y: 100}, 0, 80)
		if fg.Y() != 0 || bg.Y() != 0 {
			t.Fatalf("wheel over disabled overlay ScrollView: fg=%v bg=%v, want 0, 0", fg.Y(), bg.Y())
		}
	})

	t.Run("overlay slider keeps touch drag over background scroll view", func(t *testing.T) {
		bg := NewScrollState()
		val := NewSignal(0.5)
		var sl Element
		tt := NewTester(func() {
			ScrollView().TrackScroll(bg).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
			Overlay(func() {
				sl = Slider(val, 0, 1).Style(
					style.Position(style.Absolute),
					style.Left(50), style.Top(100), style.Width(200),
				)
			})
		}, 400, 300)
		r := sl.Bounds()
		start := Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
		tt.FingerDown(start)
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{X: start.X + 40, Y: start.Y})
		tt.Advance(16 * time.Millisecond)
		tt.FingerUp(Point{X: start.X + 40, Y: start.Y})
		if val.Peek() <= 0.5 || bg.Y() != 0 {
			t.Fatalf("touch drag on overlay slider: val=%v bg=%v, want >0.5, 0", val.Peek(), bg.Y())
		}
	})
}
