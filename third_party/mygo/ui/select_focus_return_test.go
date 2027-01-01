package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func sendAccessAction(t *testing.T, tt *Tester, name string, action platform.AccessActionKind) {
	t.Helper()
	info, ok := tt.AccessNamed(name)
	if !ok {
		t.Fatalf("no accessible element named %q", name)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: info.ID, Action: action})
}

// TestSelectFocusReturnWhenOpenedFromStaleFocus verifies that Select,
// SelectBase, and SelectBaseOpen return focus to their trigger (and move
// Tab / Shift+Tab from their trigger) even when another control such as an
// off-screen TextInput held focus when the options opened via assistive
// technology or the caller's open signal.
func TestSelectFocusReturnWhenOpenedFromStaleFocus(t *testing.T) {
	type openKind struct {
		name      string
		useSignal bool
		open      func(t *testing.T, tt *Tester, openSig *Signal[bool])
	}
	openKinds := []openKind{
		{
			name: "Select/AccessPress",
			open: func(t *testing.T, tt *Tester, _ *Signal[bool]) {
				sendAccessAction(t, tt, "Choice", platform.AccessPress)
			},
		},
		{
			name: "Select/AccessExpand",
			open: func(t *testing.T, tt *Tester, _ *Signal[bool]) {
				sendAccessAction(t, tt, "Choice", platform.AccessExpand)
			},
		},
		{
			name:      "SelectBase/AccessPress",
			useSignal: true,
			open: func(t *testing.T, tt *Tester, _ *Signal[bool]) {
				sendAccessAction(t, tt, "Choice", platform.AccessPress)
			},
		},
		{
			name:      "SelectBaseOpen/AccessExpand",
			useSignal: true,
			open: func(t *testing.T, tt *Tester, _ *Signal[bool]) {
				sendAccessAction(t, tt, "Choice", platform.AccessExpand)
			},
		},
		{
			name:      "SelectBaseOpen/Signal",
			useSignal: true,
			open: func(t *testing.T, tt *Tester, openSig *Signal[bool]) {
				openSig.Set(true)
				tt.Frame()
			},
		},
	}

	type closeKind struct {
		name string
		run  func(t *testing.T, tt *Tester, chosen *Signal[string], outsideClicks *int)
	}
	closeKinds := []closeKind{
		{
			name: "Escape",
			run: func(t *testing.T, tt *Tester, chosen *Signal[string], _ *int) {
				tt.Key(0, KeyEscape)
				if tt.HasExactText("Gamma") {
					t.Fatalf("Escape left options open: %q", tt.Texts())
				}
				if chosen.Peek() != "Alpha" {
					t.Errorf("Escape changed choice to %q", chosen.Peek())
				}
				wantFocus(t, tt, "Choice")
				if tt.Focused("Old") {
					t.Error("Escape returned focus to stale TextInput")
				}
			},
		},
		{
			name: "Enter",
			run: func(t *testing.T, tt *Tester, chosen *Signal[string], _ *int) {
				tt.Key(0, KeyDown)
				tt.Key(0, KeyEnter)
				if chosen.Peek() != "Beta" || tt.HasExactText("Gamma") {
					t.Fatalf("Enter: chosen=%q texts=%q", chosen.Peek(), tt.Texts())
				}
				wantFocus(t, tt, "Choice")
				if tt.Focused("Old") {
					t.Error("Enter returned focus to stale TextInput")
				}
			},
		},
		{
			name: "ClickOption",
			run: func(t *testing.T, tt *Tester, chosen *Signal[string], _ *int) {
				if err := tt.Click("Gamma"); err != nil {
					t.Fatal(err)
				}
				if chosen.Peek() != "Gamma" || tt.HasExactText("Beta") {
					t.Fatalf("Click option: chosen=%q texts=%q", chosen.Peek(), tt.Texts())
				}
				wantFocus(t, tt, "Choice")
				if tt.Focused("Old") {
					t.Error("Click option returned focus to stale TextInput")
				}
			},
		},
		{
			name: "Tab",
			run: func(t *testing.T, tt *Tester, chosen *Signal[string], _ *int) {
				tt.Key(0, KeyTab)
				if tt.HasExactText("Gamma") || chosen.Peek() != "Alpha" {
					t.Fatalf("Tab: chosen=%q texts=%q", chosen.Peek(), tt.Texts())
				}
				wantFocus(t, tt, "After")
				if tt.Focused("AfterOld") || tt.Focused("Old") {
					t.Error("Tab moved from stale TextInput instead of Select trigger")
				}
			},
		},
		{
			name: "ShiftTab",
			run: func(t *testing.T, tt *Tester, chosen *Signal[string], _ *int) {
				tt.Key(Shift, KeyTab)
				if tt.HasExactText("Gamma") || chosen.Peek() != "Alpha" {
					t.Fatalf("Shift+Tab: chosen=%q texts=%q", chosen.Peek(), tt.Texts())
				}
				wantFocus(t, tt, "Before")
				if tt.Focused("Old") {
					t.Error("Shift+Tab moved from stale TextInput instead of Select trigger")
				}
			},
		},
		{
			name: "OutsideBlank",
			run: func(t *testing.T, tt *Tester, chosen *Signal[string], _ *int) {
				tt.ClickAt(Point{X: 380, Y: 280})
				if tt.HasExactText("Gamma") || chosen.Peek() != "Alpha" {
					t.Fatalf("Outside blank click: chosen=%q texts=%q", chosen.Peek(), tt.Texts())
				}
				wantFocus(t, tt, "Choice")
				if tt.Focused("Old") {
					t.Error("Outside blank click returned focus to stale TextInput")
				}
			},
		},
		{
			name: "OutsideFocusableSwallowed",
			run: func(t *testing.T, tt *Tester, chosen *Signal[string], outsideClicks *int) {
				// SelectBase sets layerSwallow so a press outside closes the
				// options without activating the button underneath and returns
				// focus to the trigger.
				r, ok := tt.Find("OutsideBtn")
				if !ok {
					t.Fatal("OutsideBtn not found")
				}
				tt.ClickAt(r.Center())
				if *outsideClicks != 0 || tt.HasExactText("Gamma") || chosen.Peek() != "Alpha" {
					t.Fatalf("Outside button click: outsideClicks=%d chosen=%q texts=%q", *outsideClicks, chosen.Peek(), tt.Texts())
				}
				wantFocus(t, tt, "Choice")
				if tt.Focused("Old") {
					t.Error("Outside button click returned focus to stale TextInput")
				}
			},
		},
	}

	for _, okind := range openKinds {
		for _, ckind := range closeKinds {
			t.Run(okind.name+"/"+ckind.name, func(t *testing.T) {
				oldText := NewSignal("stale")
				chosen := NewSignal("Alpha")
				openSig := NewSignal(false)
				outsideClicks := 0

				tt := NewTester(func() {
					Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Gap(40), style.Align(style.Start)).Children(func() {
						ScrollView().Style(style.Width(220), style.Height(150)).Children(func() {
							Column().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
								TextInput(oldText).Label("Old").Style(style.Width(180), style.Height(28))
								Button("AfterOld").Style(style.Height(28))
								Box().Style(style.Height(260))
								Button("Before").Style(style.Height(28))
								if okind.useSignal {
									sel := SelectBaseOpen(chosen, openSig)
									sel.Trigger.Label("Choice").Style(style.Width(160), style.Height(28)).Children(func() {
										Text(chosen)
									})
									sel.Popup(func(panel Element) {
										panel.Style(style.Padding(4))
										for _, opt := range []string{"Alpha", "Beta", "Gamma"} {
											sel.Item(opt).Label(opt).Style(style.Height(24), style.Padding(4)).Children(func() { Text(opt) })
										}
									})
								} else {
									Select(chosen, []string{"Alpha", "Beta", "Gamma"}).Label("Choice")
								}
								Button("After").Style(style.Height(28))
							})
						})
						Button("OutsideBtn").OnClick(func() { outsideClicks++ })
					})
				}, 440, 300)
				defer tt.Close()

				// Focus the top TextInput, then scroll it completely out of the
				// viewport while keeping focus on it.
				if err := tt.Focus("Old"); err != nil {
					t.Fatal(err)
				}
				tt.Scroll(Point{X: 100, Y: 80}, 0, 340)
				if !tt.Focused("Old") {
					t.Fatal("Old TextInput lost focus after scrolling")
				}
				if oldInfo, ok := tt.AccessNamed("Old"); !ok || !oldInfo.Offscreen {
					t.Fatalf("expected Old to be offscreen after scroll: ok=%v info=%+v", ok, oldInfo)
				}
				if choiceInfo, ok := tt.AccessNamed("Choice"); !ok || choiceInfo.Offscreen {
					t.Fatalf("expected Choice to be visible after scroll: ok=%v info=%+v", ok, choiceInfo)
				}

				okind.open(t, tt, openSig)
				if !tt.HasExactText("Gamma") {
					t.Fatalf("options did not open: %q", tt.Texts())
				}
				wantFocus(t, tt, "Alpha")

				ckind.run(t, tt, chosen, &outsideClicks)
			})
		}
	}
}

