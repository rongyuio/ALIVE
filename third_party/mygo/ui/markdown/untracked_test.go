package markdown

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestNoUntrackedReads streams a document with every kind of block: the
// view reads no signal outside a binding.
func TestNoUntrackedReads(t *testing.T) {
	src := ui.NewSignal("")
	tt := ui.NewTester(func() { Stream(src, false, &Options{Reveal: &Reveal{Unit: AtOnce}}) }, 600, 2000)
	full := testdata(t, "extras.md")
	for i := 1; i <= len(full); i += 13 {
		src.Set(full[:i])
		tt.Frame()
	}
	src.Set(full)
	tt.Frame()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads at %v", u)
	}
}

// A signal that a hook reads through the block's view is reported where
// the hook reads it, not in this package, where all hooks' reads would
// be one place, reported once.
func TestUntrackedReadInHookNamesTheHook(t *testing.T) {
	var want []string
	here := func() {
		_, file, line, _ := runtime.Caller(1)
		want = append(want, fmt.Sprintf("%s:%d", filepath.Base(file), line+1))
	}
	tt := ui.NewTester(func() {
		View("```go\nx\n```", &Options{CodeBlock: func(b *CodeBlockView) {
			here()
			ui.Text(b.Code())
			here()
			b.Open()
		}})
	}, 300, 200)
	defer tt.Close()
	var got []string
	for _, at := range tt.Untracked() {
		got = append(got, filepath.Base(at))
	}
	if len(want) != 2 || !slices.Equal(got, want) {
		t.Errorf("reported at %q, want %q", got, want)
	}
}
