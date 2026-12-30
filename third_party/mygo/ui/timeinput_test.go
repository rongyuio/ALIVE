package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
)

func TestTimeInputStyling(t *testing.T) {
	alarm := NewSignal(time.Date(2026, 10, 4, 7, 30, 0, 0, time.UTC))
	tint := style.RGB(0x11, 0x22, 0x33)
	fg := style.RGB(0x44, 0x55, 0x66)
	outline := style.RGB(0x77, 0x88, 0x99)
	focusBorder := style.RGB(0xAA, 0xBB, 0xCC)
	sepColor := style.RGB(0x22, 0x88, 0x44)
	sepColor2 := style.RGB(0x99, 0x33, 0x11)

	var ti *TimeInputElement
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			ti = TimeInput(alarm).
				Label("Alarm").
				Style(
					style.Padding(4, 10),
					style.MinHeight(36),
					style.FocusWithin(style.BorderColor(focusBorder)),
				).
				SegmentStyle(
					style.Padding(2, 6),
					style.Radius(8),
					style.Focused(
						style.Background(tint),
						style.TextColor(fg),
						style.BorderWidth(1),
						style.BorderColor(outline),
					),
				).
				SeparatorStyle(style.TextColor(sepColor), style.Padding(0, 4))
		})
	}, 300, 120)
	tt.SetRegion(i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24})

	// Group style overrides timeInputStyle.
	gs := tt.e.paintStyle(ti.id)
	if gs.Padding.Top != 4 || gs.Padding.Left != 10 || gs.MinHeight != 36 {
		t.Errorf("group style padding=%+v minHeight=%v, want top=4 left=10 minHeight=36", gs.Padding, gs.MinHeight)
	}
	if tt.e.theme.Resolve(gs.BorderColor) == focusBorder {
		t.Errorf("unfocused group border already equals focusBorder")
	}

	// Separator style overrides timeSepStyle.
	sep := tt.e.paintStyle(ti.ti.sep.id)
	if got := tt.e.theme.Resolve(sep.TextColor); got != sepColor {
		t.Errorf("separator color = %v, want %v", got, sepColor)
	}
	if sep.Padding.Left != 4 || sep.Padding.Right != 4 {
		t.Errorf("separator padding = %+v, want left/right=4", sep.Padding)
	}

	// Focusing hours applies FocusWithin on group and custom Focused on the segment.
	ti.Focus()
	tt.Frame()
	if !tt.Focused("07") {
		t.Fatalf("Focus() did not focus hours segment")
	}
	gs = tt.e.paintStyle(ti.id)
	if got := tt.e.theme.Resolve(gs.BorderColor); got != focusBorder {
		t.Errorf("focused group border = %v, want %v", got, focusBorder)
	}
	hours := tt.e.paintStyle(ti.ti.segs[0].id)
	if hours.Padding.Top != 2 || hours.Padding.Left != 6 || hours.Radius != 8 {
		t.Errorf("hours padding=%+v radius=%v, want top=2 left=6 radius=8", hours.Padding, hours.Radius)
	}
	if got := tt.e.theme.Resolve(hours.Background); got != tint {
		t.Errorf("focused hours background = %v, want %v", got, tint)
	}
	if got := tt.e.theme.Resolve(hours.TextColor); got != fg {
		t.Errorf("focused hours text color = %v, want %v", got, fg)
	}
	if hours.BorderWidth != 1 || tt.e.theme.Resolve(hours.BorderColor) != outline {
		t.Errorf("focused hours border = %v / %v, want 1 / %v", hours.BorderWidth, tt.e.theme.Resolve(hours.BorderColor), outline)
	}

	// Unfocused minutes segment keeps custom padding/radius without the focused fill.
	mins := tt.e.paintStyle(ti.ti.segs[1].id)
	if mins.Padding.Left != 6 || mins.Radius != 8 {
		t.Errorf("minutes padding=%+v radius=%v, want left=6 radius=8", mins.Padding, mins.Radius)
	}
	if got := tt.e.theme.Resolve(mins.Background); got == tint {
		t.Errorf("unfocused minutes got focused background %v", got)
	}

	// Additional calls merge over previous calls.
	ti.SeparatorStyle(style.TextColor(sepColor2))
	tt.Frame()
	if got := tt.e.theme.Resolve(tt.e.paintStyle(ti.ti.sep.id).TextColor); got != sepColor2 {
		t.Errorf("chained SeparatorStyle color = %v, want %v", got, sepColor2)
	}

	// Styles persist across 24h -> 12h and locale rebuilds (including newly added AM/PM segment and fr-CA separator).
	tt.SetRegion(i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12})
	if len(ti.ti.segs) != 3 {
		t.Fatalf("12-hour mode segments = %d, want 3", len(ti.ti.segs))
	}
	if err := tt.Click("AM"); err != nil {
		t.Fatal(err)
	}
	am := tt.e.paintStyle(ti.ti.segs[2].id)
	if got := tt.e.theme.Resolve(am.Background); got != tint {
		t.Errorf("focused AM background after 24h->12h = %v, want %v", got, tint)
	}
	if got := tt.e.theme.Resolve(am.TextColor); got != fg {
		t.Errorf("focused AM text color after 24h->12h = %v, want %v", got, fg)
	}
	if got := tt.e.theme.Resolve(tt.e.paintStyle(ti.ti.sep.id).TextColor); got != sepColor2 {
		t.Errorf("separator color after 24h->12h = %v, want %v", got, sepColor2)
	}

	// Switching to period-first Chinese keeps styles and focuses period first.
	tt.SetLocale("zh-Hans")
	ti.Focus()
	tt.Frame()
	if !tt.Focused("上午") {
		t.Fatalf("Focus() in zh-Hans 12h did not focus day period segment")
	}
	zhPeriod := tt.e.paintStyle(ti.ti.segs[0].id)
	if got := tt.e.theme.Resolve(zhPeriod.Background); got != tint {
		t.Errorf("zh-Hans focused period background = %v, want %v", got, tint)
	}

	// Switching to fr-CA keeps separator style on " h ".
	tt.SetLocale("fr-CA")
	tt.SetRegion(i18n.Region{Locale: "fr-CA", FirstWeekday: time.Sunday, HourCycle: 24})
	if !tt.HasText(" h ") {
		t.Fatalf("fr-CA texts = %q, want separator \" h \"", shownTexts(tt))
	}
	if got := tt.e.theme.Resolve(tt.e.paintStyle(ti.ti.sep.id).TextColor); got != sepColor2 {
		t.Errorf("fr-CA separator color = %v, want %v", got, sepColor2)
	}
}

