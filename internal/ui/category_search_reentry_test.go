package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 分页是路由保留的：离开首页再回来，旧首页留作历史页，新首页另建一棵树。
// 两棵树共用同一枚搜索开关，旧页隐藏的 PopoverBase 不该在新页打开时把
// 开关写回 false。此前回家后点搜索框只有描边，框不展开、词也打不进去。
func TestCategorySearchReentersAfterPageSwitch(t *testing.T) {
	a := newApp()
	a.setGroups([]CategoryGroup{
		{Name: "热门", Categories: []string{"全部", "网游"}, CategoryIDs: []string{"1", "2"}},
		{Name: "手游", Categories: []string{"王者荣耀"}, CategoryIDs: []string{"3"}},
	})
	a.setGroupIndex(0)
	a.setCategoryIndex(0)
	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()
	tt.Frame()
	advance := func() {
		for range 4 {
			tt.Advance(100 * time.Millisecond)
		}
	}
	if err := tt.Click("搜索分区"); err != nil {
		t.Fatal(err)
	}
	advance()
	if !a.categorySearchFlag().Value() {
		t.Fatal("first click did not open the search")
	}
	for _, label := range [...]string{"关注", "斗鱼"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		advance()
	}
	if a.Router.Path() != routeHome {
		t.Fatalf("not back at home: %s", a.Router.Path())
	}
	if err := tt.Click("搜索分区"); err != nil {
		t.Fatal(err)
	}
	advance()
	if !a.categorySearchFlag().Value() {
		t.Fatal("search did not open after returning from another page")
	}
	if f, _ := tt.Find("分区搜索框"); f.W < catSearchWide-0.5 {
		t.Fatalf("search box width %v after return, want %v", f.W, catSearchWide)
	}
}
