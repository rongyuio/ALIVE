package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Trying to lay out only what changed in a box may make a list's rows,
// which moves the engine's nodes to a larger table, and then leave the box
// to be laid out whole. It must be marked as laid out in the new table:
// marked in the old one only, a later change that only lays out, as a list
// growing, stopped at it and never showed.
func TestLayoutAfterRowsGrowNodes(t *testing.T) {
	numbers := make([]int, 60)
	for i := range numbers {
		numbers[i] = i
	}
	key := func(i int) int { return i }
	on, count := NewSignal(false), NewSignal(1)
	tt := NewTester(func() {
		Column().Style(style.Width(300), style.Height(500)).Children(func() {
			Column().Style(style.Height(500), style.Overflow(style.Scroll)).Children(func() {
				Column().Style(style.Height(300), style.Overflow(style.Scroll)).Children(func() {
					Show(on.Get, func() {
						List(func() []int { return numbers }, key, func(int, ListRow) {
							for range 100 {
								Text("x")
							}
						}).Style(style.Height(200))
					})
				})
				Show(func() bool { return !on.Get() }, func() { Text("a bar") })
				List(func() []int { return numbers[:count.Get()] }, key, func(int, ListRow) {
					Box().Style(style.Height(20))
				})
				Text("below")
			})
		})
	}, 300, 500)
	defer tt.Close()
	tt.Frame()
	on.Set(true)
	tt.Frame()
	for _, n := range []int{1, 4} {
		count.Set(n)
		tt.Frame()
		if r, ok := tt.Find("below"); !ok || r.Y != 300+float32(n)*20 {
			t.Errorf("under a list of %d rows: %+v, want y %d", n, r, 300+n*20)
		}
	}
}
