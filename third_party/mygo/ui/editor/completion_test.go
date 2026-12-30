package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCompletionRangeJSONCases(t *testing.T) {
	t.Run("empty object snippet", func(t *testing.T) {
		ct := newEditorTest(t, "json", `{|}`)
		ct.st.ShowCompletions(1, []Completion{{
			Label:      "port",
			FilterText: `"port"`,
			Snippet:    snippetFor(t, `"port": ${1:0}`),
			Range:      &Range{Start: 1, End: 1},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want(`{"port": [0]}`)
		ct.typ("8080")
		ct.key(0, ui.KeyTab)
		ct.want(`{"port": 8080|}`)
	})

	t.Run("quoted prefix snippet replaces closing quote", func(t *testing.T) {
		ct := newEditorTest(t, "json", `{"p|"}`)
		ct.st.ShowCompletions(1, []Completion{{
			Label:      "port",
			FilterText: `"port"`,
			Snippet:    snippetFor(t, `"port": ${1:0}`),
			Range:      &Range{Start: 1, End: 4},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want(`{"port": [0]}`)
		ct.run(Undo)
		ct.want(`{"p|"}`)
	})

	t.Run("replaces suffix after caret", func(t *testing.T) {
		ct := newEditorTest(t, "json", `{"po|st": 2}`)
		ct.st.ShowCompletions(1, []Completion{{
			Label:      "port",
			FilterText: `"port"`,
			Insert:     `"port"`,
			Range:      &Range{Start: 1, End: 7},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want(`{"port"|: 2}`)
		ct.run(Undo)
		ct.want(`{"po|st": 2}`)
	})

	t.Run("identical replacement moves caret to range end", func(t *testing.T) {
		ct := newEditorTest(t, "json", `{"po|rt": 2}`)
		ct.st.ShowCompletions(1, []Completion{{
			Label:      "port",
			FilterText: `"port"`,
			Insert:     `"port"`,
			Range:      &Range{Start: 1, End: 7},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want(`{"port"|: 2}`)
	})

	t.Run("range starting at byte zero", func(t *testing.T) {
		ct := newEditorTest(t, "json", `"p|"`)
		ct.st.ShowCompletions(0, []Completion{{
			Label:      "port",
			FilterText: `"port"`,
			Snippet:    snippetFor(t, `"port": ${1:0}`),
			Range:      &Range{Start: 0, End: 3},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want(`"port": [0]`)
	})

	t.Run("default word start with wider item range", func(t *testing.T) {
		ct := newEditorTest(t, "json", `{"p|"}`)
		ct.st.ShowCompletions(-1, []Completion{{
			Label:      "port",
			FilterText: `"port"`,
			Snippet:    snippetFor(t, `"port": ${1:0}`),
			Range:      &Range{Start: 1, End: 4},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want(`{"port": [0]}`)
	})
}

func TestCompletionRangeTracksTypingAndEdits(t *testing.T) {
	orig := Range{Start: 1, End: 4}
	ct := newEditorTest(t, "json", `{"p|"}`)
	calls := 0
	ct.st.OnCompletion = func(r CompletionRequest) {
		calls++
	}
	ct.st.ShowCompletions(1, []Completion{
		{
			Label:      "path",
			FilterText: `"path"`,
			Snippet:    snippetFor(t, `"path": "${1:/}"`),
			Range:      &orig,
		},
		{
			Label:      "port",
			FilterText: `"port"`,
			Snippet:    snippetFor(t, `"port": ${1:0}`),
			Range:      &orig,
		},
	})
	ct.tt.Frame()

	// Typing filters the open list without clobbering start or re-requesting,
	// and shifts each item's Range.End past the newly typed character.
	ct.typ("o")
	if calls != 0 {
		t.Fatalf("OnCompletion called %d times while filtering open list, want 0", calls)
	}
	if orig != (Range{Start: 1, End: 4}) {
		t.Fatalf("caller Range was mutated to %+v", orig)
	}
	// Backspace moves Range.End back cleanly too.
	ct.key(0, ui.KeyBackspace)
	ct.typ("o")
	// An external insertion right after Range.End stays outside the replaced span.
	ct.st.Buffer.Edit(Edit{Start: 5, End: 5, Text: `, "x": 1`})
	ct.tt.Frame()
	ct.key(0, ui.KeyTab)
	ct.want(`{"port": [0], "x": 1}`)
}

func TestCompletionRangePerItemAndNilFallback(t *testing.T) {
	ct := newEditorTest(t, "json", `{"p|"}`)
	ct.st.ShowCompletions(1, []Completion{
		{
			Label:      "port",
			FilterText: `"port"`,
			Insert:     `"port"`,
			Range:      &Range{Start: 1, End: 4},
		},
		{
			Label:      "prefix",
			FilterText: `"prefix"`,
			Insert:     `"prefix`,
		},
	})
	ct.tt.Frame()
	// Second item has Range == nil: replaces [1, 3) and keeps the closing quote.
	ct.key(0, ui.KeyDown)
	ct.key(0, ui.KeyEnter)
	ct.want(`{"prefix|"}`)
}

func TestCompletionRangeMultiCursor(t *testing.T) {
	t.Run("matching prefix and suffix on multiple lines", func(t *testing.T) {
		ct := newEditorTest(t, "json", "{\"p|\"}\n{\"p|\"}")
		ct.st.ShowCompletions(7, []Completion{{
			Label:      "port",
			FilterText: `"port"`,
			Snippet:    snippetFor(t, `"port": ${1:0}`),
			Range:      &Range{Start: 7, End: 10},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want("{\"port\": [0]}\n{\"port\": [0]}")
	})

	t.Run("different suffix on secondary caret kept", func(t *testing.T) {
		ct := newEditorTest(t, "", "baz.b|az\nfoo.b|ar")
		ct.st.ShowCompletions(12, []Completion{{
			Label:  "barney",
			Insert: "barney",
			Range:  &Range{Start: 12, End: 15},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want("baz.barney|az\nfoo.barney|")
	})

	t.Run("adjacent ranges preserve both carets", func(t *testing.T) {
		ct := newEditorTest(t, "", `"p|""p|"`)
		ct.st.ShowCompletions(3, []Completion{{
			Label:      "port",
			FilterText: `"port"`,
			Insert:     `"port"`,
			Range:      &Range{Start: 3, End: 6},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want(`"port"|"port"|`)
	})

	t.Run("overlapping ranges merge into one edit", func(t *testing.T) {
		ct := newEditorTest(t, "", `{"p|o|"}`)
		ct.st.ShowCompletions(1, []Completion{{
			Label:      "port",
			FilterText: `"port"`,
			Insert:     `"port"`,
			Range:      &Range{Start: 1, End: 5},
		}})
		ct.tt.Frame()
		ct.key(0, ui.KeyTab)
		ct.want(`{"port"|}`)
	})
}

func TestCompletionRangeMenuItemsCopyAndChoose(t *testing.T) {
	ct := newEditorTest(t, "json", `{"p|"}`)
	ct.st.ShowCompletions(1, []Completion{{
		Label:      "port",
		FilterText: `"port"`,
		Insert:     `"port"`,
		Range:      &Range{Start: 1, End: 4},
	}})
	ct.tt.Frame()
	m := &CompletionMenu{ed: &ct.st.ed}
	items := m.Items()
	if len(items) != 1 || items[0].Range == nil || *items[0].Range != (Range{Start: 1, End: 4}) {
		t.Fatalf("unexpected menu items: %+v", items)
	}
	// Mutating the returned item's Range must not corrupt the editor's tracked range.
	items[0].Range.End = 2
	m.Choose(0)
	ct.want(`{"port"|}`)
}

func TestCompletionRangeClamping(t *testing.T) {
	ct := newEditorTest(t, "", "ab|cd")
	ct.st.ShowCompletions(0, []Completion{{
		Label:      "xy",
		FilterText: "ab",
		Insert:     "xy",
		Range:      &Range{Start: -5, End: 999},
	}})
	ct.tt.Frame()
	ct.key(0, ui.KeyTab)
	ct.want("xy|")

	ct = newEditorTest(t, "", "ab|cd")
	ct.st.ShowCompletions(0, []Completion{{
		Label:      "xy",
		FilterText: "ab",
		Insert:     "xy",
		Range:      &Range{Start: 3, End: 1},
	}})
	ct.tt.Frame()
	ct.key(0, ui.KeyTab)
	ct.want("abcxy|d")
}
