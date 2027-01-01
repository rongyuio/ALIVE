package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestTesterMenuDrawnPopoverButton: Menu, ChooseMenuItem and CloseMenu
// work on a PopoverMenuButton's drawn menu — listing items and
// separators, choosing top-level and submenu items, rejecting disabled
// or missing items without closing, and closing cleanly with Open,
// PopoverMenuOpen and focus updated while SystemMenu stays nil.
func TestTesterMenuDrawnPopoverButton(t *testing.T) {
	var c *Context
	open := NewSignal(false)
	var chosen []string
	var hi []string
	tt := NewTester(func() {
		c = Current()
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			Button("More").PopoverMenuButton(func(m *Menu) {
				m.Item("Edit").
					OnHighlight(func(on bool) { hi = append(hi, fmt.Sprintf("Edit:%v", on)) }).
					OnClick(func() { chosen = append(chosen, "Edit") })
				m.Item("Copy").OnClick(func() { chosen = append(chosen, "Copy") })
				m.Separator()
				m.Submenu("Export", func(m *Menu) {
					m.Item("As PNG").OnClick(func() { chosen = append(chosen, "PNG") })
					m.Submenu("Code", func(m *Menu) {
						m.Item("cURL").OnClick(func() { chosen = append(chosen, "cURL") })
						m.Item("Disabled sub").Disabled(true).OnClick(func() { chosen = append(chosen, "no") })
					})
				})
				m.Item("Delete").Disabled(true).OnClick(func() { chosen = append(chosen, "Delete") })
			}, PopoverMenuButtonOptions{Open: open})
		})
	}, 320, 240)

	if tt.Menu() != nil {
		t.Fatalf("Menu() before click = %q, want nil", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Edit"); err == nil {
		t.Fatal("ChooseMenuItem before click succeeded")
	}

	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if tt.SystemMenu() != nil {
		t.Fatalf("SystemMenu() = %v, want nil for PopoverMenuButton", tt.SystemMenu())
	}
	want := []string{"Edit", "Copy", "-", "Export", "Delete"}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("Menu() = %q, want %q", got, want)
	}

	// Error paths leave the menu open.
	for _, tc := range []struct {
		path []string
		want string
	}{
		{[]string{"Missing"}, "no menu item"},
		{[]string{"-"}, "no menu item"},
		{[]string{"Delete"}, "disabled"},
		{[]string{"Edit", "Child"}, "no submenu"},
		{[]string{"Export", "Missing"}, "no menu item"},
		{[]string{"Export", "Code", "Disabled sub"}, "disabled"},
	} {
		err := tt.ChooseMenuItem(tc.path...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("ChooseMenuItem(%q) = %v, want error containing %q", tc.path, err, tc.want)
		}
		if got := tt.Menu(); !slices.Equal(got, want) {
			t.Fatalf("after failed ChooseMenuItem(%q), Menu() = %q, want still open", tc.path, got)
		}
	}

	// Empty path is a no-op, as for system menus.
	if err := tt.ChooseMenuItem(); err != nil {
		t.Errorf("ChooseMenuItem() = %v", err)
	}
	if tt.Menu() == nil {
		t.Fatal("ChooseMenuItem() closed the menu")
	}

	// Highlighting an item, then choosing it, clears its highlight before OnClick.
	tt.Key(0, KeyDown)
	hi = nil
	if err := tt.ChooseMenuItem("Edit"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(chosen, []string{"Edit"}) {
		t.Fatalf("chosen = %q, want [Edit]", chosen)
	}
	if !slices.Equal(hi, []string{"Edit:false"}) {
		t.Errorf("highlight transitions = %q, want [Edit:false]", hi)
	}
	if tt.Menu() != nil || open.Peek() || c.PopoverMenuOpen() || tt.HasText("Copy") {
		t.Fatalf("after ChooseMenuItem: Menu=%q open=%v PopoverMenuOpen=%v HasText=%v", tt.Menu(), open.Peek(), c.PopoverMenuOpen(), tt.HasText("Copy"))
	}
	if !tt.Focused("More") {
		t.Error("focus did not return to More after ChooseMenuItem")
	}

	// Deep submenu path works directly without opening submenus first.
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Export", "Code", "cURL"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(chosen, []string{"Edit", "cURL"}) || tt.Menu() != nil {
		t.Fatalf("chosen = %q, Menu = %q", chosen, tt.Menu())
	}

	// CloseMenu closes the drawn menu (including any open submenu) without choosing.
	open.Set(true)
	tt.Frame()
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("after Open.Set(true): Menu() = %q", got)
	}
	tt.Hover("Export")
	if !tt.HasText("As PNG") {
		t.Fatal("submenu Export did not open on Hover")
	}
	tt.CloseMenu()
	if tt.Menu() != nil || open.Peek() || c.PopoverMenuOpen() || tt.HasText("Edit") || tt.HasText("As PNG") {
		t.Fatalf("after CloseMenu: Menu=%q open=%v PopoverMenuOpen=%v Edit=%v PNG=%v",
			tt.Menu(), open.Peek(), c.PopoverMenuOpen(), tt.HasText("Edit"), tt.HasText("As PNG"))
	}
	if len(chosen) != 2 {
		t.Errorf("CloseMenu ran an item: chosen = %q", chosen)
	}
}

