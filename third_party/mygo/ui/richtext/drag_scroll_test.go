package richtext

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A drag selecting past an edge scrolls on through a block or a picture
// taller than the editor, rather than back to its start at every step.
func TestDragScrollsThroughATallBlock(t *testing.T) {
	for name, at := range map[string]*Attachment{
		"element": {Name: "Card", Element: func(float32) ui.Element {
			return ui.Box().Style(style.Width(style.Fill), style.Height(900))
		}},
		"picture": {Name: "Picture", Width: 200, Height: 900, Draw: func(*ui.Painter, ui.Rect) {}},
	} {
		t.Run(name, func(t *testing.T) { dragThrough(t, at) })
	}
}

func dragThrough(t *testing.T, at *Attachment) {
	const tall = 30
	var paras []Paragraph
	for i := range 60 {
		if i == tall {
			paras = append(paras, Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: at}}}})
		} else {
			paras = append(paras, para("A paragraph"))
		}
	}
	doc := NewDocument(TextOf(paras...))
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(50, 0)).Children(func() {
			Editor(doc)
		})
	}, 300, 400)
	tt.Frame()
	// where is how far the block's top is above the editor's.
	where := func() (float32, bool) {
		for _, b := range doc.VisibleParagraphs() {
			if b.Index == tall {
				return -b.Top, true
			}
		}
		return 0, false
	}
	for _, c := range []struct {
		name     string
		from, to float32
		sign     float32
		past     func() bool
	}{
		{"down", 70, 380, 1, func() bool { return doc.VisibleParagraphs()[0].Index > tall }},
		{"up", 330, 20, -1, func() bool { b := doc.VisibleParagraphs(); return b[len(b)-1].Index < tall }},
	} {
		tt.Press(ui.Point{X: 20, Y: c.from}, 0)
		tt.MoveTo(ui.Point{X: 100, Y: 200})
		tt.MoveTo(ui.Point{X: 100, Y: c.to})
		last, seen := where()
		for range 600 {
			tt.Advance(dragStepEvery)
			tt.Frame()
			now, ok := where()
			if ok && seen && (now-last)*c.sign < -0.5 {
				t.Fatalf("%s: the block went back from %v to %v", c.name, last, now)
			}
			last, seen = now, ok
			if c.past() {
				break
			}
		}
		if !c.past() {
			t.Fatalf("%s: the drag did not get past the block, at %v", c.name, last)
		}
		tt.Release(ui.Point{X: 100, Y: c.to})
		tt.Frame()
	}
}
