//go:build js

package preferences

import (
	"slices"
	"syscall/js"
	"testing"
)

// storage puts a localStorage in the page's place: one that keeps items, or
// throws what the code in deny does.
func storage(t *testing.T, deny string) {
	t.Helper()
	global, object := js.Global(), js.Global().Get("Object")
	before := object.Call("getOwnPropertyDescriptor", global, "localStorage")
	reset := func() { loaded, values = false, nil }
	reset()
	t.Cleanup(func() {
		reset()
		if before.IsUndefined() {
			global.Delete("localStorage")
		} else {
			object.Call("defineProperty", global, "localStorage", before)
		}
	})
	items := global.Get("Function").New(`
		const items = new Map()
		return { getItem: (k) => items.get(k) ?? null, setItem: (k, v) => { ` + deny + `; items.set(k, v) } }`).Invoke()
	object.Call("defineProperty", global, "localStorage", map[string]any{"configurable": true, "value": items})
}

// In a browser there is no file: the page's localStorage keeps the
// preferences, for the next time the page loads.
func TestBrowserKeeps(t *testing.T) {
	storage(t, "")
	var theme string
	if Get("theme", &theme) {
		t.Fatal("a value before any was set")
	}
	if err := Set("theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if err := Set("size", 12); err != nil {
		t.Fatal(err)
	}
	if err := Delete("size"); err != nil {
		t.Fatal(err)
	}
	loaded, values = false, nil // the page loads again
	if !Get("theme", &theme) || theme != "dark" {
		t.Errorf("theme is %q, want dark", theme)
	}
	if keys := Keys(); !slices.Equal(keys, []string{"theme"}) {
		t.Errorf("keys %q", keys)
	}
}

// The app may be open in several tabs, which share the preferences: what
// one sets, the others have, and leave as it is as they set others.
func TestBrowserTabs(t *testing.T) {
	storage(t, "")
	if err := Set("theme", "light"); err != nil {
		t.Fatal(err)
	}
	// Another tab sets two.
	js.Global().Get("localStorage").Call("setItem", key, `{"theme":"dark","size":12}`)
	var theme string
	if !Get("theme", &theme) || theme != "dark" {
		t.Errorf("theme is %q, want the other tab's", theme)
	}
	js.Global().Get("localStorage").Call("setItem", key, `{"theme":"blue"}`)
	if err := Set("width", 300); err != nil {
		t.Fatal(err)
	}
	if !Get("theme", &theme) || theme != "blue" {
		t.Errorf("theme is %q after another key was set, want the other tab's", theme)
	}
	keys := Keys()
	if slices.Sort(keys); !slices.Equal(keys, []string{"theme", "width"}) {
		t.Errorf("keys %q", keys)
	}
}

// A full storage refuses the item: Set says so, and what was there stays.
func TestBrowserFull(t *testing.T) {
	storage(t, `if (v.length > 40) throw new DOMException("full", "QuotaExceededError")`)
	if err := Set("theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if err := Set("notes", "more than the storage has room for, in all"); err == nil {
		t.Error("Set kept a value the storage refused")
	}
	var theme, notes string
	if !Get("theme", &theme) || theme != "dark" || Get("notes", &notes) {
		t.Errorf("theme %q, notes %q after a refused write", theme, notes)
	}
}

// A page may not use its storage in a sandboxed frame, or with cookies
// blocked: reading window.localStorage throws there, or gives null.
func TestBrowserDenied(t *testing.T) {
	for _, get := range []string{`throw new DOMException("denied", "SecurityError")`, "return null"} {
		storage(t, "")
		js.Global().Get("Object").Call("defineProperty", js.Global(), "localStorage", map[string]any{
			"configurable": true,
			"get":          js.Global().Get("Function").New(get),
		})
		var theme string
		if Get("theme", &theme) {
			t.Errorf("%s: Get gave %q", get, theme)
		}
		if Set("theme", "dark") == nil || Delete("theme") == nil {
			t.Errorf("%s: a write without storage gave no error", get)
		}
	}
}
