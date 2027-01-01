package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// A menu that a finger's tap opens has no item chosen, as one that the
// mouse opens; a key and assistive technology start on the first.
func TestMenuOpenedByATapStartsOnNoItem(t *testing.T) {
	for _, menu := range []struct {
		name string
		view func()
		// at is the item the keys are on, "" for none.
		at func(tt *Tester) string
	}{
		{"PopoverMenuButton", func() {
			PopoverMenuButton("Edit", func(m *Menu) { m.Item("Copy"); m.Item("Paste") })
		}, func(tt *Tester) string {
			for id, x := range tt.e.ext {
				if x == nil {
					continue
				}
				if tr, ok := x.widget.(*menuTrigger); ok && tt.e.n(nodeID(id)).flags&flagRemoved == 0 && tr.dm != nil && tr.dm.hi != nil && tr.dm.hi.Peek() >= 0 {
					return tr.dm.m.items[tr.dm.hi.Peek()].label
				}
			}
			return ""
		}},
		{"MenuBase", func() {
			m := MenuBase(NewSignal(false))
			m.Trigger.Children(func() { Text("Edit") })
			m.Popup(func(Element) {
				m.Item().Children(func() { Text("Copy") })
				m.Item().Children(func() { Text("Paste") })
			})
		}, func(tt *Tester) string {
			for _, s := range []string{"Copy", "Paste"} {
				if tt.Focused(s) {
					return s
				}
			}
			return ""
		}},
	} {
		for _, open := range []struct {
			by   string
			do   func(tt *Tester, at Rect)
			want string
		}{
			{"a tap", func(tt *Tester, at Rect) { tt.FingerDown(at.Center()); tt.FingerUp(at.Center()) }, ""},
			{"a key", func(tt *Tester, _ Rect) { tt.Key(0, KeyTab); tt.Key(0, KeyEnter) }, "Copy"},
			{"assistive technology after a tap elsewhere", func(tt *Tester, _ Rect) {
				tt.FingerDown(Point{X: 290, Y: 290})
				tt.FingerUp(Point{X: 290, Y: 290})
				b, _ := tt.AccessNamed("Edit")
				tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: b.ID, Action: platform.AccessPress})
			}, "Copy"},
		} {
			t.Run(menu.name+" by "+open.by, func(t *testing.T) {
				tt := NewTester(menu.view, 300, 300)
				defer tt.Close()
				at, ok := tt.Find("Edit")
				if !ok {
					t.Fatal("no button")
				}
				open.do(tt, at)
				tt.Frame()
				if !tt.HasText("Paste") {
					t.Fatal("the menu did not open")
				}
				if got := menu.at(tt); got != open.want {
					t.Errorf("starts on %q, want %q", got, open.want)
				}
			})
		}
	}
}
