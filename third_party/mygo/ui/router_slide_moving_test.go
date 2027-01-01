package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A page that slides away keeps the layer it was rendered into, also when a
// shape on it moves with Now: rendered again for the shape's mask, which was
// drawn for one frame alone, it shows the same moment, and the mask stays.
func TestRouterSlideKeepsPageWithMovingShape(t *testing.T) {
	r := NewRouter("/home")
	r.Transition = PageSlide
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if !rt.Match("/home") {
				Text("Detail")
				return
			}
			Text("Home")
			Box().Style(style.Width(60), style.Height(60)).Draw(func(p *Painter, b Rect) {
				by := float32(5 * math.Sin(float64(p.Now().UnixMilli())/200))
				var shape Path
				shape.MoveTo(b.X+30, b.Y+5+by).QuadTo(b.X+60, b.Y+30, b.X+30, b.Y+55).QuadTo(b.X, b.Y+30, b.X+30, b.Y+5+by)
				p.FillPath(&shape, style.RGB(255, 60, 100))
				p.AnimationFrame()
			})
		})
	}, 390, 800)
	defer tt.Close()
	tt.Advance(time.Second)
	r.Push("/home/detail")
	tt.Frame()
	tt.Frame()
	before := tt.Stats().Layers
	for range 8 {
		tt.Frame()
	}
	if !r.Transitioning() {
		t.Fatal("the slide is over")
	}
	if n := tt.Stats().Layers - before; n != 0 {
		t.Errorf("8 frames of the slide rendered %d layers", n)
	}
	r.Back()
	tt.Advance(2 * time.Second)
	painted := tt.Stats().Painted
	tt.Frame()
	if tt.Stats().Painted == painted {
		t.Error("back on its page, the shape rests")
	}
}