// TestSelectFocusReturnWhenNothingFocused verifies that opening a Select or
// SelectBaseOpen with no prior focused element still returns focus to the
// trigger on close and moves Tab / Shift+Tab relative to the trigger.
func TestSelectFocusReturnWhenNothingFocused(t *testing.T) {
	for _, action := range []string{"Escape", "Enter", "Tab", "ShiftTab"} {
		t.Run(action, func(t *testing.T) {
			chosen := NewSignal("One")
			openSig := NewSignal(false)
			tt := NewTester(func() {
				Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
					Button("First")
					Button("Before")
					sel := SelectBaseOpen(chosen, openSig)
					sel.Trigger.Label("Pick").Style(style.Width(120), style.Height(28)).Children(func() { Text(chosen) })
					sel.Popup(func(panel Element) {
						for _, v := range []string{"One", "Two"} {
							sel.Item(v).Label(v).Style(style.Height(24)).Children(func() { Text(v) })
						}
					})
					Button("After")
				})
			}, 400, 300)
			defer tt.Close()

			if tt.e.focused != 0 {
				t.Fatalf("expected no initial focus, got %d", tt.e.focused)
			}
			openSig.Set(true)
			tt.Frame()
			wantFocus(t, tt, "One")

			switch action {
			case "Escape":
				tt.Key(0, KeyEscape)
				wantFocus(t, tt, "Pick")
			case "Enter":
				tt.Key(0, KeyDown)
				tt.Key(0, KeyEnter)
				if chosen.Peek() != "Two" {
					t.Errorf("chosen=%q, want Two", chosen.Peek())
				}
				wantFocus(t, tt, "Pick")
			case "Tab":
				tt.Key(0, KeyTab)
				wantFocus(t, tt, "After")
			case "ShiftTab":
				tt.Key(Shift, KeyTab)
				wantFocus(t, tt, "Before")
			}
		})
	}
}

