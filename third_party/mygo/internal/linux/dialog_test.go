//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"path/filepath"
	"slices"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

func TestFileDialogParent(t *testing.T) {
	toplevel := &window{win: 10, opts: &platform.WindowOptions{}}
	closedToplevel := &window{win: 11, closed: true, opts: &platform.WindowOptions{}}
	x11Panel := &window{win: 12, opts: &platform.WindowOptions{Panel: true}}
	layerPanel := &window{win: 20, layer: true, opts: &platform.WindowOptions{Panel: true}}
	layerOverlay := &window{win: 21, layer: true, overlay: true, opts: &platform.WindowOptions{AlwaysOnTop: true, SkipTaskbar: true, Frameless: true}}
	layerWithParent := &window{win: 22, layer: true, opts: &platform.WindowOptions{Panel: true, Parent: toplevel}}
	layerWithClosedParent := &window{win: 23, layer: true, opts: &platform.WindowOptions{Panel: true, Parent: closedToplevel}}
	closedLayerWithParent := &window{win: 24, layer: true, closed: true, opts: &platform.WindowOptions{Panel: true, Parent: toplevel}}
	popoverOfToplevel := &window{win: 30, popover: true, opts: &platform.WindowOptions{Parent: toplevel}}
	popoverOfLayer := &window{win: 31, popover: true, opts: &platform.WindowOptions{Parent: layerPanel}}
	popoverOfLayerWithParent := &window{win: 32, popover: true, opts: &platform.WindowOptions{Parent: layerWithParent}}

	cycleA := &window{win: 40, layer: true, opts: &platform.WindowOptions{}}
	cycleB := &window{win: 41, layer: true, opts: &platform.WindowOptions{Parent: cycleA}}
	cycleA.opts.Parent = cycleB

	cases := []struct {
		name     string
		parent   platform.Window
		wantFile ptr
		wantMsg  ptr
	}{
		{"nil", nil, 0, 0},
		{"ordinary toplevel", toplevel, 10, 10},
		{"closed toplevel", closedToplevel, 0, 0},
		{"non-layer panel", x11Panel, 12, 12},
		{"standalone layer panel", layerPanel, 0, 20},
		{"layer overlay", layerOverlay, 0, 21},
		{"layer panel with ordinary parent", layerWithParent, 10, 22},
		{"layer panel with closed parent", layerWithClosedParent, 0, 23},
		{"closed layer panel with parent", closedLayerWithParent, 0, 0},
		{"popover of ordinary toplevel", popoverOfToplevel, 10, 0},
		{"popover of standalone layer panel", popoverOfLayer, 0, 0},
		{"popover of layer panel with ordinary parent", popoverOfLayerWithParent, 10, 0},
		{"parent cycle", cycleA, 0, 40},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fileDialogParent(tc.parent); got != tc.wantFile {
				t.Errorf("fileDialogParent = %d, want %d", got, tc.wantFile)
			}
			if got := parentWindow(tc.parent); got != tc.wantMsg {
				t.Errorf("parentWindow = %d, want %d", got, tc.wantMsg)
			}
		})
	}
}

