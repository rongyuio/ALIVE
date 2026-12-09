package main

import "testing"

func TestAllDocs(t *testing.T) {
	cases := []struct {
		paths []string
		want  bool
	}{
		{[]string{"doc/conventions/ui.md", "AGENTS.md"}, true},
		{[]string{"doc/conventions/ui.md", "internal/ui/window.go"}, false},
		{[]string{"internal/ui/window.go"}, false},
		{nil, false},
		{[]string{}, false},
	}
	for _, c := range cases {
		if got := allDocs(c.paths); got != c.want {
			t.Errorf("allDocs(%v) = %v, want %v", c.paths, got, c.want)
		}
	}
}
