package ui

import "testing"

// openFlag 的 Value 必须跟着信号走：PopoverBase 关闭浮层时写的是信号
// （点外面、Esc），不经过 Set。Value 若读普通字段，关掉之后逻辑还以为开着。
func TestOpenFlagValueFollowsSignal(t *testing.T) {
	a := newApp()
	flags := []struct {
		name string
		flag func() *openFlag
	}{
		{"categorySearch", a.categorySearchFlag},
		{"more", a.moreFlag},
		{"palette", a.paletteFlag},
		{"danmuFilter", a.danmuFilterFlag},
		{"danmuSettings", a.danmuSettingsFlag},
		{"quality", a.qualityFlag},
		{"line", a.lineFlag},
		{"shortcuts", a.shortcutsFlag},
		{"search", a.searchFlag},
		{"sync", a.syncFlag},
	}
	for _, c := range flags {
		f := c.flag()
		sig := f.Signal()
		if f.Value() {
			t.Fatalf("%s：初始应为关", c.name)
		}
		sig.Set(true)
		if !f.Value() {
			t.Fatalf("%s：信号被直接写 true 后 Value 仍为 false", c.name)
		}
		sig.Set(false)
		if f.Value() {
			t.Fatalf("%s：信号被直接写 false 后 Value 仍为 true", c.name)
		}
		// Set / Toggle 仍要两边都写。
		f.Set(true)
		if !sig.Peek() || !f.Value() {
			t.Fatalf("%s：Set(true) 后 signal=%v Value=%v", c.name, sig.Peek(), f.Value())
		}
		f.Toggle()
		if sig.Peek() || f.Value() {
			t.Fatalf("%s：Toggle 后 signal=%v Value=%v", c.name, sig.Peek(), f.Value())
		}
	}
}
