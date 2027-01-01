package markdown

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A soft break within a paragraph shows as a space, as CommonMark reads it,
// or as a line break of its own, as Options.PreserveLineBreaks says.
func TestPreserveLineBreaks(t *testing.T) {
	const src = "First line\nSecond line\n"
	tt := ui.NewTester(func() { View(src, nil) }, 400, 300)
	tt.Frame()
	if got := tt.Texts(); !slices.Contains(got, "First line Second line") {
		t.Errorf("texts %q, want the soft break as a space", got)
	}
	one, ok := tt.Find("First line Second line")
	if !ok {
		t.Fatal("no paragraph in the view")
	}

	tt = ui.NewTester(func() {
		View(src, &Options{PreserveLineBreaks: true})
	}, 400, 300)
	tt.Frame()
	if got := tt.Texts(); !slices.Contains(got, "First line\nSecond line") {
		t.Errorf("texts %q, want the soft break as a line break", got)
	}
	two, ok := tt.Find("First line\nSecond line")
	if !ok {
		t.Fatal("no paragraph in the view")
	}
	if two.H <= one.H {
		t.Errorf("the paragraph is %v high, want more than the %v of one line", two.H, one.H)
	}
}

// The lines of a list item's text keep their own lines too.
func TestPreserveLineBreaksInList(t *testing.T) {
	const src = "- one\n  two\n"
	tt := ui.NewTester(func() {
		View(src, &Options{PreserveLineBreaks: true})
	}, 400, 300)
	tt.Frame()
	if got := tt.Texts(); !slices.Contains(got, "one\ntwo") {
		t.Errorf("texts %q, want the item's lines kept", got)
	}
}

// The text copied keeps the lines the view shows, and the Markdown copied
// keeps them as hard breaks.
func TestPreserveLineBreaksCopy(t *testing.T) {
	const src = "First line\nSecond line\n"
	tt := ui.NewTester(func() {
		View(src, &Options{PreserveLineBreaks: true})
	}, 400, 300)
	tt.Frame()
	r, ok := tt.Find("First line\nSecond line")
	if !ok {
		t.Fatal("no paragraph in the view")
	}
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	if got := tt.Clipboard(); got != "First line\nSecond line" {
		t.Errorf("copied %q, want the lines kept", got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != "First line\\\nSecond line" {
		t.Errorf("copied as Markdown %q, want a hard break", got)
	}
}

// Copying Markdown with PreserveLineBreaks turns CRLF and CR soft breaks
// into single hard breaks without leaving a stray newline behind.
func TestPreserveLineBreaksCopyLineEndings(t *testing.T) {
	for _, c := range []struct {
		name, src, find, want string
	}{
		{"CRLF", "line1\r\nline2", "line1\nline2", "line1\\\nline2"},
		{"CR", "line1\rline2", "line1\nline2", "line1\\\nline2"},
		{"LF", "line1\nline2", "line1\nline2", "line1\\\nline2"},
		{"multiple CRLF", "one\r\ntwo\r\nthree", "one\ntwo\nthree", "one\\\ntwo\\\nthree"},
		{"quote CRLF", "> line1\r\n> line2", "line1\nline2", "> line1\\\n> line2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tt := ui.NewTester(func() {
				View(c.src, &Options{PreserveLineBreaks: true})
			}, 400, 300)
			tt.Frame()
			r, ok := tt.Find(c.find)
			if !ok {
				t.Fatalf("no paragraph in the view")
			}
			tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
			tt.Command("selectAll")
			tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
			if got := tt.Clipboard(); got != c.want {
				t.Errorf("copied as Markdown %q, want %q", got, c.want)
			}
		})
	}
	t.Run("cut inside CRLF", func(t *testing.T) {
		const src = "line1\r\nline2"
		_, st := rvView(t, src, &Options{PreserveLineBreaks: true})
		if got, want := st.hardBreaks(src, 0, 6), "line1\\\n"; got != want {
			t.Errorf("hardBreaks(0, 6) = %q, want %q", got, want)
		}
	})
}
