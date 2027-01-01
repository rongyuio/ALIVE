package ui

import (
	"runtime"
	"testing"
)

func TestAppPlace(t *testing.T) {
	const mygo = "github.com/egoist/mygo/"
	get := runtime.Frame{Function: mygo + "internal/reactive.(*Signal[...]).Get", File: "reactive.go", Line: 1}
	made := runtime.Frame{Function: mygo + "ui.Element.Children", File: "element.go", Line: 2}
	code := runtime.Frame{Function: mygo + "ui/markdown.(*CodeBlockView).Code", File: "code.go", Line: 3}
	inner := runtime.Frame{Function: mygo + "ui/markdown.(*view).block", File: "view.go", Line: 4}
	plugin := runtime.Frame{Function: mygo + "plugins/terminal.(*Terminal).Title", File: "terminal.go", Line: 5}
	app := runtime.Frame{Function: "example.com/app/ui/views.hook", File: "app.go", Line: 6}
	for _, tt := range []struct {
		name  string
		stack []runtime.Frame
		want  string
	}{
		{"the app reads", []runtime.Frame{get, app, made}, "app.go:6"},
		{"the app reads through a package", []runtime.Frame{get, code, app, inner, made}, "app.go:6"},
		{"the app reads through two calls of a package", []runtime.Frame{get, inner, code, app, made}, "app.go:6"},
		{"the app reads through a plugin", []runtime.Frame{get, plugin, app, made}, "app.go:6"},
		{"a package's component reads", []runtime.Frame{get, inner, made, app}, "view.go:4"},
		{"a package reads, with no more calls", []runtime.Frame{get, inner}, "view.go:4"},
		{"package ui reads", []runtime.Frame{get, made}, ""},
	} {
		i := 0
		got := appPlace(func() (runtime.Frame, bool) {
			i++
			return tt.stack[i-1], i < len(tt.stack)
		})
		if got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}