func TestShowFileDialogsParent(t *testing.T) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	loadDialogs()

	origNew := gtkFileDialogNew
	origTitle := gtkFileDialogSetTitle
	origOpen := gtkFileDialogOpen
	origOpenFin := gtkFileDialogOpenFinish
	origOpenMulti := gtkFileDialogOpenMultiple
	origOpenMultiFin := gtkFileDialogOpenMultipleFinish
	origFolder := gtkFileDialogSelectFolder
	origFolderFin := gtkFileDialogSelectFolderFinish
	origFolders := gtkFileDialogSelectFolders
	origFoldersFin := gtkFileDialogSelectFoldersFin
	origSave := gtkFileDialogSave
	origSaveFin := gtkFileDialogSaveFinish
	origCancelNew := gCancellableNew
	origUnref := gObjectUnref
	t.Cleanup(func() {
		gtkFileDialogNew = origNew
		gtkFileDialogSetTitle = origTitle
		gtkFileDialogOpen = origOpen
		gtkFileDialogOpenFinish = origOpenFin
		gtkFileDialogOpenMultiple = origOpenMulti
		gtkFileDialogOpenMultipleFinish = origOpenMultiFin
		gtkFileDialogSelectFolder = origFolder
		gtkFileDialogSelectFolderFinish = origFolderFin
		gtkFileDialogSelectFolders = origFolders
		gtkFileDialogSelectFoldersFin = origFoldersFin
		gtkFileDialogSave = origSave
		gtkFileDialogSaveFinish = origSaveFin
		gCancellableNew = origCancelNew
		gObjectUnref = origUnref
	})

	var gotParent ptr
	complete := func(d, parent, _, _, data ptr) {
		gotParent = parent
		pending.take(data)(d, 0)
	}
	gtkFileDialogNew = func() ptr { return 100 }
	gtkFileDialogSetTitle = func(ptr, *byte) {}
	gtkFileDialogOpen = complete
	gtkFileDialogOpenFinish = func(ptr, ptr, *ptr) ptr { return 0 }
	gtkFileDialogOpenMultiple = complete
	gtkFileDialogOpenMultipleFinish = func(ptr, ptr, *ptr) ptr { return 0 }
	gtkFileDialogSelectFolder = complete
	gtkFileDialogSelectFolderFinish = func(ptr, ptr, *ptr) ptr { return 0 }
	gtkFileDialogSelectFolders = complete
	gtkFileDialogSelectFoldersFin = func(ptr, ptr, *ptr) ptr { return 0 }
	gtkFileDialogSave = complete
	gtkFileDialogSaveFinish = func(ptr, ptr, *ptr) ptr { return 0 }
	gCancellableNew = func() ptr { return 200 }
	gObjectUnref = func(ptr) {}

	d := dialogs{b: New()}
	toplevel := &window{win: 10, opts: &platform.WindowOptions{}}
	layerPanel := &window{win: 20, layer: true, opts: &platform.WindowOptions{Panel: true}}
	layerWithParent := &window{win: 22, layer: true, opts: &platform.WindowOptions{Panel: true, Parent: toplevel}}

	parents := []struct {
		name   string
		parent platform.Window
		want   ptr
	}{
		{"layer panel", layerPanel, 0},
		{"layer panel with toplevel parent", layerWithParent, 10},
		{"ordinary toplevel", toplevel, 10},
		{"nil", nil, 0},
	}

	for _, tc := range parents {
		for _, openOpts := range []struct {
			name string
			opts platform.OpenDialogOptions
		}{
			{"open", platform.OpenDialogOptions{OpenFiles: true}},
			{"open multiple", platform.OpenDialogOptions{OpenFiles: true, Multiple: true}},
			{"select folder", platform.OpenDialogOptions{OpenDirectories: true}},
			{"select folders", platform.OpenDialogOptions{OpenDirectories: true, Multiple: true}},
		} {
			gotParent = 999
			called := false
			d.ShowOpenDialog(tc.parent, &openOpts.opts, func(paths []string, err error) {
				called = true
				if err != nil {
					t.Errorf("%s/%s: unexpected err %v", tc.name, openOpts.name, err)
				}
			})
			if !called {
				t.Fatalf("%s/%s: callback not invoked", tc.name, openOpts.name)
			}
			if gotParent != tc.want {
				t.Errorf("%s/%s: parent = %d, want %d", tc.name, openOpts.name, gotParent, tc.want)
			}
		}

		gotParent = 999
		called := false
		d.ShowSaveDialog(tc.parent, &platform.SaveDialogOptions{}, func(path string, err error) {
			called = true
			if err != nil {
				t.Errorf("%s/save: unexpected err %v", tc.name, err)
			}
		})
		if !called {
			t.Fatalf("%s/save: callback not invoked", tc.name)
		}
		if gotParent != tc.want {
			t.Errorf("%s/save: parent = %d, want %d", tc.name, gotParent, tc.want)
		}
	}
}

