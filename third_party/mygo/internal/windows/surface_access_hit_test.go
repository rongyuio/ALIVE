//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestUIATreeAtWhatShows: a hit test finds the element showing at a
// point, not a row after it whose box covers the point where its scroll
// container cuts it (#4362).
func TestUIATreeAtWhatShows(t *testing.T) {
	tree := newTestTree(t, false)
	button := platform.RectF{X: 12, Y: 12, W: 80, H: 36}
	tree.update(&platform.AccessTree{Nodes: []platform.AccessNode{
		{ID: 1, Parent: -1, Role: platform.RoleButton, Label: "Press me", Bounds: button, Visible: button},
		{ID: 2, Parent: -1, Role: platform.RoleList, Bounds: platform.RectF{Y: 60, W: 480, H: 420}, Visible: platform.RectF{Y: 60, W: 480, H: 420}},
		// Scrolled up by 130 in rows of 90: half of row 1 shows.
		{ID: 3, Parent: 1, Role: platform.RoleText, Label: "Row 1", Bounds: platform.RectF{Y: 20, W: 480, H: 90}, Visible: platform.RectF{Y: 60, W: 480, H: 50}},
	}})
	for _, c := range []struct {
		x, y float64
		want uint64
	}{
		{52, 30, 1},  // the button, under the row's box
		{200, 80, 3}, // what shows of the row
		{200, 200, 2},
		{200, 30, 0}, // under the row's clipped box, nothing shows there
	} {
		var got uint64
		if e := tree.atDIP(c.x, c.y); e != nil {
			got = e.n.ID
		}
		if got != c.want {
			t.Errorf("atDIP(%v, %v) = %d, want %d", c.x, c.y, got, c.want)
		}
	}
}

// TestUIATreeAtHitOrder: a control earlier in tree order that paints above
// a later sibling (HitOrder) wins hit tests where both Visible boxes overlap (#4917).
func TestUIATreeAtHitOrder(t *testing.T) {
	tree := newTestTree(t, false)
	closeRect := platform.RectF{X: 320, Y: 12, W: 56, H: 36}
	rowRect := platform.RectF{X: 0, Y: 0, W: 390, H: 60}
	tree.update(&platform.AccessTree{
		Nodes: []platform.AccessNode{
			{ID: 1, Parent: -1, Role: platform.RoleButton, Label: "Close", Bounds: closeRect, Visible: closeRect},
			{ID: 2, Parent: -1, Role: platform.RoleText, Label: "Row 0", Bounds: rowRect, Visible: rowRect},
		},
		HitOrder: []int{1, 0},
	})
	if e := tree.atDIP(348, 30); e == nil || e.n.ID != 1 {
		t.Errorf("atDIP(348, 30) = %v, want ID 1 (Close)", e)
	}
	if e := tree.atDIP(40, 30); e == nil || e.n.ID != 2 {
		t.Errorf("atDIP(40, 30) = %v, want ID 2 (Row 0)", e)
	}
}