// TestSelectBaseMultipleAndVirtualFocusReturn verifies focus return on
// MultiSelect, SelectBaseMultiple, virtualized Select (>50 options),
// virtualized MultiSelect, and headless SelectParts.Items.
func TestSelectBaseMultipleAndVirtualFocusReturn(t *testing.T) {
	manyOpts := makeOptions(80)

	t.Run("MultiSelect", func(t *testing.T) {
		old := NewSignal("stale")
		tags := newStrings("Bug")
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(old).Label("Old")
				Button("Before")
				MultiSelect(tags, []string{"Bug", "Docs", "Feature"}).Label("Labels")
				Button("After")
			})
		}, 400, 300)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Labels", platform.AccessExpand)
		wantFocus(t, tt, "Bug")
		tt.Key(0, KeyDown)
		tt.Key(0, KeySpace)
		if !slices.Equal(tags.Peek(), []string{"Bug", "Docs"}) || !tt.HasExactText("Feature") {
			t.Fatalf("MultiSelect toggle failed: tags=%v texts=%q", tags.Peek(), tt.Texts())
		}
		tt.Key(0, KeyEscape)
		wantFocus(t, tt, "Labels")

		// Reopen from stale Old focus and press Tab -> After.
		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Labels", platform.AccessPress)
		tt.Key(0, KeyTab)
		wantFocus(t, tt, "After")

		// Reopen from stale Old focus and press Shift+Tab -> Before.
		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Labels", platform.AccessPress)
		tt.Key(Shift, KeyTab)
		wantFocus(t, tt, "Before")
	})

	t.Run("SelectBaseMultiple", func(t *testing.T) {
		old := NewSignal("stale")
		picked := NewSignalFunc([]int{1}, slices.Equal[[]int])
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(old).Label("Old")
				Button("Before")
				sel := SelectBaseMultiple(picked)
				sel.Trigger.Label("Days").Style(style.Width(100), style.Height(28)).Children(func() { Text("Days") })
				sel.Popup(func(panel Element) {
					for i, name := range []string{"Mon", "Tue", "Wed"} {
						sel.Item(i).Label(name).Style(style.Height(24)).Children(func() { Text(name) })
					}
				})
				Button("After")
			})
		}, 400, 300)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Days", platform.AccessPress)
		wantFocus(t, tt, "Tue")
		tt.Key(0, KeyEscape)
		wantFocus(t, tt, "Days")

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Days", platform.AccessExpand)
		tt.Key(0, KeyTab)
		wantFocus(t, tt, "After")
	})

	t.Run("VirtualSelect", func(t *testing.T) {
		old := NewSignal("stale")
		chosen := NewSignal(manyOpts[10])
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(old).Label("Old")
				Button("Before")
				Select(chosen, manyOpts).Label("Many")
				Button("After")
			})
		}, 480, 320)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Many", platform.AccessPress)
		wantFocus(t, tt, manyOpts[10])
		tt.Key(0, KeyEscape)
		wantFocus(t, tt, "Many")

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Many", platform.AccessExpand)
		tt.Key(0, KeyDown)
		tt.Key(0, KeyEnter)
		if chosen.Peek() != manyOpts[11] {
			t.Errorf("chosen=%q, want %q", chosen.Peek(), manyOpts[11])
		}
		wantFocus(t, tt, "Many")

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Many", platform.AccessPress)
		tt.Key(0, KeyTab)
		wantFocus(t, tt, "After")

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Many", platform.AccessPress)
		tt.Key(Shift, KeyTab)
		wantFocus(t, tt, "Before")
	})

	t.Run("VirtualMultiSelect", func(t *testing.T) {
		old := NewSignal("stale")
		chosen := newStrings(manyOpts[5])
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(old).Label("Old")
				Button("Before")
				MultiSelect(chosen, manyOpts).Label("ManyTags")
				Button("After")
			})
		}, 480, 320)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "ManyTags", platform.AccessExpand)
		wantFocus(t, tt, manyOpts[5])
		tt.Key(0, KeyEscape)
		wantFocus(t, tt, "ManyTags")

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "ManyTags", platform.AccessPress)
		tt.Key(0, KeyTab)
		wantFocus(t, tt, "After")
	})

	t.Run("SelectBaseOpenVirtualItems", func(t *testing.T) {
		old := NewSignal("stale")
		chosen := NewSignal(manyOpts[0])
		openSig := NewSignal(false)
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(old).Label("Old")
				Button("Before")
				sel := SelectBaseOpen(chosen, openSig)
				sel.Trigger.Label("VirtualPick").Style(style.Width(140), style.Height(28)).Children(func() { Text(chosen) })
				sel.Popup(func(panel Element) {
					panel.Style(style.MaxHeight(160))
					sel.Items(manyOpts, func(v string, item Element) {
						item.Style(style.Height(24)).Children(func() { Text(v) })
					}).RowHeight(24)
				})
				Button("After")
			})
		}, 480, 320)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		openSig.Set(true)
		tt.Frame()
		wantFocus(t, tt, manyOpts[0])
		tt.Key(0, KeyEscape)
		wantFocus(t, tt, "VirtualPick")

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		openSig.Set(true)
		tt.Frame()
		tt.Key(0, KeyTab)
		wantFocus(t, tt, "After")
	})
}