// TestFileChooserNativeFallback tests the GtkFileChooserNative path that GTK
// before 4.10 takes, without GTK: the library calls are faked.
func TestFileChooserNativeFallback(t *testing.T) {
	origNew := gtkFileChooserNativeNew
	origSetModal := gtkNativeDialogSetModal
	origShow := gtkNativeDialogShow
	origHide := gtkNativeDialogHide
	origDestroy := gtkNativeDialogDestroy
	origSetMultiple := gtkFileChooserSetMultiple
	origSetFolder := gtkFileChooserSetCurrentFolder
	origSetName := gtkFileChooserSetCurrentName
	origAddFilter := gtkFileChooserAddFilter
	origGetFile := gtkFileChooserGetFile
	origGetFiles := gtkFileChooserGetFiles
	origFilterNew := gtkFileFilterNew
	origFilterName := gtkFileFilterSetName
	origFilterPattern := gtkFileFilterAddPattern
	origFilterMime := gtkFileFilterAddMimeType
	origFileNew := gFileNewForPath
	origFileGetPath := gFileGetPath
	origFree := gFree
	origUnref := gObjectUnref
	origConnect := gSignalConnectData
	origIteration := gMainContextIteration
	origNItems := gListModelGetNItems
	origItem := gListModelGetItem
	t.Cleanup(func() {
		gtkFileChooserNativeNew = origNew
		gtkNativeDialogSetModal = origSetModal
		gtkNativeDialogShow = origShow
		gtkNativeDialogHide = origHide
		gtkNativeDialogDestroy = origDestroy
		gtkFileChooserSetMultiple = origSetMultiple
		gtkFileChooserSetCurrentFolder = origSetFolder
		gtkFileChooserSetCurrentName = origSetName
		gtkFileChooserAddFilter = origAddFilter
		gtkFileChooserGetFile = origGetFile
		gtkFileChooserGetFiles = origGetFiles
		gtkFileFilterNew = origFilterNew
		gtkFileFilterSetName = origFilterName
		gtkFileFilterAddPattern = origFilterPattern
		gtkFileFilterAddMimeType = origFilterMime
		gFileNewForPath = origFileNew
		gFileGetPath = origFileGetPath
		gFree = origFree
		gObjectUnref = origUnref
		gSignalConnectData = origConnect
		gMainContextIteration = origIteration
		gListModelGetNItems = origNItems
		gListModelGetItem = origItem
	})

	cstr := func(p *byte) string {
		if p == nil {
			return ""
		}
		return goStr(ptr(unsafe.Pointer(p)))
	}
	var (
		title, accept, cancel           string
		gotParent                       ptr
		action                          int32
		modal, multiple                 bool
		currentFolder                   ptr
		currentName                     string
		filterNames, filterPatterns     []string
		filterMimes                     []string
		filtersAdded                    int
		shown, hidden, destroyed, unref int
		gotFile                         int
		sigKey                          ptr
		response                        int32
		quit                            bool
		chosenPath                      string
		multiPaths                      []string
		files                               = map[ptr]string{}
		nextFile                        ptr = 1000
		keep                            []*byte
	)
	newFile := func(path string) ptr {
		nextFile++
		files[nextFile] = path
		return nextFile
	}
	d := dialogs{b: New()}
	reset := func() {
		title, accept, cancel = "", "", ""
		gotParent, action = 0, 0
		modal, multiple = false, false
		currentFolder, currentName = 0, ""
		filterNames, filterPatterns, filterMimes = nil, nil, nil
		filtersAdded = 0
		shown, hidden, destroyed, unref = 0, 0, 0, 0
		gotFile, sigKey = 0, 0
		response, quit = -3, false
		chosenPath, multiPaths = "", nil
		files, nextFile = map[ptr]string{}, 1000
		keep = nil
	}
	gtkFileChooserNativeNew = func(t *byte, p ptr, a int32, acc, can *byte) ptr {
		title, gotParent, action, accept, cancel = cstr(t), p, a, cstr(acc), cstr(can)
		return 900
	}
	gtkNativeDialogSetModal = func(d ptr, v bool) { modal = v }
	gtkNativeDialogShow = func(d ptr) {
		shown++
		if quit {
			return
		}
		if fn := handlers.get(sigKey); fn != nil {
			fn(d, ptr(uint32(response)))
		}
	}
	gtkNativeDialogHide = func(ptr) { hidden++ }
	gtkNativeDialogDestroy = func(ptr) { destroyed++ }
	gtkFileChooserSetMultiple = func(fc ptr, v bool) { multiple = v }
	gtkFileChooserSetCurrentFolder = func(fc, file ptr, gerr *ptr) bool {
		currentFolder = file
		return true
	}
	gtkFileChooserSetCurrentName = func(fc ptr, name *byte) { currentName = cstr(name) }
	gtkFileChooserAddFilter = func(fc, filter ptr) { filtersAdded++ }
	gtkFileChooserGetFile = func(fc ptr) ptr {
		gotFile++
		if chosenPath == "" {
			return 0
		}
		return newFile(chosenPath)
	}
	gtkFileChooserGetFiles = func(fc ptr) ptr {
		gotFile++
		return 777
	}
	gtkFileFilterNew = func() ptr { return 800 }
	gtkFileFilterSetName = func(f ptr, name *byte) { filterNames = append(filterNames, cstr(name)) }
	gtkFileFilterAddPattern = func(f ptr, pattern *byte) { filterPatterns = append(filterPatterns, cstr(pattern)) }
	gtkFileFilterAddMimeType = func(f ptr, mime *byte) { filterMimes = append(filterMimes, cstr(mime)) }
	gFileNewForPath = func(path *byte) ptr { return newFile(cstr(path)) }
	gFileGetPath = func(f ptr) ptr {
		if p, ok := files[f]; ok {
			b := cs(p)
			keep = append(keep, b)
			return ptr(unsafe.Pointer(b))
		}
		return 0
	}
	gFree = func(ptr) {}
	gObjectUnref = func(ptr) { unref++ }
	gSignalConnectData = func(instance ptr, signal *byte, handler, data, destroy ptr, flags int32) uint64 {
		sigKey = data
		return 1
	}
	gListModelGetNItems = func(m ptr) uint32 { return uint32(len(multiPaths)) }
	gListModelGetItem = func(m ptr, i uint32) ptr { return newFile(multiPaths[i]) }
	gMainContextIteration = func(ctx ptr, mayBlock bool) bool {
		if n := len(d.b.modals); n > 0 {
			d.b.modals[n-1].dismiss()
		}
		return false
	}

	toplevel := &window{win: 10, opts: &platform.WindowOptions{}}
	layerPanel := &window{win: 20, layer: true, opts: &platform.WindowOptions{Panel: true}}
	for _, tc := range []struct {
		name         string
		parent       platform.Window
		opts         platform.OpenDialogOptions
		response     int32
		chosen       string
		multi        []string
		wantAction   int32
		wantMultiple bool
		wantParent   ptr
		want         []string
	}{
		{"open single", toplevel, platform.OpenDialogOptions{OpenFiles: true, Title: "Open it", ButtonLabel: "Pick"}, -3, "/tmp/a.txt", nil, 0, false, 10, []string{"/tmp/a.txt"}},
		{"open multiple", toplevel, platform.OpenDialogOptions{OpenFiles: true, Multiple: true}, -3, "", []string{"/a", "/b"}, 0, true, 10, []string{"/a", "/b"}},
		{"select folder", toplevel, platform.OpenDialogOptions{OpenDirectories: true}, -3, "/tmp/dir", nil, 2, false, 10, []string{"/tmp/dir"}},
		{"select folders", toplevel, platform.OpenDialogOptions{OpenDirectories: true, Multiple: true}, -3, "", []string{"/x", "/y"}, 2, true, 10, []string{"/x", "/y"}},
		{"layer panel parent", layerPanel, platform.OpenDialogOptions{OpenFiles: true}, -3, "/tmp/l", nil, 0, false, 0, []string{"/tmp/l"}},
		{"cancel", toplevel, platform.OpenDialogOptions{OpenFiles: true}, -6, "/tmp/nope", nil, 0, false, 10, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reset()
			response, chosenPath, multiPaths = tc.response, tc.chosen, tc.multi
			dialogTitle := "Open"
			if tc.opts.Title != "" {
				dialogTitle = tc.opts.Title
			}
			var got []string
			called := false
			d.showOpenDialogChooser(tc.parent, dialogTitle, &tc.opts, func(paths []string, err error) {
				called = true
				if err != nil {
					t.Errorf("unexpected err %v", err)
				}
				got = paths
			})
			if !called {
				t.Fatal("callback not invoked")
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("paths = %q, want %q", got, tc.want)
			}
			if action != tc.wantAction || multiple != tc.wantMultiple || gotParent != tc.wantParent {
				t.Errorf("action = %d, multiple = %v, parent = %d; want %d, %v, %d", action, multiple, gotParent, tc.wantAction, tc.wantMultiple, tc.wantParent)
			}
			if !modal || shown != 1 || destroyed != 1 || hidden != 0 || unref == 0 {
				t.Errorf("modal = %v, shown = %d, destroyed = %d, hidden = %d, unrefs = %d", modal, shown, destroyed, hidden, unref)
			}
			if handlers.get(sigKey) != nil {
				t.Error("response handler not dropped")
			}
			if tc.opts.Title != "" && title != tc.opts.Title {
				t.Errorf("title = %q, want %q", title, tc.opts.Title)
			}
			if tc.opts.ButtonLabel != "" && accept != tc.opts.ButtonLabel {
				t.Errorf("accept = %q, want %q", accept, tc.opts.ButtonLabel)
			}
			if cancel != "" {
				t.Errorf("cancel = %q, want none", cancel)
			}
			if tc.response != -3 && gotFile != 0 {
				t.Errorf("gotFile called %d times after a non-accept response", gotFile)
			}
		})
	}

	t.Run("save", func(t *testing.T) {
		reset()
		dir := t.TempDir()
		defaultPath := filepath.Join(dir, "out.txt")
		chosenPath = defaultPath
		var got string
		called := false
		d.showSaveDialogChooser(toplevel, "Save As", &platform.SaveDialogOptions{
			DefaultPath: defaultPath,
			ButtonLabel: "Save it",
			Filters: []platform.FileFilter{{
				Name:       "Text",
				Extensions: []string{".txt", "md"},
				MIMETypes:  []string{"text/plain"},
			}},
		}, func(path string, err error) {
			called = true
			if err != nil {
				t.Errorf("unexpected err %v", err)
			}
			got = path
		})
		if !called {
			t.Fatal("callback not invoked")
		}
		if got != defaultPath {
			t.Errorf("path = %q, want %q", got, defaultPath)
		}
		if action != 1 || multiple || title != "Save As" || accept != "Save it" || currentName != "out.txt" {
			t.Errorf("action = %d, multiple = %v, title = %q, accept = %q, name = %q", action, multiple, title, accept, currentName)
		}
		if files[currentFolder] != dir {
			t.Errorf("current folder = %q, want %q", files[currentFolder], dir)
		}
		if filtersAdded != 1 || !slices.Equal(filterNames, []string{"Text"}) || !slices.Equal(filterPatterns, []string{"*.txt", "*.TXT", "*.md", "*.MD"}) || !slices.Equal(filterMimes, []string{"text/plain"}) {
			t.Errorf("filters: added %d, names %q, patterns %q, mimes %q", filtersAdded, filterNames, filterPatterns, filterMimes)
		}
		if !modal || shown != 1 || destroyed != 1 || hidden != 0 {
			t.Errorf("modal = %v, shown = %d, destroyed = %d, hidden = %d", modal, shown, destroyed, hidden)
		}
	})

	t.Run("quit", func(t *testing.T) {
		reset()
		quit = true
		var got []string
		called := false
		d.showOpenDialogChooser(toplevel, "Open", &platform.OpenDialogOptions{OpenFiles: true}, func(paths []string, err error) {
			called = true
			got = paths
		})
		if !called {
			t.Fatal("callback not invoked")
		}
		if len(got) != 0 || shown != 1 || hidden != 1 || destroyed != 1 || gotFile != 0 {
			t.Errorf("paths = %q, shown = %d, hidden = %d, destroyed = %d, gotFile = %d", got, shown, hidden, destroyed, gotFile)
		}
	})
}

