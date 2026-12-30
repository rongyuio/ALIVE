package ui

import (
	"strings"
	"testing"
)

// Async.Get and Async.Err in a component body report untracked reads like
// Signal.Get; Peek, Dynamic, bindings, IsPending, and handlers do not (#4404).
func TestAsyncUntrackedReads(t *testing.T) {
	f := newFetcher()
	on := NewSignal(true)
	key := NewSignal(1)
	tt := NewTester(func() {
		key.Get() // a signal there is reported: the Async's reads are too
		a := NewAsync(nil, f.fetch)
		_ = a.Get()
		_ = a.Err()
		_ = a.Peek()
		Column().Children(func() { _ = a.Get() })
		Show(on, func() { _ = a.Get() })
		For(NewSignalFunc([]int{1}, nil), self, func(int) { _ = a.Get() })
		Loading(func() { Text("…") }, func() { _ = a.Get() })
		Errored(func(error, func()) {}, func() { _ = a.Get() })
		Dynamic(func() { _ = a.Get() })
		DynamicOn(key.Get, func(int) { _ = a.Get() })
		Text(func() string { _ = a.Get(); return "" })
		_ = IsPending(func() { a.Get() })
		Button("read").OnClick(func() { _ = a.Get() })
	}, 300, 300)
	defer tt.Close()
	if err := tt.Click("read"); err != nil {
		t.Fatal(err)
	}
	land(t, tt, f.next(t), fetchReply{v: "x"})
	u := tt.Untracked()
	if len(u) != 9 {
		t.Fatalf("untracked reads %d, want 9 (a signal's, an Async's Get and Err, and a Get in each of the six bodies): %v", len(u), u)
	}
	for _, at := range u {
		if !strings.Contains(at, "async_untracked_test.go") {
			t.Errorf("read reported at %s, want the test's own", at)
		}
	}
}
