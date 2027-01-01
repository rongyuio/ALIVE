//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"slices"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAccessListUpdates reads, as Orca does over AT-SPI, a list whose
// rows replace under a kept header, nested groups whose order flips,
// and a longer list whose tail replaces (which triggers GTK's replay
// fallback in accessTree.update): every update leaves AT-SPI with the
// exact elements in the exact order.
func TestAccessListUpdates(t *testing.T) {
	type groupItem struct {
		id    int
		name  string
		child string
	}
	var frames atomic.Int32
	rows := ui.NewSignalFunc([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, slices.Equal)
	groups := ui.NewSignalFunc([]groupItem{
		{id: 1, name: "Group A", child: "Child A1"},
		{id: 2, name: "Group B", child: "Child B1"},
	}, slices.Equal)
	rowLabel := func(id int) string { return "Row " + strconv.Itoa(id) }
	view := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12)).Draw(countFrames(&frames)).Children(func() {
			ui.Column().Role(ui.RoleGroup).Label("List").Children(func() {
				ui.Text("Header")
				ui.For(rows, func(id int) int { return id }, func(id int) {
					ui.Text(rowLabel(id))
				})
			})
			ui.Column().Role(ui.RoleGroup).Label("Groups").Children(func() {
				ui.For(groups, func(g groupItem) int { return g.id }, func(g groupItem) {
					ui.Column().Role(ui.RoleGroup).Label(g.name).Children(func() {
						ui.Text(g.child)
					})
				})
			})
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Access list updates", Width: 400, Height: 400, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	labels := func() []string {
		nodes, ok := accessibility(w)
		if !ok {
			return nil
		}
		out := make([]string, 0, len(nodes))
		for _, n := range nodes {
			if n.label != "" {
				out = append(out, n.label)
			}
		}
		return out
	}
	wantLabels := func(ids []int, gs []groupItem) []string {
		out := make([]string, 0, len(ids)+2*len(gs)+3)
		out = append(out, "List", "Header")
		for _, id := range ids {
			out = append(out, rowLabel(id))
		}
		out = append(out, "Groups")
		for _, g := range gs {
			out = append(out, g.name, g.child)
		}
		return out
	}

	initialGroups := []groupItem{
		{id: 1, name: "Group A", child: "Child A1"},
		{id: 2, name: "Group B", child: "Child B1"},
	}
	eventually(t, "initial list", func() bool {
		return slices.Equal(labels(), wantLabels([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, initialGroups))
	})

	// Replace rows under the kept header and flip the nested groups.
	replaced := []int{10, 11, 12, 13, 14, 15, 16, 17, 18, 19}
	flipped := []groupItem{initialGroups[1], initialGroups[0]}
	mygo.RunOnMain(func() {
		rows.Set(replaced)
		groups.Set(flipped)
	})
	eventually(t, "replaced rows and flipped groups", func() bool {
		return slices.Equal(labels(), wantLabels(replaced, flipped))
	})

	// Build a 120-row list, then replace its last half so the walk cost
	// exceeds the replay threshold and triggers the full-list replay path.
	long := make([]int, 120)
	for i := range long {
		long[i] = i
	}
	mygo.RunOnMain(func() { rows.Set(long) })
	eventually(t, "120 rows", func() bool {
		return slices.Equal(labels(), wantLabels(long, flipped))
	})
	tailReplaced := slices.Clone(long)
	for i := 60; i < 120; i++ {
		tailReplaced[i] = 1000 + i
	}
	mygo.RunOnMain(func() { rows.Set(tailReplaced) })
	eventually(t, "tail replaced", func() bool {
		return slices.Equal(labels(), wantLabels(tailReplaced, flipped))
	})
}
