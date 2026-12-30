// Package clean is a 1.0 app written as the docs say: nothing to report.
package clean

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Todo struct {
	ID    int
	Title string
	Done  *ui.Signal[bool]
}

type EditableRow struct {
	ID   int
	Name *ui.Signal[string]
	Done *ui.Signal[bool]
}

func newEditableRow(id int, name string, done bool) *EditableRow {
	return &EditableRow{ID: id, Name: ui.NewSignal(name), Done: ui.NewSignal(done)}
}

func takeEditableRows(rows *ui.Signal[[]*EditableRow], fresh []struct {
	ID   int
	Name string
	Done bool
}) {
	old := rows.Peek()
	byID := make(map[int]*EditableRow, len(old))
	for _, r := range old {
		byID[r.ID] = r
	}
	out := make([]*EditableRow, len(fresh))
	for i, d := range fresh {
		if r, ok := byID[d.ID]; ok {
			r.Name.Set(d.Name)
			r.Done.Set(d.Done)
			out[i] = r
		} else {
			out[i] = newEditableRow(d.ID, d.Name, d.Done)
		}
	}
	if !slices.Equal(old, out) {
		rows.Set(out)
	}
}

type app struct {
	todos  *ui.Signal[[]*Todo]
	filter *ui.Signal[string]
	pages  map[string]func()
}

var (
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(8))
	muted = s.TextColor(s.Palette.TextMuted)
)

func (a *app) shown() []*Todo {
	var out []*Todo
	for _, t := range a.todos.Get() {
		if strings.Contains(t.Title, a.filter.Get()) {
			out = append(out, t)
		}
	}
	return out
}

func (a *app) view() {
	c := ui.Current()
	draft := ui.NewSignal("")
	shown := ui.NewMemoFunc(a.shown, slices.Equal)
	left := ui.NewMemo(func() int {
		n := 0
		for _, t := range a.todos.Get() {
			if !t.Done.Get() {
				n++
			}
		}
		return n
	})
	add := func() {
		if text := draft.Peek(); text != "" {
			a.todos.Update(func(ts []*Todo) []*Todo {
				return append(ts, &Todo{ID: len(ts), Title: text, Done: ui.NewSignal(false)})
			})
			draft.Set("")
		}
	}
	copied := ui.NewSignal(false)
	ui.Column().Style(page).Children(func() {
		ui.TextInput(draft).Placeholder("New to-do").OnSubmit(add)
		ui.For(shown, func(t *Todo) int { return t.ID }, func(t *Todo) {
			ui.Checkbox(t.Done, t.Title)
		})
		ui.Show(func() bool { return len(shown.Get()) == 0 }, func() {
			ui.Text("Nothing to do").Style(muted)
		})
		ui.Textf("%d left", left)
		ui.Text(func() string { return fmt.Sprintf("%d shown", len(shown.Get())) })
		ui.Button(func() string {
			if copied.Get() {
				return "Copied"
			}
			return "Copy"
		}).OnClick(func() {
			copied.Set(true)
			c.After(2*time.Second, func() { copied.Set(false) })
		})
		ui.Button("Load").OnClick(func() {
			go func() {
				time.Sleep(0)
				c.Post(func() { a.filter.Set("") })
			}()
		})
		for name, view := range a.pages {
			ui.Column().Key(name).Children(view)
		}
		ui.Dynamic(func() {
			switch a.filter.Get() {
			case "":
				ui.Text("All")
			default:
				ui.Text("Filtered")
			}
		})
		rows := ui.NewSignalFunc([]*EditableRow{
			newEditableRow(1, "Alpha", false),
			newEditableRow(2, "Beta", true),
		}, nil)
		cols := []ui.TableColumn{{Title: "Name"}, {Title: "Done", Width: 90}}
		ui.Table(rows, func(r *EditableRow) int { return r.ID }, cols, func(r *EditableRow, col int) {
			switch col {
			case 0:
				ui.TextInput(r.Name).Label(fmt.Sprintf("Name %d", r.ID))
			case 1:
				ui.Checkbox(r.Done, fmt.Sprintf("Done %d", r.ID))
			}
		})
		ui.Button("Sync").OnClick(func() {
			takeEditableRows(rows, []struct {
				ID   int
				Name string
				Done bool
			}{{ID: 1, Name: "Updated", Done: true}})
		})
	})
}

func main() {
	a := &app{todos: ui.NewSignalFunc([]*Todo(nil), nil), filter: ui.NewSignal("")}
	ui.View(a.view)
}
