package ui

import "github.com/egoist/mygo/ui"

// ensureCategoryQuery 是分区搜索词的唯一状态：搜索逻辑、输入框与面板都读它。
func (a *App) ensureCategoryQuery() *ui.Signal[string] {
	if a.catQuerySig == nil {
		a.catQuerySig = ui.NewSignal("")
	}
	return a.catQuerySig
}

func (a *App) setCategoryQuery(q string) {
	sig := a.ensureCategoryQuery()
	if sig.Peek() == q {
		return
	}
	sig.Set(q)
	a.setCategoryHit(0)
}

// ensureSearchQuery 是顶栏搜索词的唯一状态：请求、判定、输入框和
// 「有词才给清空键」都读它。写口只有 setSearchQuery。
func (a *App) ensureSearchQuery() *ui.Signal[string] {
	if a.searchQuerySig == nil {
		a.searchQuerySig = ui.NewSignal("")
	}
	return a.searchQuerySig
}

func (a *App) setSearchQuery(q string) {
	a.ensureSearchQuery().Set(q)
}

// ensureSearchHit 是顶栏搜索结果高亮项的唯一状态（下标，-1 与越界都表示无高亮）。
func (a *App) ensureSearchHit() *ui.Signal[int] {
	if a.searchHitSig == nil {
		a.searchHitSig = ui.NewSignal(0)
	}
	return a.searchHitSig
}

func (a *App) getSearchHit() int { return a.ensureSearchHit().Get() }

func (a *App) setSearchHit(i int) { a.ensureSearchHit().Set(i) }
