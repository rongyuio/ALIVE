package ui

import (
	"fmt"
	"slices"
	"testing"
)

type editableRow struct {
	ID   int
	Name *Signal[string]
	Done *Signal[bool]
}

func newEditableRow(id int, name string, done bool) *editableRow {
	return &editableRow{ID: id, Name: NewSignal(name), Done: NewSignal(done)}
}

type editableData struct {
	ID   int
	Name string
	Done bool
}

func setEditableRows(rows *Signal[[]*editableRow], fresh []editableData) {
	old := rows.Peek()
	byID := make(map[int]*editableRow, len(old))
	for _, r := range old {
		byID[r.ID] = r
	}
	out := make([]*editableRow, len(fresh))
	for i, d := range fresh {
		if r, ok := byID[d.ID]; ok {
			r.Name.Set(d.Name)
			r.Done.Set(d.Done)
			out[i] = r
			continue
		}
		out[i] = newEditableRow(d.ID, d.Name, d.Done)
	}
	if !slices.Equal(old, out) {
		rows.Set(out)
	}
}

func editableCols() []TableColumn {
	return []TableColumn{{Title: "Name"}, {Title: "Done", Width: 120}}
}

func editableCell(r *editableRow, col int) {
	switch col {
	case 0:
		TextInput(r.Name).Label(fmt.Sprintf("Name %d", r.ID))
	case 1:
		Checkbox(r.Done, fmt.Sprintf("Done %d", r.ID))
	}
}

func editableName(rows *Signal[[]*editableRow], id int) string {
	for _, r := range rows.Peek() {
		if r.ID == id {
			return r.Name.Peek()
		}
	}
	panic("no such row")
}

// TestEditableRowsTable exercises the documented editable-rows pattern
// (docs/ui/views.md) in a ui.Table, including initializing rows inside the
// view body, typing, append/reorder, external reconciliation preserving focus
// and caret, and fine-grained wakeups (unchanged rows do not wake).
func TestEditableRowsTable(t *testing.T) {
	var rows *Signal[[]*editableRow]
	row2Wakes := 0
	tt := NewTester(func() {
		rows = NewSignalFunc([]*editableRow{
			newEditableRow(1, "Alpha", false),
			newEditableRow(2, "Beta", false),
		}, nil)
		Effect(func() {
			_ = rows.Peek()[1].Name.Get()
			row2Wakes++
		})
		Table(rows, func(r *editableRow) int { return r.ID }, editableCols(), editableCell)
	}, 400, 300)
	defer tt.Close()

	if u, w := tt.Untracked(), tt.OwnedWrites(); len(u) > 0 || len(w) > 0 {
		t.Fatalf("mount reported: untracked %v, writes %v", u, w)
	}

	if err := tt.Focus("Name 2"); err != nil {
		t.Fatal(err)
	}
	made := tt.Stats().Made
	tt.Type("!")
	if got := editableName(rows, 2); got != "Beta!" {
		t.Fatalf("row 2 name %q", got)
	}
	if !tt.Focused("Name 2") {
		t.Error("typing moved the focus")
	}
	if tt.Stats().Made != made {
		t.Errorf("typing made %d nodes", tt.Stats().Made-made)
	}

	// Same keys and order, only row 1 changes: row 2 does not wake and no
	// nodes are remade.
	wakesBefore := row2Wakes
	madeBefore := tt.Stats().Made
	setEditableRows(rows, []editableData{
		{ID: 1, Name: "Alpha 1", Done: false},
		{ID: 2, Name: "Beta!", Done: false},
	})
	tt.Frame()
	if row2Wakes != wakesBefore {
		t.Errorf("unchanged row 2 woke %d times", row2Wakes-wakesBefore)
	}
	if tt.Stats().Made != madeBefore {
		t.Errorf("in-place value sync remade %d nodes", tt.Stats().Made-madeBefore)
	}

	// Grow beyond initial capacity and reverse order: surviving rows keep
	// focus and input state by key.
	more := make([]editableData, 0, 8)
	for _, r := range rows.Peek() {
		more = append(more, editableData{ID: r.ID, Name: r.Name.Peek(), Done: r.Done.Peek()})
	}
	more = append(more,
		editableData{ID: 3, Name: "Gamma", Done: false},
		editableData{ID: 4, Name: "Delta", Done: false},
		editableData{ID: 5, Name: "Epsilon", Done: true},
	)
	slices.Reverse(more)
	setEditableRows(rows, more)
	tt.Frame()
	if !tt.Focused("Name 2") {
		t.Error("reorder moved the focus")
	}
	if !tt.HasText("Beta!") || !tt.HasText("Epsilon") {
		t.Errorf("texts %v", tt.Texts())
	}
	tt.Type("?")
	if got := editableName(rows, 2); got != "Beta!?" {
		t.Fatalf("row 2 name %q after reorder", got)
	}

	// External model replacement keeps focus and caret on the row being edited.
	if err := tt.Focus("Name 1"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyEnd)
	tt.Type("!")
	setEditableRows(rows, []editableData{
		{ID: 1, Name: "Alpha 1! (edited)", Done: true},
		{ID: 2, Name: "Beta!?", Done: true},
		{ID: 5, Name: "Epsilon", Done: true},
	})
	tt.Frame()
	if !tt.Focused("Name 1") {
		t.Error("external update moved the focus")
	}
	tt.Type("*")
	if got := editableName(rows, 1); got != "Alpha 1!* (edited)" {
		t.Fatalf("row 1 name %q after external update + typing", got)
	}
	if !tt.Checked("Done 1") {
		t.Errorf("Done 1 not checked")
	}
	if u, w, s := tt.Untracked(), tt.OwnedWrites(), tt.StoreWrites(); len(u) > 0 || len(w) > 0 || len(s) > 0 {
		t.Errorf("external update reported: untracked %v, writes %v, store %v", u, w, s)
	}
}