func TestTimeInputClearDefaultFocusAndInvalidPrecedence(t *testing.T) {
	alarm := NewSignal(time.Date(2026, 10, 4, 7, 30, 0, 0, time.UTC))
	invalid := NewSignal(false)
	var ti *TimeInputElement
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			ti = TimeInput(alarm).
				Label("Alarm").
				Style(style.FocusWithin()).
				SegmentStyle(style.Focused())
			ti.Invalid(invalid)
		})
	}, 300, 120)
	tt.SetRegion(i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24})

	defaultBorder := tt.e.theme.Resolve(tt.e.paintStyle(ti.id).BorderColor)
	defaultSegBg := tt.e.theme.Resolve(tt.e.paintStyle(ti.ti.segs[0].id).Background)
	defaultSegText := tt.e.theme.Resolve(tt.e.paintStyle(ti.ti.segs[0].id).TextColor)

	ti.Focus()
	tt.Frame()
	if !tt.Focused("07") {
		t.Fatal("hours not focused")
	}
	// Empty FocusWithin() cleared the default Accent border.
	if got := tt.e.theme.Resolve(tt.e.paintStyle(ti.id).BorderColor); got != defaultBorder {
		t.Errorf("cleared FocusWithin border = %v, want default %v", got, defaultBorder)
	}
	// Empty Focused() cleared the default Accent background and AccentText color.
	focusedHours := tt.e.paintStyle(ti.ti.segs[0].id)
	if got := tt.e.theme.Resolve(focusedHours.Background); got != defaultSegBg {
		t.Errorf("cleared Focused segment background = %v, want %v", got, defaultSegBg)
	}
	if got := tt.e.theme.Resolve(focusedHours.TextColor); got != defaultSegText {
		t.Errorf("cleared Focused segment text color = %v, want %v", got, defaultSegText)
	}

	// Default TimeInput: Invalid border wins over FocusWithin border while focused.
	var tiDefault *TimeInputElement
	tt2 := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			tiDefault = TimeInput(alarm).Label("Alarm")
			tiDefault.Invalid(invalid)
		})
	}, 300, 120)
	tt2.SetRegion(i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24})
	tiDefault.Focus()
	tt2.Frame()
	accent := tt2.e.theme.Resolve(style.Palette.Accent)
	danger := tt2.e.theme.Resolve(style.Palette.Danger)
	if got := tt2.e.theme.Resolve(tt2.e.paintStyle(tiDefault.id).BorderColor); got != accent {
		t.Errorf("default focused border = %v, want Accent %v", got, accent)
	}
	invalid.Set(true)
	tt2.Frame()
	if got := tt2.e.theme.Resolve(tt2.e.paintStyle(tiDefault.id).BorderColor); got != danger {
		t.Errorf("invalid focused border = %v, want Danger %v", got, danger)
	}
}

