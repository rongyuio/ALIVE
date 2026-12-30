package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

func TestFindBar(t *testing.T) {
	open, query, current := NewSignal(false), NewSignal(""), NewSignal(0)
	text := "the cat sat on the mat with the hat"
	count := func() int {
		if q := query.Get(); q != "" {
			return strings.Count(text, q)
		}
		return 0
	}
	var moves *int
	tt := NewTester(func() {
		moves = changes(current)
		Column().Style(style.Grow(1)).Children(func() {
			bar := FindBar(open, query, count, current)
			Shortcut(Cmd, KeyF, func() {
				open.Set(true)
				bar.Focus()
			})
			Text(text)
		})
	}, 600, 300)
	tt.Key(Cmd, KeyF)
	if !open.Peek() || !focusedRole(tt, RoleTextField, "Find") {
		t.Fatalf("Cmd+F: open %v, the field focused %v", open.Peek(), focusedRole(tt, RoleTextField, "Find"))
	}
	tt.Type("the")
	if !tt.HasText("1 of 3") {
		t.Fatalf("typed: %q", tt.Texts())
	}
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyEnter)
	if current.Peek() != 2 || !tt.HasText("3 of 3") {
		t.Fatalf("Enter twice: %d", current.Peek())
	}
	tt.Key(0, KeyEnter)
	if current.Peek() != 0 {
		t.Fatalf("round the end: %d", current.Peek())
	}
	tt.Key(Shift, KeyEnter)
	if current.Peek() != 2 || *moves != 4 {
		t.Fatalf("Shift+Enter: %d (%d moves)", current.Peek(), *moves)
	}
	if macKeys {
		tt.Key(Cmd, KeyG)
	} else {
		// From the field, which leaves function keys to shortcuts.
		tt.Key(0, KeyF3)
	}
	if current.Peek() != 0 {
		t.Errorf("the next match's shortcut: %d", current.Peek())
	}
	if macKeys {
		tt.Key(Shift|Cmd, KeyG)
	} else {
		tt.Key(Shift, KeyF3)
	}
	if current.Peek() != 2 {
		t.Errorf("the previous match's shortcut: %d", current.Peek())
	}
	tt.Click("Next")
	if current.Peek() != 0 {
		t.Errorf("Next: %d", current.Peek())
	}
	// Fewer matches keep the current one among them.
	current.Set(2)
	query.Set("the c")
	tt.Frame()
	if current.Peek() != 0 || !tt.HasText("1 of 1") {
		t.Errorf("one match: %d, %q", current.Peek(), tt.Texts())
	}
	tt.Click("Find")
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Error("Escape left the bar open")
	}
	// Opened again, it focuses the field with what was found before chosen.
	tt.Key(Cmd, KeyF)
	tt.Type("x")
	if query.Peek() != "x" {
		t.Errorf("typed over the last query: %q", query.Peek())
	}
	tt.Type("yz")
	if !tt.HasText("No matches") {
		t.Errorf("no matches: %q", tt.Texts())
	}
	tree := accessOn(tt)
	accessNode(t, tree, RoleStatus, "No matches")
	accessNode(t, tree, RoleToolbar, "Find")
	if n := accessNode(t, tree, RoleButton, "Next"); n.States&platform.AccessDisabled == 0 {
		t.Errorf("Next with no matches: %+v", n)
	}
	tt.Click("Done")
	if open.Peek() {
		t.Error("Done left the bar open")
	}
}

func TestFindBarFocusAgain(t *testing.T) {
	finding, query, match := NewSignal(false), NewSignal(""), NewSignal(0)
	text := NewSignal("")
	var focusText func()
	var bar *FindBarElement
	tt := NewTester(func() {
		Shortcut(Cmd, KeyF, func() {
			finding.Set(true)
			bar.Focus()
		})
		Column().Children(func() {
			bar = FindBar(finding, query, func() int { return 0 }, match)
			in := TextInput(text).Label("Text")
			focusText = func() { in.Focus() }
		})
	}, 600, 300)
	tt.Key(Cmd, KeyF)
	tt.Frame()
	tt.Type("a")
	focusText()
	tt.Frame()
	// With the bar already open and focus in the document, Cmd+F returns to
	// the find field with its query selected to type over.
	tt.Key(Cmd, KeyF)
	tt.Frame()
	tt.Type("b")
	if query.Peek() != "b" || text.Peek() != "" {
		t.Fatalf("Cmd+F from document: query %q, text %q", query.Peek(), text.Peek())
	}
	// With the find field already focused and nothing selected, Cmd+F selects
	// the whole query again.
	tt.Key(Cmd, KeyF)
	tt.Type("c")
	if query.Peek() != "c" {
		t.Fatalf("Cmd+F while focused: query %q, want c", query.Peek())
	}
	// Setting query and calling Focus in the same batch (in either order)
	// selects the full new query rather than the old length.
	focusText()
	handle(func() {
		bar.Focus()
		query.Set("hello world")
	})
	tt.Type("x")
	if query.Peek() != "x" {
		t.Fatalf("Focus before query.Set: query %q, want x", query.Peek())
	}
	focusText()
	handle(func() {
		query.Set("second query")
		bar.Focus()
	})
	tt.Type("y")
	if query.Peek() != "y" {
		t.Fatalf("query.Set before Focus: query %q, want y", query.Peek())
	}
}

func TestFindBarFocusClosedAndInvalid(t *testing.T) {
	show, open, query, match := NewSignal(true), NewSignal(false), NewSignal("abc"), NewSignal(0)
	text := NewSignal("")
	var bar *FindBarElement
	var doc Element
	tt := NewTester(func() {
		Column().Children(func() {
			Show(show, func() {
				bar = FindBar(open, query, func() int { return 0 }, match)
			})
			doc = TextInput(text).Label("Doc")
		})
	}, 600, 300)
	doc.Focus()
	tt.Frame()
	// Calling Focus while closed leaves the bar closed and focus untouched.
	bar.Focus()
	if open.Peek() {
		t.Fatal("Focus opened a closed FindBar")
	}
	tt.Type("ok")
	if text.Peek() != "ok" {
		t.Fatalf("Focus while closed stole focus: doc %q", text.Peek())
	}
	// Nil and unmounted FindBarElements are safe no-ops.
	(*FindBarElement)(nil).Focus()
	open.Set(true)
	tt.Frame()
	show.Set(false)
	tt.Frame()
	bar.Focus()
	// Passing more than one FocusOptions panics like Element.Focus.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("Focus with two FocusOptions did not panic")
			}
		}()
		bar.Focus(FocusOptions{}, FocusOptions{})
	}()
}

func TestFindBarClosedTakesNoSpaceAndStyle(t *testing.T) {
	open, query, match := NewSignal(false), NewSignal(""), NewSignal(0)
	var content Element
	var bar *FindBarElement
	tt := NewTester(func() {
		Column().Style(style.Gap(12)).Children(func() {
			bar = FindBar(open, query, func() int { return 0 }, match).Style(style.Padding(4))
			content = Text("Body")
		})
	}, 600, 300)
	if y := content.Bounds().Y; y != 0 {
		t.Fatalf("closed FindBar shifted sibling to Y=%v", y)
	}
	open.Set(true)
	tt.Frame()
	if bar.Bounds().H <= 0 || content.Bounds().Y <= bar.Bounds().H {
		t.Fatalf("open FindBar bounds %+v, body %+v", bar.Bounds(), content.Bounds())
	}
}