// TestEditableRowsFor exercises the same pattern in a ui.For.
func TestEditableRowsFor(t *testing.T) {
	var rows *Signal[[]*editableRow]
	tt := NewTester(func() {
		rows = NewSignalFunc([]*editableRow{
			newEditableRow(1, "Alpha", false),
			newEditableRow(2, "Beta", false),
		}, nil)
		For(rows, func(r *editableRow) int { return r.ID }, func(r *editableRow) {
			Row().Children(func() {
				TextInput(r.Name).Label(fmt.Sprintf("Name %d", r.ID))
				Checkbox(r.Done, fmt.Sprintf("Done %d", r.ID))
			})
		})
	}, 400, 300)
	defer tt.Close()

	if err := tt.Click("Done 1"); err != nil {
		t.Fatal(err)
	}
	if !rows.Peek()[0].Done.Peek() {
		t.Fatal("clicking the check box left it unchecked")
	}
	if err := tt.Focus("Name 1"); err != nil {
		t.Fatal(err)
	}
	tt.Type("!")
	if editableName(rows, 1) != "Alpha!" {
		t.Fatalf("row 1 name %q", editableName(rows, 1))
	}

	setEditableRows(rows, []editableData{
		{ID: 2, Name: "Beta", Done: true},
		{ID: 1, Name: "Alpha! (renamed)", Done: true},
		{ID: 3, Name: "Gamma", Done: false},
	})
	tt.Frame()
	if !tt.Focused("Name 1") || !tt.HasText("Alpha! (renamed)") || !tt.HasText("Gamma") {
		t.Errorf("focused %v, texts %v", tt.Focused("Name 1"), tt.Texts())
	}
	tt.Type("?")
	if got := editableName(rows, 1); got != "Alpha!? (renamed)" {
		t.Fatalf("row 1 name %q after reconcile", got)
	}
	if u, w := tt.Untracked(), tt.OwnedWrites(); len(u) > 0 || len(w) > 0 {
		t.Errorf("reported: untracked %v, writes %v", u, w)
	}
}
