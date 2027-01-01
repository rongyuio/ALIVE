//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

func TestLegacyMessageBoxRejectsActionsItCannotRepresent(t *testing.T) {
	savedLoader := taskDialogLoader
	savedMessageBoxW := messageBoxW
	t.Cleanup(func() {
		taskDialogLoader = savedLoader
		messageBoxW = savedMessageBoxW
	})
	taskDialogLoader = func() uintptr { return 0 }

	ok := platform.CurrentTexts().OK
	safe := platform.MessageBoxOptions{Buttons: []string{ok}}
	for _, tc := range []struct {
		name string
		o    platform.MessageBoxOptions
		ok   bool
	}{
		{"single OK", safe, true},
		{"custom label", platform.MessageBoxOptions{Buttons: []string{"Continue"}}, false},
		{"several buttons", platform.MessageBoxOptions{Buttons: []string{ok, platform.CurrentTexts().Cancel}}, false},
		{"different default", platform.MessageBoxOptions{Buttons: []string{ok}, DefaultID: 1}, false},
		{"different cancel", platform.MessageBoxOptions{Buttons: []string{ok}, CancelID: 1}, false},
		{"no cancel button", platform.MessageBoxOptions{Buttons: []string{ok}, CancelID: -1}, false},
		{"checkbox", platform.MessageBoxOptions{Buttons: []string{ok}, CheckboxLabel: "Remember"}, false},
		{"checked checkbox", platform.MessageBoxOptions{Buttons: []string{ok}, CheckboxChecked: true}, false},
		{"destructive", platform.MessageBoxOptions{Buttons: []string{ok}, DestructiveIDs: []int{0}}, false},
		{"empty buttons", platform.MessageBoxOptions{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := legacyMessageBoxSupported(&tc.o, tc.o.Buttons); got != tc.ok {
				t.Errorf("legacyMessageBoxSupported = %v, want %v", got, tc.ok)
			}
		})
	}

	b := &Backend{name: "MyApp"}

	t.Run("unsupported dialog fails closed without showing MessageBoxW", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			o    platform.MessageBoxOptions
		}{
			{"cancel at first position", platform.MessageBoxOptions{Buttons: []string{"Cancel", "Overwrite", "Discard"}, CancelID: 0}},
			{"explicit non-last cancel", platform.MessageBoxOptions{Buttons: []string{"Keep", "Cancel", "Discard"}, CancelID: 1}},
			{"no cancel button", platform.MessageBoxOptions{Buttons: []string{ok}, CancelID: -1}},
			{"checkbox", platform.MessageBoxOptions{Buttons: []string{ok}, CheckboxLabel: "Remember"}},
			{"destructive", platform.MessageBoxOptions{Buttons: []string{ok}, DestructiveIDs: []int{0}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				called := false
				messageBoxW = func(uintptr, string, string, uintptr) int {
					called = true
					return 1
				}
				res, err := b.showMessageBox(0, &tc.o)
				if called {
					t.Fatal("MessageBoxW was called for an unsupported dialog")
				}
				if res.Response != tc.o.CancelID || !errors.Is(err, platform.ErrUnsupported) {
					t.Fatalf("showMessageBox = (%+v, %v), want response %d and ErrUnsupported", res, err, tc.o.CancelID)
				}
			})
		}
	})

	t.Run("single OK shows MessageBoxW and succeeds", func(t *testing.T) {
		var called bool
		var gotOwner, gotStyle uintptr
		var gotText, gotTitle string
		messageBoxW = func(owner uintptr, text, title string, style uintptr) int {
			called = true
			gotOwner, gotText, gotTitle, gotStyle = owner, text, title, style
			return 1
		}
		o := platform.MessageBoxOptions{
			Type:    "warning",
			Message: "Heads up",
			Detail:  "Something happened.",
			Buttons: []string{ok},
		}
		res, err := b.showMessageBox(42, &o)
		if !called {
			t.Fatal("MessageBoxW was not called for a single OK dialog")
		}
		if gotOwner != 42 || gotTitle != "MyApp" || gotText != "Heads up\n\nSomething happened." || gotStyle != 0x30 {
			t.Errorf("MessageBoxW(%d, %q, %q, %#x) did not match expected args", gotOwner, gotText, gotTitle, gotStyle)
		}
		if res.Response != 0 || err != nil {
			t.Fatalf("showMessageBox = (%+v, %v), want response 0 and no error", res, err)
		}
	})

	t.Run("empty buttons defaults to localized OK", func(t *testing.T) {
		savedTexts := platform.CurrentTexts()
		t.Cleanup(func() { platform.SetTexts(savedTexts) })
		platform.SetTexts(platform.Texts{OK: "确定", Cancel: "取消"})

		called := false
		messageBoxW = func(uintptr, string, string, uintptr) int {
			called = true
			return 1
		}
		res, err := b.showMessageBox(0, &platform.MessageBoxOptions{Title: "提示", Message: "完成"})
		if !called {
			t.Fatal("MessageBoxW was not called when Buttons is empty under localized texts")
		}
		if res.Response != 0 || err != nil {
			t.Fatalf("showMessageBox = (%+v, %v), want response 0 and no error", res, err)
		}
	})
}