// TestSelectFocusReturnNestedTriggerChildPreserved verifies that if focus was
// already on a focusable child inside SelectParts.Trigger before opening,
// closing the options returns focus to that nested child rather than replacing
// it with the outer trigger.
func TestSelectFocusReturnNestedTriggerChildPreserved(t *testing.T) {
	chosen := NewSignal("A")
	openSig := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
			sel := SelectBaseOpen(chosen, openSig)
			sel.Trigger.Label("OuterTrigger").Style(style.Width(160), style.Height(30), style.Gap(6)).Children(func() {
				Text(chosen)
				ButtonBase().Label("Clear").Style(style.Width(20), style.Height(20)).OnClick(func() {})
			})
			sel.Popup(func(panel Element) {
				for _, v := range []string{"A", "B"} {
					sel.Item(v).Label(v).Style(style.Height(24)).Children(func() { Text(v) })
				}
			})
		})
	}, 400, 300)
	defer tt.Close()

	if err := tt.Focus("Clear"); err != nil {
		t.Fatal(err)
	}
	wantFocus(t, tt, "Clear")
	openSig.Set(true)
	tt.Frame()
	wantFocus(t, tt, "A")
	tt.Key(0, KeyEscape)
	wantFocus(t, tt, "Clear")
}

// TestSelectFocusReturnDelayedExitTransition verifies focus return and Tab
// navigation when the options panel leaves with an Exit transition (ghost layer).
func TestSelectFocusReturnDelayedExitTransition(t *testing.T) {
	old := NewSignal("stale")
	chosen := NewSignal("M")
	openSig := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
			TextInput(old).Label("Old")
			Button("Before")
			sel := SelectBaseOpen(chosen, openSig)
			sel.Trigger.Label("Size").Style(style.Width(120), style.Height(28)).Children(func() { Text(chosen) })
			sel.Popup(func(panel Element) {
				panel.Style(
					Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}),
					style.Exit(style.Pose(style.Transform{ScaleY: 0.25, OriginY: style.Frac(0)})),
				)
				for _, v := range []string{"S", "M", "L"} {
					sel.Item(v).Label("opt-" + v).Style(style.Height(24)).Children(func() { Text(v) })
				}
			})
			Button("After")
		})
	}, 400, 300)
	defer tt.Close()

	if err := tt.Focus("Old"); err != nil {
		t.Fatal(err)
	}
	openSig.Set(true)
	tt.Advance(time.Second)
	wantFocus(t, tt, "opt-M")

	// Escape while exiting returns focus to trigger immediately and keeps it
	// after the exit animation finishes.
	tt.Key(0, KeyEscape)
	wantFocus(t, tt, "Size")
	tt.Advance(time.Second)
	wantFocus(t, tt, "Size")
	if len(tt.e.layers) != 0 {
		t.Fatalf("expected all layers gone after exit, got %d", len(tt.e.layers))
	}

	// Tab while exiting moves cleanly from trigger to After.
	if err := tt.Focus("Old"); err != nil {
		t.Fatal(err)
	}
	openSig.Set(true)
	tt.Advance(time.Second)
	wantFocus(t, tt, "opt-M")
	tt.Key(0, KeyTab)
	wantFocus(t, tt, "After")
	tt.Advance(time.Second)
	wantFocus(t, tt, "After")
}

