package ui

import "github.com/egoist/mygo/ui"

// openFlag 是一枚「浮层开着吗」的纯信号。
//
// 1.0 的视图只建一次，PopoverBase 只吃 *ui.Signal[bool]：开关必须是信号
// 才推得动面板。不建视图的读者（切平台、进全屏、失焦收尾、Esc）也读同一
// 枚信号，不存在字段副本。
type openFlag struct {
	sig *ui.Signal[bool]
}

// Signal 在视图里拿到这张信号，第一次调用时建一枚 false。
func (f *openFlag) Signal() *ui.Signal[bool] {
	if f.sig == nil {
		f.sig = ui.NewSignal(false)
	}
	return f.sig
}

// Set 写开关。
func (f *openFlag) Set(open bool) {
	sig := f.Signal()
	if sig.Peek() != open {
		sig.Set(open)
	}
}

// Toggle 翻转开关，比如再点一次触发键就把浮层收回去。
func (f *openFlag) Toggle() { f.Set(!f.Value()) }

// Value 读当前值，不订阅。
func (f *openFlag) Value() bool { return f.Signal().Peek() }

// 全部浮层开关的门面。每个都是薄薄一层：信号在第一次被视图要求时才建。
// 门面自己存在 App 上，否则每次调用都会造一份新信号，面板跟的不是同一个开关。
func (a *App) categorySearchFlag() *openFlag { return a.flag(&a.flags.categorySearch) }
func (a *App) moreFlag() *openFlag           { return a.flag(&a.flags.more) }
func (a *App) paletteFlag() *openFlag        { return a.flag(&a.flags.palette) }
func (a *App) danmuFilterFlag() *openFlag    { return a.flag(&a.flags.danmuFilter) }
func (a *App) danmuSettingsFlag() *openFlag  { return a.flag(&a.flags.danmuSettings) }
func (a *App) qualityFlag() *openFlag        { return a.flag(&a.flags.quality) }
func (a *App) lineFlag() *openFlag           { return a.flag(&a.flags.line) }
func (a *App) shortcutsFlag() *openFlag      { return a.flag(&a.flags.shortcuts) }
func (a *App) searchFlag() *openFlag         { return a.flag(&a.flags.search) }
func (a *App) syncFlag() *openFlag           { return a.flag(&a.flags.sync) }

// flags 是上面那些门面的住所：一个开关一份，跨帧稳定。
type appFlags struct {
	categorySearch, more, palette, danmuFilter, danmuSettings, quality, line, shortcuts, search, sync *openFlag
}

func (a *App) flag(slot **openFlag) *openFlag {
	if *slot == nil {
		*slot = &openFlag{}
	}
	return *slot
}