func TestTaskDialogButtonLabels(t *testing.T) {
	for _, test := range []struct {
		name string
		in   []string
		want []string
	}{
		{"distinct initials", []string{"Save", "Don't Save", "Cancel"}, []string{"&Save", "&Don't Save", "&Cancel"}},
		{"collisions", []string{"Save", "Set", "Sort"}, []string{"&Save", "S&et", "S&ort"}},
		{"literal ampersand", []string{"Research && Development", "Review"}, []string{"&Research && Development", "R&eview"}},
		{"stray ampersand", []string{"Save & Quit", "Cancel"}, []string{"&Save && Quit", "&Cancel"}},
		{"explicit with stray ampersand", []string{"&Save & Quit"}, []string{"&Save && Quit"}},
		{"trailing and lone ampersand", []string{"Save &", "&"}, []string{"&Save &&", "&& (&1)"}},
		{"explicit mnemonic", []string{"&Yes", "No"}, []string{"&Yes", "&No"}},
		{"explicit reserved before auto", []string{"Set", "&Save"}, []string{"S&et", "&Save"}},
		{"duplicate explicit", []string{"&Save", "&Sort", "Cancel"}, []string{"&Save", "S&ort", "&Cancel"}},
		{"multiple explicit", []string{"&Save &Cancel", "&Close"}, []string{"&Save Cancel", "&Close"}},
		{"localized words", []string{"Guardar", "Cancelar", "Eliminar"}, []string{"&Guardar", "&Cancelar", "&Eliminar"}},
		{"unicode folds", []string{"Σώσε", "ςάα"}, []string{"&Σώσε", "ς&άα"}},
		{"eleven repeated labels", []string{"A", "A", "A", "A", "A", "A", "A", "A", "A", "A", "A"},
			[]string{"&A", "A (&1)", "A (&2)", "A (&3)", "A (&4)", "A (&5)", "A (&6)", "A (&7)", "A (&8)", "A (&9)", "A (&0)"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := taskDialogButtonLabels(test.in); !slices.Equal(got, test.want) {
				t.Fatalf("taskDialogButtonLabels(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}

// TestOpenDialogOptions checks the options of open dialogs: a folder
// picker never forces items of the file system, which freezes it on WSL
// shares (#2024), even when the dialog has it by default; a file picker
// still does.
func TestOpenDialogOptions(t *testing.T) {
	const fosNoChangeDir = 0x8
	for _, tc := range []struct {
		name    string
		current uint32
		o       platform.OpenDialogOptions
		want    uint32
	}{
		{"files", 0, platform.OpenDialogOptions{OpenFiles: true}, fosForceFileSystem | fosPathMustExist | fosFileMustExist},
		{"files, several, hidden", fosNoChangeDir, platform.OpenDialogOptions{OpenFiles: true, Multiple: true, ShowHiddenFiles: true},
			fosNoChangeDir | fosForceFileSystem | fosPathMustExist | fosFileMustExist | fosAllowMultiselect | fosForceShowHidden},
		{"folders", 0, platform.OpenDialogOptions{OpenDirectories: true}, fosPickFolders | fosPathMustExist},
		{"folders, forced by default", fosNoChangeDir | fosForceFileSystem, platform.OpenDialogOptions{OpenDirectories: true},
			fosNoChangeDir | fosPickFolders | fosPathMustExist},
		{"folders, several", 0, platform.OpenDialogOptions{OpenDirectories: true, Multiple: true}, fosPickFolders | fosPathMustExist | fosAllowMultiselect},
	} {
		if got := openDialogOptions(tc.current, &tc.o); got != tc.want {
			t.Errorf("%s: options %#x, want %#x", tc.name, got, tc.want)
		}
	}
}

// TestFileSystemPaths checks that items without a path, such as This PC
// in a folder picker, are left out, and that a choice of only those
// counts as canceled.
func TestFileSystemPaths(t *testing.T) {
	for _, tc := range []struct {
		in, want []string
	}{
		{nil, nil},
		{[]string{""}, nil},
		{[]string{"", ""}, nil},
		{[]string{`C:\a`}, []string{`C:\a`}},
		{[]string{`C:\a`, "", `\\wsl.localhost\Ubuntu\home\b`}, []string{`C:\a`, `\\wsl.localhost\Ubuntu\home\b`}},
	} {
		got := fileSystemPaths(tc.in)
		if !slices.Equal(got, tc.want) || (tc.want == nil) != (got == nil) {
			t.Errorf("fileSystemPaths(%q) = %#v, want %#v", tc.in, got, tc.want)
		}
	}
}

// TestRefused checks that a folder picker refuses a choice with an item
// that is not a folder of the file system, as This PC, and takes the
// others.
func TestRefused(t *testing.T) {
	for _, tc := range []struct {
		paths []string
		want  bool
	}{
		{nil, false},
		{[]string{`C:\a`}, false},
		{[]string{`C:\a`, `\\wsl.localhost\Ubuntu\home\b`}, false},
		{[]string{""}, true},
		{[]string{`C:\a`, ""}, true},
	} {
		if got := refused(tc.paths); got != tc.want {
			t.Errorf("refused(%q) = %v, want %v", tc.paths, got, tc.want)
		}
	}
}

// TestFolderCheck checks the events of a folder picker as the dialog
// sees them: it takes the check as IFileDialogEvents, OnFileOk accepts
// when there are no results to refuse, and the check is gone once the
// dialog let it go.
func TestFolderCheck(t *testing.T) {
	comInit(t)
	dlg := createFileDialog(&clsidFileOpenDialog, &iidIFileOpenDialog)
	if dlg == 0 {
		t.Fatal("no IFileOpenDialog")
	}
	before := len(folderChecks)
	unadvise := dialogs{}.checkFolders(dlg)
	if len(folderChecks) != before+1 {
		t.Fatalf("%d checks after Advise, want %d", len(folderChecks), before+1)
	}
	var p uintptr
	for k, c := range folderChecks {
		if c.dlg == dlg {
			p = k
		}
	}
	if p == 0 || folderChecks[p].refs < 1 {
		t.Fatal("the dialog holds no reference to its check")
	}
	if q := queryInterface(p, &iidIFileDialogEvents); q != p {
		t.Errorf("QueryInterface(IFileDialogEvents) = %#x, want %#x", q, p)
	} else {
		release(q)
	}
	if q := queryInterface(p, &iidIMarshal); q != 0 {
		t.Errorf("QueryInterface(IMarshal) = %#x, want none", q)
		release(q)
	}
	// Outside OnFileOk of a shown dialog there are no results: accepted,
	// and fileSystemPaths makes a cancel of it.
	if hr := comCall(p, 3, dlg); hr != sOK {
		t.Errorf("OnFileOk = %#x, want S_OK", hr)
	}
	for i := 4; i <= 6; i++ {
		if hr := comCall(p, i, dlg, 0); hr != sOK {
			t.Errorf("method %d = %#x, want S_OK", i, hr)
		}
	}
	unadvise()
	release(dlg)
	if len(folderChecks) != before {
		t.Errorf("%d checks after Unadvise, want %d", len(folderChecks), before)
	}
}

// TestLibraryFolder checks that a library stands for the folder it saves
// to, and that other items without a path, as This PC, have none.
func TestLibraryFolder(t *testing.T) {
	comInit(t)
	parse := func(name string) uintptr {
		t.Helper()
		var item uintptr
		if r, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(u16(name))), 0, uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item))); failed(r) || item == 0 {
			t.Fatalf("%s: %#x", name, r)
		}
		return item
	}
	thisPC := parse("::{20D04FE0-3AEA-1069-A2D8-08002B30309D}")
	if p := itemPath(thisPC); p != "" {
		t.Errorf("This PC has the path %q", p)
	}
	if p := libraryFolder(thisPC); p != "" {
		t.Errorf("This PC is a library of %q", p)
	}
	release(thisPC)

	dir := t.TempDir()
	folder := parse(dir)
	defer release(folder)
	if p := libraryFolder(folder); p != "" {
		t.Errorf("a folder is a library of %q", p)
	}
	// A library of that folder, saved beside it.
	const (
		slAddFolder            = 5
		slSetDefaultSaveFolder = 10
		slSave                 = 18
		lsfMakeUniqueName      = 2
	)
	lib, err := coCreate(clsidShellLibrary, iidIShellLibrary)
	if err != nil {
		t.Fatal(err)
	}
	defer release(lib)
	if hr := comCall(lib, slAddFolder, folder); failed(hr) {
		t.Fatalf("AddFolder: %#x", hr)
	}
	if hr := comCall(lib, slSetDefaultSaveFolder, dsftDetect, folder); failed(hr) {
		t.Fatalf("SetDefaultSaveFolder: %#x", hr)
	}
	var saved uintptr
	if hr := comCall(lib, slSave, folder, uintptr(unsafe.Pointer(u16("Test"))), lsfMakeUniqueName, uintptr(unsafe.Pointer(&saved))); failed(hr) || saved == 0 {
		t.Fatalf("Save: %#x", hr)
	}
	defer release(saved)
	// The folder's own path, which is long where TEMP is short (8.3).
	if got, want := libraryFolder(saved), itemPath(folder); want == "" || !strings.EqualFold(got, want) {
		t.Errorf("the library saves to %q, want %q", got, want)
	}
}
