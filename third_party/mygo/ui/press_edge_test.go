package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestPressAtTheEdgeOfWhatShrinks: what shrinks as it is pressed is clicked
// by a press at its edge, with a transition of its pose or without, and not
// by a release out of its box.
func TestPressAtTheEdgeOfWhatShrinks(t *testing.T) {
	for name, animate := range map[string]style.Attr{
		"at once":  {},
		"animated": Animate(&Transition{Animation: Snappy, Pose: true}),
	} {
		t.Run(name, func(t *testing.T) {
			clicks := 0
			tt := NewTester(func() {
				Box().Style(style.Width(300), style.Height(200), style.X(20)).Children(func() {
					Box().Style(style.Position(style.Absolute), style.Left(30), style.Top(50), style.Width(100), style.Height(40),
						style.Pressed(style.Scale(0.9)), animate).Role(RoleButton).Label("Save").OnClick(func() { clicks++ })
				})
			}, 300, 200)
			defer tt.Close()
			tt.Frame()
			press := func(finger bool, down, up Point) int {
				was := clicks
				if finger {
					tt.FingerDown(down)
					tt.Advance(180 * time.Millisecond)
					tt.FingerUp(up)
				} else {
					tt.Press(down, 0)
					tt.Advance(180 * time.Millisecond)
					tt.Release(up)
				}
				tt.Advance(time.Second)
				return clicks - was
			}
			// It shows from 50 to 150, and from 55 to 145 as it is pressed.
			for _, finger := range []bool{true, false} {
				for _, at := range []Point{{51, 70}, {149, 70}, {100, 51}, {100, 89}, {100, 70}} {
					if n := press(finger, at, at); n != 1 {
						t.Errorf("finger %v: a press at %v clicks it %d times", finger, at, n)
					}
				}
				if n := press(finger, Point{52, 70}, Point{47, 70}); n != 0 {
					t.Errorf("finger %v: a release out of its box clicks it", finger)
				}
			}
		})
	}
}

// TestPressEdgeWithLivePoseAndDraggable checks that restsAt respects LivePose
// and Draggable offsets: releasing at the unposed layout box must not click a
// displaced button, while pressing at the displaced edge still clicks it.
func TestPressEdgeWithLivePoseAndDraggable(t *testing.T) {
	t.Run("LivePose release at layout rect does not click", func(t *testing.T) {
		clicks := 0
		tt := NewTester(func() {
			Box().Style(style.Width(400), style.Height(200)).Children(func() {
				Box().Style(
					style.Position(style.Absolute), style.Left(0), style.Top(50), style.Width(100), style.Height(40),
					LivePose(style.Transform{X: 200}),
				).Role(RoleButton).Label("Moved").OnClick(func() { clicks++ })
			})
		}, 400, 200)
		defer tt.Close()
		tt.Frame()
		// Visually at X [200..300], layout box at X [0..100].
		tt.Press(Point{250, 70}, 0)
		tt.Release(Point{50, 70})
		if clicks != 0 {
			t.Errorf("releasing at unposed layout box clicked LivePose button %d times", clicks)
		}
	})

	t.Run("LivePose with animated press scale", func(t *testing.T) {
		clicks := 0
		tt := NewTester(func() {
			Box().Style(style.Width(400), style.Height(200)).Children(func() {
				Box().Style(
					style.Position(style.Absolute), style.Left(0), style.Top(50), style.Width(100), style.Height(40),
					LivePose(style.Transform{X: 200}),
					style.Pressed(style.Scale(0.9)),
					Animate(&Transition{Animation: Snappy, Pose: true}),
				).Role(RoleButton).Label("Moved").OnClick(func() { clicks++ })
			})
		}, 400, 200)
		defer tt.Close()
		tt.Frame()
		// Press and release at left edge of displaced box [200..300]: should click.
		tt.Press(Point{201, 70}, 0)
		tt.Advance(180 * time.Millisecond)
		tt.Release(Point{201, 70})
		tt.Advance(time.Second)
		if clicks != 1 {
			t.Errorf("edge press on LivePose shrinking button clicked %d times, want 1", clicks)
		}
		// Press inside displaced box, drag to unposed layout box [0..100], release: must not click.
		tt.Press(Point{250, 70}, 0)
		tt.Advance(180 * time.Millisecond)
		tt.Release(Point{50, 70})
		tt.Advance(time.Second)
		if clicks != 1 {
			t.Errorf("release at unposed layout box clicked LivePose shrinking button (%d total)", clicks)
		}
	})

	t.Run("Draggable with static pose release at layout rect does not click", func(t *testing.T) {
		clicks := 0
		off := NewSignal(Point{X: 200})
		tt := NewTester(func() {
			Box().Style(style.Width(400), style.Height(200)).Children(func() {
				Box().Style(
					style.Position(style.Absolute), style.Left(0), style.Top(50), style.Width(100), style.Height(40),
					style.Scale(1.01),
				).Draggable(off, DraggableOptions{Axis: style.Vertical}).Role(RoleButton).Label("Drag").OnClick(func() { clicks++ })
			})
		}, 400, 200)
		defer tt.Close()
		tt.Frame()
		tt.Press(Point{250, 70}, 0)
		tt.Release(Point{50, 70})
		if clicks != 0 {
			t.Errorf("releasing at undragged layout box clicked Draggable button %d times", clicks)
		}
	})

	t.Run("Draggable with animated press scale", func(t *testing.T) {
		clicks := 0
		off := NewSignal(Point{X: 200})
		tt := NewTester(func() {
			Box().Style(style.Width(400), style.Height(200)).Children(func() {
				Box().Style(
					style.Position(style.Absolute), style.Left(0), style.Top(50), style.Width(100), style.Height(40),
					style.Pressed(style.Scale(0.9)),
					Animate(&Transition{Animation: Snappy, Pose: true}),
				).Draggable(off, DraggableOptions{Axis: style.Vertical}).Role(RoleButton).Label("Drag").OnClick(func() { clicks++ })
			})
		}, 400, 200)
		defer tt.Close()
		tt.Frame()
		tt.Press(Point{201, 70}, 0)
		tt.Advance(180 * time.Millisecond)
		tt.Release(Point{201, 70})
		tt.Advance(time.Second)
		if clicks != 1 {
			t.Errorf("edge press on Draggable shrinking button clicked %d times, want 1", clicks)
		}
		// Release at undragged layout rect must not click.
		tt.Press(Point{250, 70}, 0)
		tt.Advance(180 * time.Millisecond)
		tt.Release(Point{50, 70})
		tt.Advance(time.Second)
		if clicks != 1 {
			t.Errorf("release at undragged layout rect clicked Draggable shrinking button (%d total)", clicks)
		}
	})

	t.Run("Transforms press shrink", func(t *testing.T) {
		clicks := 0
		tt := NewTester(func() {
			Box().Style(style.Width(300), style.Height(200)).Children(func() {
				Box().Style(
					style.Position(style.Absolute), style.Left(50), style.Top(50), style.Width(100), style.Height(40),
					style.Pressed(Transforms([]style.Transform{{Scale: 0.9}})),
					Animate(&Transition{Animation: Snappy, Pose: true}),
				).Role(RoleButton).Label("Save").OnClick(func() { clicks++ })
			})
		}, 300, 200)
		defer tt.Close()
		tt.Frame()
		tt.Press(Point{51, 70}, 0)
		tt.Advance(180 * time.Millisecond)
		tt.Release(Point{51, 70})
		tt.Advance(time.Second)
		if clicks != 1 {
			t.Errorf("edge press with Transforms shrink clicked %d times, want 1", clicks)
		}
	})
}
