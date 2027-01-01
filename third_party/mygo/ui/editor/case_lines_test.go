package editor

import "testing"

// Converting a selection of several lines to a naming convention converts
// each line, which stays a line with its indentation.
func TestNamingCaseKeepsLines(t *testing.T) {
	for _, tc := range []struct {
		cmd  Command
		want string
	}{
		{SnakeCase, "\tfoo_bar\n\n\tbaz_qux \n"},
		{KebabCase, "\tfoo-bar\n\n\tbaz-qux \n"},
		{CamelCase, "\tfooBar\n\n\tbazQux \n"},
		{PascalCase, "\tFooBar\n\n\tBazQux \n"},
	} {
		ct := newEditorTest(t, "", "[\tfoo bar\n\n\tbazQux \n]end")
		ct.run(tc.cmd)
		ct.want("[" + tc.want + "]end")
	}
}

// An apostrophe inside a word does not start another; a quote before a
// word does.
func TestTitleCaseApostrophes(t *testing.T) {
	for in, want := range map[string]string{
		"don't STOP":       "Don't Stop",
		"it’s the dog’s":   "It’s The Dog’s",
		"the 'quoted' one": "The 'Quoted' One",
		"‘quoted’ too":     "‘Quoted’ Too",
		"the 90's":         "The 90's",
	} {
		ct := newEditorTest(t, "", "["+in+"]")
		ct.run(TitleCase)
		ct.want("[" + want + "]")
	}
}
