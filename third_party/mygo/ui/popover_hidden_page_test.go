package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A router keeps pages in the history built while hidden. A popover on a
// kept page watches the same app signal as the page showing; opening it
// from the showing page must not wake the hidden popover. Its anchor is
// hidden then, so it would find the anchor gone and dismiss the signal the
// showing page just set.
func TestHiddenPagePopoverKeepsSignalOpen(t *testing.T) {
	r := NewRouter("/a")
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			r.View(func(rt *Route) {
				switch rt.Path() {
				case "/b":
					Box().Label("b")
				case "/a":
					anchor := Box().Style(style.Width(80), style.Height(30)).Label("anchor")
					PopoverBase(anchor, open, func(panel Element) {
						Box().Style(style.Width(40), style.Height(20)).Label("panel")
					})
				}
			})
		})
	}, 400, 300)
	tt.Frame()
	tt.Frame()
	open.Set(true)
	tt.Frame()
	tt.Frame()
	open.Set(false)
	tt.Frame()
	tt.Frame()
	r.Push("/b")
	tt.Frame()
	tt.Frame()
	r.Push("/a")
	tt.Frame()
	tt.Frame()
	open.Set(true)
	tt.Frame()
	tt.Frame()
	if !open.Peek() {
		t.Fatal("the hidden page closed the signal when the shown page opened its popover")
	}
	if !tt.HasText("panel") {
		t.Fatal("the popover on the shown page did not open")
	}
}
