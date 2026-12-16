package ui

import "github.com/egoist/mygo/ui"

// openFlag 是一枚「浮层开着吗」的字段 ↔ 信号门面。
//
// 1.0 的视图只建一次，而 PopoverBase 只吃 *ui.Signal[bool]：开关必须是信号
// 才推得动面板。可这些开关另有大量不建视图的读者——切平台、进全屏、失焦
// 收尾、Esc 收面板——它们只想要一个当前值，不该被卷进响应式里。
//
// 所以两边都留：普通字段是不建视图路径的真相，信号是界面跟的那一份，
// 写口只有 Set / Toggle，一处写两个。字段直接赋值的写法在迁移时全部换成
// 这两个方法，否则界面会停在旧值上。
type openFlag struct {
	field *bool
	sig   *ui.Signal[bool]
}

// Signal 在视图里拿到这张信号，第一次调用时按普通字段初始化。
func (f *openFlag) Signal() *ui.Signal[bool] {
	if f.sig == nil {
		f.sig = ui.NewSignal(*f.field)
	}
	return f.sig
}

// Set 是开关的唯一写入口：字段给逻辑读，信号给界面跟。
func (f *openFlag) Set(open bool) {
	*f.field = open
	if f.sig != nil {
		f.sig.Set(open)
	}
}

// Toggle 翻转开关，比如再点一次触发键就把浮层收回去。
func (f *openFlag) Toggle() { f.Set(!*f.field) }

// Value 读当前值，不订阅。
func (f *openFlag) Value() bool { return *f.field }

// 全部浮层开关的门面。每个都是薄薄一层：拿到字段的地址，信号在第一次被
// 视图要求时才建。门面自己存在 App 上，否则每次调用都会造一份新信号，
// 面板跟的不是同一个开关。
func (a *App) categorySearchFlag() *openFlag {
	return a.flag(&a.CategorySearchOpen, &a.flags.categorySearch)
}
func (a *App) moreFlag() *openFlag        { return a.flag(&a.MoreOpen, &a.flags.more) }
func (a *App) paletteFlag() *openFlag     { return a.flag(&a.PaletteOpen, &a.flags.palette) }
func (a *App) danmuFilterFlag() *openFlag { return a.flag(&a.DanmuFilterOpen, &a.flags.danmuFilter) }
func (a *App) danmuSettingsFlag() *openFlag {
	return a.flag(&a.DanmuSettingsOpen, &a.flags.danmuSettings)
}
func (a *App) qualityFlag() *openFlag   { return a.flag(&a.QualityOpen, &a.flags.quality) }
func (a *App) lineFlag() *openFlag      { return a.flag(&a.LineOpen, &a.flags.line) }
func (a *App) shortcutsFlag() *openFlag { return a.flag(&a.ShortcutsOpen, &a.flags.shortcuts) }
func (a *App) searchFlag() *openFlag    { return a.flag(&a.SearchOpen, &a.flags.search) }
func (a *App) syncFlag() *openFlag      { return a.flag(&a.SyncOpen, &a.flags.sync) }

// flags 是上面那些门面的住所：一个开关一份，跨帧稳定。
type appFlags struct {
	categorySearch, more, palette, danmuFilter, danmuSettings, quality, line, shortcuts, search, sync *openFlag
}

func (a *App) flag(field *bool, slot **openFlag) *openFlag {
	if *slot == nil {
		*slot = &openFlag{field: field}
	}
	return *slot
}

// categoryQuery 是分区搜索词的门面：字段给搜索逻辑读，信号给输入框与
// 面板跟。写口只有 setCategoryQuery。
func (a *App) ensureCategoryQuery() *ui.Signal[string] {
	if a.catQuerySig == nil {
		a.catQuerySig = ui.NewSignal(a.CategoryQuery)
	}
	return a.catQuerySig
}

func (a *App) setCategoryQuery(q string) {
	a.CategoryQuery = q
	if a.catQuerySig != nil {
		a.catQuerySig.Set(q)
	}
}

// searchQuery 是顶栏搜索词的门面：字段给请求与判定读，信号给输入框和
// 「有词才给清空键」这一类界面跟随。写口只有 setSearchQuery。
func (a *App) ensureSearchQuery() *ui.Signal[string] {
	if a.searchQuerySig == nil {
		a.searchQuerySig = ui.NewSignal(a.SearchQuery)
	}
	return a.searchQuerySig
}

func (a *App) setSearchQuery(q string) {
	a.SearchQuery = q
	if a.searchQuerySig != nil {
		a.searchQuerySig.Set(q)
	}
}
