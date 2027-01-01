package mobile

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/transfer"
)

// TestClipboardFormatsDoNotRead: listing the formats asks what there is,
// and leaves the contents, which the system asks the user about, unread.
func TestClipboardFormatsDoNotRead(t *testing.T) {
	b, h := startBackend(t)
	h.mu.Lock()
	h.answer = func(op uint64, _ *wire.Reader) []byte {
		if op != wire.CallClipboardHolds {
			return nil
		}
		var w wire.Writer
		w.Bool(true)
		w.Bool(true)
		return w.Buf
	}
	h.mu.Unlock()
	c := b.Clipboard()
	if got := c.Formats(); !slices.Equal(got, []transfer.Format{transfer.Text, transfer.PNG}) {
		t.Errorf("formats: %v", got)
	}
	if got := c.AvailableFormats(); !slices.Equal(got, []string{"text/plain", "image/png"}) {
		t.Errorf("available formats: %v", got)
	}
	if h.called(wire.CallClipboardText) || h.called(wire.CallClipboardImage) {
		t.Error("the clipboard was read")
	}
}
