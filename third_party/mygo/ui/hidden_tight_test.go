package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A tight box that became layout-dirty inside a hidden page (a router
// page kept out of flow) was skipped and dropped from tightDirty; when
// the page shows again its new content must lay out.
func TestShowWhileHiddenLaysOutOnShow(t *testing.T) {
	r := NewRouter("/a")
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			r.View(func(rt *Route) {
				switch rt.Path() {
				case "/a":
					Box().Style(style.Width(100), style.Height(100)).Children(func() {
						Show(open.Get, func() {
							Box().Label("T").Style(style.Width(80), style.Height(40))
						}, func() {
							Box().Label("F").Style(style.Width(80), style.Height(40))
						})
					})
				case "/b":
					Box().Label("b")
				}
			})
		})
	}, 400, 300)
	tt.Frame()
	r.Push("/b")
	tt.Frame()
	open.Set(true)
	tt.Frame()
	r.Back()
	tt.Frame()
	if box := tt.e.shownBox(tt.find("T")); box.W != 80 || box.H != 40 {
		t.Fatalf("T after return: %v, want 80x40", box)
	}
	open.Set(false)
	tt.Frame()
	tt.Frame()
	if box := tt.e.shownBox(tt.find("F")); box.W != 80 || box.H != 40 {
		t.Fatalf("F after toggle: %v, want 80x40", box)
	}
}