// TestSelectFocusReturnSafetyBounds checks degradation and safety boundaries:
// external focus move while open, trigger hidden/disabled/removed (including
// nodeID reuse) before close, and unfocusable trigger at open time.
func TestSelectFocusReturnSafetyBounds(t *testing.T) {
	t.Run("ExternalFocusWhileOpenNotStolen", func(t *testing.T) {
		old := NewSignal("stale")
		chosen := NewSignal("A")
		openSig := NewSignal(false)
		var elsewhere Element
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(old).Label("Old")
				sel := SelectBaseOpen(chosen, openSig)
				sel.Trigger.Label("Choice").Style(style.Width(120), style.Height(28)).Children(func() { Text(chosen) })
				sel.Popup(func(panel Element) {
					for _, v := range []string{"A", "B"} {
						sel.Item(v).Label(v).Style(style.Height(24)).Children(func() { Text(v) })
					}
				})
				elsewhere = Button("Elsewhere")
			})
		}, 400, 300)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		openSig.Set(true)
		tt.Frame()
		wantFocus(t, tt, "A")

		// Programmatically move focus outside the open popup, then close.
		elsewhere.Focus()
		tt.Frame()
		wantFocus(t, tt, "Elsewhere")

		openSig.Set(false)
		tt.Frame()
		wantFocus(t, tt, "Elsewhere")
		if tt.Focused("Choice") {
			t.Error("closing popup stole focus back from Elsewhere")
		}
	})

	t.Run("TriggerDisabledBeforeClose", func(t *testing.T) {
		old := NewSignal("stale")
		chosen := NewSignal("A")
		openSig := NewSignal(false)
		disabled := NewSignal(false)
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(old).Label("Old")
				sel := SelectBaseOpen(chosen, openSig)
				sel.Trigger.Label("Choice").Disabled(disabled).Style(style.Width(120), style.Height(28)).Children(func() { Text(chosen) })
				sel.Popup(func(panel Element) {
					for _, v := range []string{"A", "B"} {
						sel.Item(v).Label(v).Style(style.Height(24)).Children(func() { Text(v) })
					}
				})
			})
		}, 400, 300)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		openSig.Set(true)
		tt.Frame()
		wantFocus(t, tt, "A")

		disabled.Set(true)
		tt.Frame()
		openSig.Set(false)
		tt.Frame()
		if tt.e.focused != 0 {
			t.Errorf("expected no focus after closing with disabled trigger, got %d", tt.e.focused)
		}
	})

	t.Run("TriggerHiddenBeforeClose", func(t *testing.T) {
		old := NewSignal("stale")
		chosen := NewSignal("A")
		openSig := NewSignal(false)
		hidden := NewSignal(false)
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(old).Label("Old")
				sel := SelectBaseOpen(chosen, openSig)
				sel.Trigger.Label("Choice").Hidden(hidden).Style(style.Width(120), style.Height(28)).Children(func() { Text(chosen) })
				sel.Popup(func(panel Element) {
					for _, v := range []string{"A", "B"} {
						sel.Item(v).Label(v).Style(style.Height(24)).Children(func() { Text(v) })
					}
				})
			})
		}, 400, 300)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		openSig.Set(true)
		tt.Frame()
		wantFocus(t, tt, "A")

		hidden.Set(true)
		tt.Frame()
		openSig.Set(false)
		tt.Frame()
		if tt.e.focused != 0 {
			t.Errorf("expected no focus after closing with hidden trigger, got %d", tt.e.focused)
		}
	})

	t.Run("TriggerRemovedAndNodeIDReusedBeforeClose", func(t *testing.T) {
		old := NewSignal("stale")
		chosen := NewSignal("A")
		openSig := NewSignal(false)
		showTrigger := NewSignal(true)
		showReused := NewSignal(false)
		var sel *SelectParts[string]
		var reused Element
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(old).Label("Old")
				Show(showTrigger, func() {
					sel = SelectBaseOpen(chosen, openSig)
					sel.Trigger.Label("Choice").Style(style.Width(120), style.Height(28))
				})
				sel.Popup(func(panel Element) {
					for _, v := range []string{"A", "B"} {
						sel.Item(v).Label(v).Style(style.Height(24)).Children(func() { Text(v) })
					}
				})
				Show(showReused, func() {
					reused = ButtonBase().Label("Reused").Style(style.Width(80), style.Height(24))
				})
			})
		}, 400, 300)
		defer tt.Close()

		origID, origGen := sel.Trigger.id, sel.Trigger.gen
		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		openSig.Set(true)
		tt.Frame()
		wantFocus(t, tt, "A")

		// Remove the trigger, recycle its freed nodeID, and allocate a fresh
		// focusable button reusing the exact same nodeID with a newer gen.
		showTrigger.Set(false)
		tt.e.recycle()
		showReused.Set(true)
		if reused.id != origID || reused.gen == origGen {
			t.Fatalf("expected reused nodeID %d with new gen (orig gen=%d), got id=%d gen=%d",
				origID, origGen, reused.id, reused.gen)
		}

		// Close the popup: stale retGen must reject the reused node.
		openSig.Set(false)
		tt.Frame()
		if tt.Focused("Reused") || tt.e.focused != 0 {
			t.Errorf("closing after nodeID reuse focused %d (Reused=%v), want 0", tt.e.focused, tt.Focused("Reused"))
		}
	})

	t.Run("TriggerUnfocusableAtOpenKeepsExistingReturnTarget", func(t *testing.T) {
		for _, mode := range []string{"disabled", "hidden", "inert"} {
			t.Run(mode, func(t *testing.T) {
				chosen := NewSignal("A")
				openSig := NewSignal(false)
				tt := NewTester(func() {
					Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
						Button("KeepMe")
						sel := SelectBaseOpen(chosen, openSig)
						sel.Trigger.Label("Choice").Style(style.Width(120), style.Height(28)).Children(func() { Text(chosen) })
						switch mode {
						case "disabled":
							sel.Trigger.Disabled(true)
						case "hidden":
							sel.Trigger.Hidden(true)
						case "inert":
							sel.Trigger.IgnoreInput(true)
						}
						sel.Popup(func(panel Element) {
							for _, v := range []string{"A", "B"} {
								sel.Item(v).Label(v).Style(style.Height(24)).Children(func() { Text(v) })
							}
						})
					})
				}, 400, 300)
				defer tt.Close()

				if err := tt.Focus("KeepMe"); err != nil {
					t.Fatal(err)
				}
				openSig.Set(true)
				tt.Frame()
				wantFocus(t, tt, "A")

				openSig.Set(false)
				tt.Frame()
				wantFocus(t, tt, "KeepMe")
			})
		}
	})
}

