package ui

import (
	"bytes"
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// movedText is a text laid out at (left, top) DIPs, posed by pose.
func movedText(left, top float32, pose func() style.Transform) Element {
	return Text("Sharp text 0123").Style(style.Position(style.Absolute), style.Left(left), style.Top(top),
		style.FontSize(14), style.TextColor(style.RGB(0, 0, 0)), style.Pose(pose))
}

// settled makes view on a transparent window w×h DIPs at scale pixels a
// DIP, once it asks for no more frames: the window's scale, set after it
// first painted, moved what its poses move. On an opaque background, text
// laid out has subpixel glyphs where the system draws them, as Windows
// does, and text under a transform gray ones (Painter.lcd): here both are
// gray, and only their places tell them apart.
func settled(t *testing.T, view func(), w, h, scale float32) *Tester {
	t.Helper()
	tt := NewTester(func() {
		cur().Root().Style(style.Background(style.Transparent))
		view()
	}, w, h)
	tt.SetScale(scale)
	for n := 0; step(tt); n++ {
		if n > 60 {
			t.Fatal("the window does not stop asking for frames")
		}
	}
	return tt
}

// TestRestingMovedTextIsAsLaidOut: text a pose moves, by a fraction of a
// pixel at a display's scale of 1.25 or 1.5, or a Painter.Transform, shows
// at rest the pixels of the text laid out there.
func TestRestingMovedTextIsAsLaidOut(t *testing.T) {
	still := func() style.Transform { return style.Transform{} }
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, at := range []Point{{20, 20}, {21, 21}, {33, 47}, {20.3, 21.7}} {
			name := fmt.Sprintf("scale %v, moved to %v", scale, at)
			laid := settled(t, func() { movedText(at.X, at.Y, still) }, 240, 100, scale)
			posed := settled(t, func() {
				movedText(0, 0, func() style.Transform { return style.Transform{X: at.X, Y: at.Y} })
			}, 240, 100, scale)
			if !bytes.Equal(posed.Image().Pix, laid.Image().Pix) {
				t.Errorf("%s: a pose draws other pixels than the text laid out there", name)
			}
			draw := func(moved bool) []byte {
				tt := settled(t, func() {
					Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
						l := p.ShapeText("Sharp text 0123", style.FontSize(14), 0)
						if !moved {
							p.Text(l, at.X, at.Y, style.RGB(0, 0, 0))
							return
						}
						p.Transform(Matrix{A: 1, D: 1, X: at.X, Y: at.Y}, func() { p.Text(l, 0, 0, style.RGB(0, 0, 0)) })
					})
				}, 240, 100, scale)
				return bytes.Clone(tt.Image().Pix)
			}
			if !bytes.Equal(draw(true), draw(false)) {
				t.Errorf("%s: Painter.Transform draws other pixels than the text drawn there", name)
			}
		}
	}
}

// TestMovingTextRestsOnPixels: text moves between pixels while its pose
// changes, evenly, and lies on them the frame after it stops, which asks
// for no more. A text painted at rest before it moved, and one no pose
// scales any more, do the same.
func TestMovingTextRestsOnPixels(t *testing.T) {
	for _, scaled := range []bool{false, true} {
		pose := NewSignal(style.Transform{})
		if scaled {
			pose.Set(fromCorner(1.6))
		}
		tt := newScaleTester(func() { movedText(20, 20, pose.Get) }, 300, 200, 1.5)
		moves := func() bool {
			ops := glyphOps(tt.scene())
			if len(ops) != 1 {
				t.Fatalf("scaled %v: %d ops of glyphs, want 1", scaled, len(ops))
			}
			return ops[0].Transform.Set
		}
		if scaled {
			pose.Set(style.Transform{})
			for n := 0; step(tt); n++ {
				if n > 60 {
					t.Fatal("the text does not settle")
				}
			}
		}
		for i := range 5 {
			pose.Set(style.Transform{X: 1.1 + float32(i)*0.3, Y: 2.1 + float32(i)*0.3})
			more := step(tt)
			if !moves() {
				t.Errorf("scaled %v, frame %d: moving, the glyphs jump onto whole pixels", scaled, i)
			}
			if !more {
				t.Errorf("scaled %v, frame %d: moving, the text asks for no frame to rest in", scaled, i)
			}
		}
		more := step(tt)
		if moves() {
			t.Errorf("scaled %v: at rest, the glyphs are drawn between pixels", scaled)
		}
		if more || step(tt) {
			t.Errorf("scaled %v: at rest, the window asks for frames", scaled)
		}
	}
}

