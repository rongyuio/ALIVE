package surface

import "testing"

func TestOpenableURL(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://example.com/a?b":                               true,
		"HTTP://EXAMPLE.COM":                                    true,
		"mailto:a@b.c":                                          true,
		"vscode://file/a.go":                                    true,
		"tel:+1-555-0100":                                       true,
		"ms-settings:privacy":                                   true,
		"x-apple.systempreferences:com.apple.preference.shared": true,
		"file:///C:/dir/main.go":                                true,
		`file://C:\report.html`:                                 true,
		"":                                                      false,
		"calc":                                                  false,
		"calc.exe":                                              false,
		"/notes/42":                                             false,
		"edit":                                                  false,
		`\\host\x.exe`:                                          false,
		`\\host\c:\x.exe`:                                       false,
		`C:\Windows\win.ini`:                                    false,
		"C:/Windows/win.ini":                                    false,
		"c:calc.exe":                                            false,
		"javascript:alert(1)":                                   false,
		"JaVaScRiPt:alert(1)":                                   false,
		" javascript:alert(1)":                                  false,
		"java\tscript:alert(1)":                                 false,
		"vbscript:msgbox(1)":                                    false,
		"data:text/html,<script>alert(1)</script>":              false,
		"DATA:text/plain,hi":                                    false,
		"https:":                                                false,
		"https:   ":                                             false,
		"https://example.com\ncalc":                             false,
		"https://example.com\x00":                               false,
		"https://example.com\x7f":                               false,
		"12:30:45":                                              false,
		"://example.com":                                        false,
		"foo bar:baz":                                           false,
	} {
		if got := OpenableURL(raw); got != want {
			t.Errorf("OpenableURL(%q) = %v, want %v", raw, got, want)
		}
	}
}
