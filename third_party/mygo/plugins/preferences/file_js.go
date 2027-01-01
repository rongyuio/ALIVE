//go:build js

package preferences

import (
	"io/fs"
	"syscall/js"
)

// key is the item of the page's localStorage that is the file in browsers.
const key = "mygo:preferences"

// shared tells that others may write the preferences while the app runs:
// other tabs, whose changes a write must keep.
const shared = true

// localStorage returns the page's localStorage, and panics where the page
// may not use it: its getter throws there, which only a call, of
// Reflect.get, makes a panic.
func localStorage() js.Value {
	return js.Global().Get("Reflect").Call("get", js.Global(), "localStorage")
}

// caught makes what JavaScript threw the error of the function it is
// deferred in.
func caught(err *error) {
	if e, ok := recover().(error); ok {
		*err = e
	}
}

func readFile() (data []byte, err error) {
	defer caught(&err)
	item := localStorage().Call("getItem", key)
	if item.IsNull() {
		return nil, fs.ErrNotExist
	}
	return []byte(item.String()), nil
}

func writeFile(data []byte) (err error) {
	defer caught(&err)
	localStorage().Call("setItem", key, string(data))
	return nil
}
