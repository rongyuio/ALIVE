//go:build ios || android

package mobile

import "github.com/egoist/mygo/internal/nativehost"

// Native modules' main-thread methods and views run on the UI thread, in
// order with Go's calls of the host.
func init() {
	nativehost.OnUI = func(fn func()) {
		b := current.Load()
		if b == nil || onUIThread() {
			fn()
			return
		}
		t := b.t.Load()
		if t == nil {
			fn()
			return
		}
		t.run(fn, true)
	}
	nativehost.PostUI = func(fn func()) {
		b := current.Load()
		if b == nil {
			fn()
			return
		}
		t := b.t.Load()
		if t == nil {
			fn()
			return
		}
		t.run(fn, false)
	}
}
