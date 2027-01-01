package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestInlineControlsShareDefaultHeight checks that built-in inline controls
// laid out in one row share the same default outer height, including
// PrimaryButton, PrimarySplitButton and DateInput, in active and inactive
// windows alike (#4962).
func TestInlineControlsShareDefaultHeight(t *testing.T) {
	for _, fontSize := range []float32{0, 14} {
		name := "default-font"
		if fontSize > 0 {
			name = "font-14"
		}
		t.Run(name, func(t *testing.T) {
			var controls []struct {
				name string
				el   Element
			}
			add := func(k string, el Element) { controls = append(controls, struct{ name string; el Element }{k, el}) }
			tt := NewTester(func() {
				if fontSize > 0 {
					th := *LightTheme()
					th.FontSize = fontSize
					Current().SetTheme(&th)
				}
				Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					add("Button", Button("OK"))
					add("PrimaryButton", PrimaryButton("Save"))
					add("SplitButton", SplitButton("Share").Group)
					add("PrimarySplitButton", PrimarySplitButton("Send").Group)
					add("TextInput", TextInput(NewSignal("x")).Element)
					add("Select", Select(NewSignal("a"), []string{"a", "b"}))
					add("Segmented", Segmented(NewSignal(0), "A", "B").Element)
					add("NumberInput", NumberInput(NewSignal(1.0), 0, 10, 1).Element)
					add("DecimalInput", DecimalInput(NewSignal("1.0"), "0", "10", "0.1").Element)
					add("SearchField", SearchField(NewSignal("q")).Element)
					add("DateInput", DateInput(NewSignal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))))
					add("TimeInput", TimeInput(NewSignal(time.Date(2026, 1, 2, 9, 30, 0, 0, time.UTC))).Element)
					add("MenuButton", MenuButton("More", func(m *Menu) { m.Item("One") }))
					add("Toggle", Toggle(NewSignal(false), "Bold"))
				})
			}, 1600, 100)
			tt.Frame()
			check := func(state string) {
				t.Helper()
				want := controls[0].el.Bounds().H
				for _, c := range controls[1:] {
					got := c.el.Bounds().H
					if math.Abs(float64(got-want)) > 0.01 {
						t.Errorf("%s: %s height = %.2f, want %.2f (Button)", state, c.name, got, want)
					}
				}
			}
			check("active")
			tt.SetWindowActive(false)
			check("inactive")
			tt.SetWindowActive(true)
			check("active-again")
		})
	}
}

// TestPrimaryButtonMatchesButtonAcrossSpacing checks that PrimaryButton
// keeps the same outer height and width as Button at compact and roomy
// Theme.Spacing values too.
func TestPrimaryButtonMatchesButtonAcrossSpacing(t *testing.T) {
	for _, spacing := range []float32{3, 4, 5} {
		var plain, prime Element
		tt := NewTester(func() {
			th := *LightTheme()
			th.Spacing = spacing
			Current().SetTheme(&th)
			Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				plain = Button("Save")
				prime = PrimaryButton("Save")
			})
		}, 400, 80)
		tt.Frame()
		pb, qb := plain.Bounds(), prime.Bounds()
		if pb.W != qb.W || pb.H != qb.H {
			t.Errorf("Spacing %v: PrimaryButton %vx%v != Button %vx%v", spacing, qb.W, qb.H, pb.W, pb.H)
		}
		tt.SetWindowActive(false)
		qb2 := prime.Bounds()
		if qb2.W != pb.W || qb2.H != pb.H {
			t.Errorf("Spacing %v inactive: PrimaryButton %vx%v != Button %vx%v", spacing, qb2.W, qb2.H, pb.W, pb.H)
		}
	}
}

// TestControlsTakeExplicitHeight checks that an explicit style.Height on
// controls sets their outer border-box height consistently, including
// compact heights under 28 DIP on TextInput, SearchField and TimeInput.
func TestControlsTakeExplicitHeight(t *testing.T) {
	for _, h := range []float32{28, 24} {
		var controls []struct {
			name string
			el   Element
		}
		var num *NumberInputElement
		add := func(k string, el Element) { controls = append(controls, struct{ name string; el Element }{k, el}) }
		tt := NewTester(func() {
			st := style.Height(h)
			Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				add("Button", Button("OK").Style(st))
				add("PrimaryButton", PrimaryButton("Save").Style(st))
				add("TextInput", TextInput(NewSignal("x")).Style(st))
				add("Select", Select(NewSignal("a"), []string{"a", "b"}).Style(st))
				add("Segmented", Segmented(NewSignal(0), "A", "B").Style(st))
				add("Tabs", Tabs(NewSignal(0), "One", "Two").Style(st))
				num = NumberInput(NewSignal(1.0), 0, 10, 1).Style(st)
				add("NumberInput", num.Element)
				add("SearchField", SearchField(NewSignal("q")).Style(st))
				add("DateInput", DateInput(NewSignal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))).Style(st))
				add("TimeInput", TimeInput(NewSignal(time.Date(2026, 1, 2, 9, 30, 0, 0, time.UTC))).Style(st).Element)
			})
		}, 1400, 80)
		tt.Frame()
		for _, c := range controls {
			if got := c.el.Bounds().H; got != h {
				t.Errorf("Height(%v): %s height = %v, want %v", h, c.name, got, h)
			}
		}
		for _, part := range []struct {
			name string
			el   Element
		}{
			{"NumberInput.Input", num.Input().Element},
			{"NumberInput.Decrease", num.Decrease()},
			{"NumberInput.Increase", num.Increase()},
		} {
			if got := part.el.Bounds().H; got != h {
				t.Errorf("Height(%v): %s height = %v, want %v", h, part.name, got, h)
			}
		}
	}
}