// TestTesterMenuDrawnContextAndPresentation: Menu, ChooseMenuItem and
// CloseMenu work identically across PopoverMenu, PopoverMenus and
// SetSystemMenus(false), including custom Content items, dynamic updates
// and items scrolled past the panel's viewport.
func TestTesterMenuDrawnContextAndPresentation(t *testing.T) {
	t.Run("PopoverMenu", func(t *testing.T) {
		var chosen string
		tt := NewTester(func() {
			Row().Style(style.Padding(12)).Children(func() { Text("Item") }).PopoverMenu(func(m *Menu) {
				m.Item("Rename").OnClick(func() { chosen = "Rename" })
				m.Separator()
				m.Item("Custom").Content(func(MenuItemContent) { Text("Rendered differently") }).OnClick(func() { chosen = "Custom" })
			})
		}, 300, 200)
		if err := tt.RightClick("Item"); err != nil {
			t.Fatal(err)
		}
		if got, want := tt.Menu(), []string{"Rename", "-", "Custom"}; !slices.Equal(got, want) {
			t.Fatalf("Menu() = %q, want %q", got, want)
		}
		if err := tt.ChooseMenuItem("Custom"); err != nil {
			t.Fatal(err)
		}
		if chosen != "Custom" || tt.Menu() != nil {
			t.Fatalf("chosen = %q, Menu = %q", chosen, tt.Menu())
		}
	})

	t.Run("PopoverMenusAndSetSystemMenusFalse", func(t *testing.T) {
		for _, mode := range []string{"PopoverMenus", "SetSystemMenus(false)"} {
			t.Run(mode, func(t *testing.T) {
				var chosen string
				tt := NewTester(func() {
					if mode == "PopoverMenus" {
						Current().SetMenuPresentation(PopoverMenus)
					}
					MenuButton("Actions", func(m *Menu) {
						m.Item("Duplicate").OnClick(func() { chosen = "Duplicate" })
						m.Submenu("Move", func(m *Menu) {
							m.Item("Archive").OnClick(func() { chosen = "Archive" })
						})
					})
				}, 300, 200)
				if mode == "SetSystemMenus(false)" {
					tt.SetSystemMenus(false)
				}
				if err := tt.Click("Actions"); err != nil {
					t.Fatal(err)
				}
				if tt.SystemMenu() != nil {
					t.Fatal("expected drawn menu, got SystemMenu")
				}
				if got, want := tt.Menu(), []string{"Duplicate", "Move"}; !slices.Equal(got, want) {
					t.Fatalf("Menu() = %q, want %q", got, want)
				}
				if err := tt.ChooseMenuItem("Move", "Archive"); err != nil {
					t.Fatal(err)
				}
				if chosen != "Archive" || tt.Menu() != nil {
					t.Fatalf("chosen = %q, Menu = %q", chosen, tt.Menu())
				}
			})
		}
	})

	t.Run("DynamicAndScrolled", func(t *testing.T) {
		filter := NewSignal("")
		var chosen string
		tt := NewTester(func() {
			PopoverMenuButton("Long", func(m *Menu) {
				q := filter.Get()
				for i := range 40 {
					label := fmt.Sprintf("Entry %02d", i)
					if q == "" || strings.Contains(label, q) {
						m.Item(label).OnClick(func() { chosen = label })
					}
				}
			})
		}, 240, 140)
		if err := tt.Click("Long"); err != nil {
			t.Fatal(err)
		}
		if got := tt.Menu(); len(got) != 40 || got[39] != "Entry 39" {
			t.Fatalf("Menu() len=%d last=%q", len(got), func() string {
				if len(got) == 0 {
					return ""
				}
				return got[len(got)-1]
			}())
		}
		// Choosing an item below the scroll fold works directly.
		if err := tt.ChooseMenuItem("Entry 39"); err != nil {
			t.Fatal(err)
		}
		if chosen != "Entry 39" || tt.Menu() != nil {
			t.Fatalf("chosen = %q, Menu = %q", chosen, tt.Menu())
		}

		// Live signal updates reflected in Menu().
		if err := tt.Click("Long"); err != nil {
			t.Fatal(err)
		}
		filter.Set("3")
		tt.Frame()
		got := tt.Menu()
		if !slices.Contains(got, "Entry 03") || slices.Contains(got, "Entry 01") {
			t.Fatalf("filtered Menu() = %q", got)
		}
		filter.Set("no-such-entry")
		tt.Frame()
		if tt.Menu() != nil {
			t.Fatalf("empty filtered menu still open: %q", tt.Menu())
		}
	})
}