// TestRestingMovedLayerOnPixels: what Cache, or an opacity, keeps in a
// layer is drawn on whole pixels where a pose moves it by a fraction of
// one, at rest, and between them while it moves.
func TestRestingMovedLayerOnPixels(t *testing.T) {
	for _, group := range []bool{false, true} {
		y := NewSignal[float32](21)
		tt := settled(t, func() {
			card := scaleCard(1, func() style.Attr {
				a := posedAt(0, 0, style.Transform{X: 21, Y: y.Get()})()
				if group {
					a = style.Of(a, style.Opacity(0.8))
				}
				return a
			})
			if !group {
				card.Cache()
			}
		}, 400, 200, 1.5)
		moves := func() bool {
			s := tt.scene()
			for i := range s.Ops {
				if op := &s.Ops[i]; op.Kind == scene.OpImage {
					return op.Transform.Set || op.Rect.X != round(op.Rect.X) || op.Rect.Y != round(op.Rect.Y)
				}
			}
			t.Fatalf("group %v: no layer", group)
			return false
		}
		if moves() {
			t.Errorf("group %v: at rest, the layer is drawn between pixels", group)
		}
		y.Set(21.5)
		if step(tt); !moves() {
			t.Errorf("group %v: moving, the layer jumps onto whole pixels", group)
		}
		if step(tt); moves() {
			t.Errorf("group %v: stopped, the layer is drawn between pixels", group)
		}
		if step(tt) {
			t.Errorf("group %v: at rest, the window asks for frames", group)
		}
	}
}

// TestUnscaleAtFractionalOffsetRestsOnPixels: text and kept layers whose
// scale returns to 1 while their pose stays at the same fractional pixel
// offset settle onto whole pixels and stop asking for frames.
func TestUnscaleAtFractionalOffsetRestsOnPixels(t *testing.T) {
	scaled := style.Transform{Scale: 1.6, X: 21, Y: 21, OriginX: style.Frac(0), OriginY: style.Frac(0)}
	unscaled := style.Transform{X: 21, Y: 21, OriginX: style.Frac(0), OriginY: style.Frac(0)}

	pose := NewSignal(scaled)
	tt := newScaleTester(func() { movedText(0, 0, pose.Get) }, 300, 200, 1.5)
	for n := 0; step(tt); n++ {
		if n > 60 {
			t.Fatal("text: initial scale does not settle")
		}
	}
	pose.Set(unscaled)
	for n := 0; step(tt); n++ {
		if n > 60 {
			t.Fatal("text: unscale does not settle")
		}
	}
	ops := glyphOps(tt.scene())
	if len(ops) != 1 {
		t.Fatalf("text: %d ops of glyphs, want 1", len(ops))
	}
	if ops[0].Transform.Set {
		t.Errorf("text: after unscaling at a fractional offset, glyphs are drawn between pixels (%+v)", ops[0].Transform)
	}
	if step(tt) {
		t.Error("text: at rest, the window asks for frames")
	}

	for _, group := range []bool{false, true} {
		lp := NewSignal(scaled)
		ltt := settled(t, func() {
			card := scaleCard(1, func() style.Attr {
				a := posedAt(0, 0, lp.Get())()
				if group {
					a = style.Of(a, style.Opacity(0.8))
				}
				return a
			})
			if !group {
				card.Cache()
			}
		}, 400, 200, 1.5)
		lp.Set(unscaled)
		for n := 0; step(ltt); n++ {
			if n > 60 {
				t.Fatalf("group %v: unscale does not settle", group)
			}
		}
		s := ltt.scene()
		found := false
		for i := range s.Ops {
			if op := &s.Ops[i]; op.Kind == scene.OpImage {
				found = true
				if op.Transform.Set || op.Rect.X != round(op.Rect.X) || op.Rect.Y != round(op.Rect.Y) {
					t.Errorf("group %v: after unscaling at a fractional offset, layer is drawn between pixels (rect=%+v, transform=%+v)", group, op.Rect, op.Transform)
				}
			}
		}
		if !found {
			t.Fatalf("group %v: no layer", group)
		}
		if step(ltt) {
			t.Errorf("group %v: at rest, the window asks for frames", group)
		}
	}

	// Mixed transforms in one Draw (scaled then moved) and a NaN offset
	// must both settle without looping.
	settled(t, func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
			l := p.ShapeText("Sharp text 0123", style.FontSize(14), 0)
			p.Transform(Matrix{A: 1.6, D: 1.6, X: 10, Y: 10}, func() { p.Text(l, 0, 0, style.RGB(0, 0, 0)) })
			p.Transform(Matrix{A: 1, D: 1, X: 21, Y: 21}, func() { p.Text(l, 0, 0, style.RGB(0, 0, 0)) })
		})
	}, 240, 100, 1.5)

	nan := float32(math.NaN())
	settled(t, func() {
		movedText(0, 0, func() style.Transform { return style.Transform{X: nan} })
	}, 240, 100, 1.5)
}