func TestPrintExportableParent(t *testing.T) {
	origNew := webkitPrintOperationNew
	origRun := webkitPrintOperationRunDialog
	origUnref := gObjectUnref
	t.Cleanup(func() {
		webkitPrintOperationNew = origNew
		webkitPrintOperationRunDialog = origRun
		gObjectUnref = origUnref
	})

	var gotParent ptr
	webkitPrintOperationNew = func(ptr) ptr { return 300 }
	webkitPrintOperationRunDialog = func(_, parent ptr) int32 {
		gotParent = parent
		return 0
	}
	gObjectUnref = func(ptr) {}

	toplevel := &window{win: 10, web: 1, opts: &platform.WindowOptions{}}
	layerPanel := &window{win: 20, web: 2, layer: true, opts: &platform.WindowOptions{Panel: true}}
	layerWithParent := &window{win: 22, web: 3, layer: true, opts: &platform.WindowOptions{Panel: true, Parent: toplevel}}
	popoverOfLayer := &window{win: 31, web: 4, popover: true, opts: &platform.WindowOptions{Parent: layerPanel}}

	for _, tc := range []struct {
		name string
		w    *window
		want ptr
	}{
		{"ordinary toplevel", toplevel, 10},
		{"standalone layer panel", layerPanel, 0},
		{"layer panel with ordinary parent", layerWithParent, 10},
		{"popover of standalone layer panel", popoverOfLayer, 0},
	} {
		gotParent = 999
		tc.w.Print()
		if gotParent != tc.want {
			t.Errorf("%s: Print parent = %d, want %d", tc.name, gotParent, tc.want)
		}
	}
}