// TestTextInputCentersTextAtTightHeight checks that when a TextInput is
// given an explicit Height tighter than its default padding + line height,
// its text, caret, baseline and placeholder stay vertically centered in
// the input box without needing custom padding (#4962).
func TestTextInputCentersTextAtTightHeight(t *testing.T) {
	for _, h := range []float32{28, 24} {
		var btn, inp, ph Element
		tt := NewTester(func() {
			th := *LightTheme()
			th.FontSize = 14
			Current().SetTheme(&th)
			Row().Style(style.Padding(10), style.Gap(8), style.Align(style.Center)).Children(func() {
				btn = Button("Ag").Style(style.Height(h))
				inp = TextInput(NewSignal("Ag")).AutoFocus().Style(style.Height(h), style.Width(100))
				ph = TextInput(NewSignal("")).Placeholder("Ag").Style(style.Height(h), style.Width(100))
			})
		}, 400, 80)
		tt.Frame()

		e := tt.e
		ed := e.ext[inp.id].widget.(*textEdit)
		_, topEdge, _, _ := e.style(inp.id).edges()
		lineH := ed.layoutOf(0).Height
		inBox := inp.Bounds()
		textTop := topEdge - ed.scrollY
		textBot := textTop + lineH
		topGap := textTop
		botGap := inBox.H - textBot
		if math.Abs(float64(topGap-botGap)) > 0.05 {
			t.Errorf("Height(%v): TextInput text is off-center: topGap=%.2f botGap=%.2f (boxH=%.2f lineH=%.2f scrollY=%.2f)",
				h, topGap, botGap, inBox.H, lineH, ed.scrollY)
		}

		// Baseline should match the sibling Button's text baseline.
		inBase, ok := ed.firstBaseline()
		if !ok {
			t.Fatalf("Height(%v): TextInput has no baseline", h)
		}
		btnText := e.n(btn.id).first
		btnLineTop := e.n(btnText).y
		if math.Abs(float64(textTop-btnLineTop)) > 0.05 {
			t.Errorf("Height(%v): TextInput textTop=%.2f != Button textTop=%.2f", h, textTop, btnLineTop)
		}
		if math.Abs(float64(inBase-(textTop+ed.layoutOf(0).Lines[0].Baseline))) > 0.05 {
			t.Errorf("Height(%v): firstBaseline=%.2f doesn't match painted line baseline=%.2f", h, inBase, textTop+ed.layoutOf(0).Lines[0].Baseline)
		}

		// IME caret rect is vertically centered inside the input box.
		ime := ed.inputState()
		caretMid := ime.Caret.Y + ime.Caret.H/2
		boxMid := float64(inBox.Y + inBox.H/2)
		if math.Abs(caretMid-boxMid) > 0.5 {
			t.Errorf("Height(%v): IME caret midpoint=%.2f != input midpoint=%.2f", h, caretMid, boxMid)
		}

		// Rendered ink of placeholder matches rendered ink vertical band of value.
		img := tt.Image()
		inkBand := func(box Rect) (minY, maxY int) {
			minY, maxY = int(box.Y+box.H), int(box.Y)
			bg := img.RGBAAt(int(box.X+2), int(box.Y+2))
			for y := int(box.Y) + 2; y < int(box.Y+box.H)-2; y++ {
				for x := int(box.X) + 4; x < int(box.X+box.W)-4; x++ {
					if img.RGBAAt(x, y) != bg {
						if y < minY {
							minY = y
						}
						if y > maxY {
							maxY = y
						}
					}
				}
			}
			return minY, maxY
		}
		phBox := ph.Bounds()
		phMinY, phMaxY := inkBand(phBox)
		if phMinY > phMaxY {
			t.Fatalf("Height(%v): placeholder rendered no ink", h)
		}
		phTopMargin := float64(phMinY) - float64(phBox.Y)
		phBotMargin := float64(phBox.Y+phBox.H-1) - float64(phMaxY)
		// Allow slight ascender/descender asymmetry of "Ag", but check it is
		// within 1 px of the Button's own "Ag" ink band.
		btnBox := btn.Bounds()
		btnMinY, btnMaxY := inkBand(btnBox)
		btnTopMargin := float64(btnMinY) - float64(btnBox.Y)
		btnBotMargin := float64(btnBox.Y+btnBox.H-1) - float64(btnMaxY)
		if math.Abs(phTopMargin-btnTopMargin) > 1.0 || math.Abs(phBotMargin-btnBotMargin) > 1.0 {
			t.Errorf("Height(%v): placeholder ink margins (top=%.1f bot=%.1f) differ from Button (top=%.1f bot=%.1f)",
				h, phTopMargin, phBotMargin, btnTopMargin, btnBotMargin)
		}
	}
}