// TestPopoverAndMenuBaseFocusReturnUnchanged verifies that Popover and
// MenuBase retain their existing focus and outside-click behavior.
func TestPopoverAndMenuBaseFocusReturnUnchanged(t *testing.T) {
	t.Run("MenuBase", func(t *testing.T) {
		old := NewSignal("stale")
		open := NewSignal(false)
		otherClicks := 0
		tt := NewTester(func() {
			Row().Style(style.Padding(12), style.Gap(80), style.Align(style.Start)).Children(func() {
				Column().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
					TextInput(old).Label("Old")
					m := MenuBase(open)
					m.Trigger.Label("Actions").Style(style.Width(100), style.Height(28)).Children(func() { Text("Actions") })
					m.Popup(func(panel Element) {
						m.Item().Label("Copy").Style(style.Height(24)).Children(func() { Text("Copy") })
					})
				})
				Button("Other").OnClick(func() { otherClicks++ })
			})
		}, 480, 300)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		sendAccessAction(t, tt, "Actions", platform.AccessPress)
		wantFocus(t, tt, "Copy")
		tt.Key(0, KeyEscape)
		// MenuBase keeps layer's original return target (Old).
		wantFocus(t, tt, "Old")

		// Clicking an external button closes MenuBase and activates Other.
		sendAccessAction(t, tt, "Actions", platform.AccessPress)
		wantFocus(t, tt, "Copy")
		if err := tt.Click("Other"); err != nil {
			t.Fatal(err)
		}
		if otherClicks != 1 || open.Peek() {
			t.Fatalf("otherClicks=%d open=%v, want 1 and false", otherClicks, open.Peek())
		}
		wantFocus(t, tt, "Other")
	})

	t.Run("Popover", func(t *testing.T) {
		old := NewSignal("stale")
		open := NewSignal(false)
		otherClicks := 0
		tt := NewTester(func() {
			Row().Style(style.Padding(12), style.Gap(80), style.Align(style.Start)).Children(func() {
				Column().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
					TextInput(old).Label("Old")
					anchor := Button("Anchor")
					Popover(anchor, open, func(panel Element) {
						Button("InsidePopover")
					})
				})
				Button("Other").OnClick(func() { otherClicks++ })
			})
		}, 480, 300)
		defer tt.Close()

		if err := tt.Focus("Old"); err != nil {
			t.Fatal(err)
		}
		open.Set(true)
		tt.Frame()
		if err := tt.Focus("InsidePopover"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, KeyEscape)
		wantFocus(t, tt, "Old")

		// Clicking outside on Other closes Popover and passes click/focus to Other.
		open.Set(true)
		tt.Frame()
		if err := tt.Focus("InsidePopover"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("Other"); err != nil {
			t.Fatal(err)
		}
		if otherClicks != 1 || open.Peek() {
			t.Fatalf("otherClicks=%d open=%v, want 1 and false", otherClicks, open.Peek())
		}
		wantFocus(t, tt, "Other")
	})
}