func TestTimeInputReactiveSegmentStyleAndAutoFocus(t *testing.T) {
	alarm := NewSignal(time.Date(2026, 10, 4, 7, 30, 0, 0, time.UTC))
	highlight := NewSignal(false)
	show := NewSignal(true)
	hiColor := style.RGB(0xDD, 0xEE, 0xFF)
	var ti *TimeInputElement

	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			Show(show, func() {
				ti = TimeInput(alarm).
					Label("Alarm").
					AutoFocus().
					SegmentStyle(style.When(highlight, style.Background(hiColor)))
			})
		})
	}, 300, 120)

	if len(ti.ti.segs) < 2 || tt.e.focused != ti.ti.segs[0].id {
		t.Fatalf("AutoFocus did not focus first segment: focused=%v", tt.e.focused)
	}
	if got := tt.e.theme.Resolve(tt.e.paintStyle(ti.ti.segs[1].id).Background); got == hiColor {
		t.Fatalf("highlight off, yet unfocused segment background is %v", got)
	}
	highlight.Set(true)
	tt.Frame()
	if got := tt.e.theme.Resolve(tt.e.paintStyle(ti.ti.segs[1].id).Background); got != hiColor {
		t.Errorf("highlight on: unfocused segment background = %v, want %v", got, hiColor)
	}

	// Switching region rebuilds segments while keeping reactive SegmentStyle live.
	tt.SetRegion(i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12})
	if got := tt.e.theme.Resolve(tt.e.paintStyle(ti.ti.segs[2].id).Background); got != hiColor {
		t.Errorf("after rebuild with highlight on: AM background = %v, want %v", got, hiColor)
	}
	highlight.Set(false)
	tt.Frame()
	if got := tt.e.theme.Resolve(tt.e.paintStyle(ti.ti.segs[2].id).Background); got == hiColor {
		t.Errorf("after rebuild with highlight off: AM background still %v", got)
	}

	// Unmounting and calling methods on stale or nil receiver is a safe no-op.
	show.Set(false)
	tt.Frame()
	ti.SegmentStyle(style.Padding(4))
	ti.SeparatorStyle(style.Padding(4))
	ti.Focus()
	ti.AutoFocus()

	var nilTI *TimeInputElement
	nilTI.Style(style.Padding(4)).
		Label("x").
		Disabled(true).
		SegmentStyle(style.Padding(4)).
		SeparatorStyle(style.Padding(4)).
		AutoFocus().
		Focus()
}
