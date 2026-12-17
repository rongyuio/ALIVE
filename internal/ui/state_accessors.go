package ui

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// App 状态的读写门面。
//
// 每个驱动界面的状态都是 ui.Signal（或 ui.SignalFunc），一个事实一枚信号：
// 视图读 getter 订阅，事件/后台回包/Watch apply 走 setter 写。这里只放
// 跨域共用的存取器；域内的放在各自文件里（如 auth_panel.go 的 authOpen）。
// 不要在这里再引入「字段 + 每帧哈希换代」的中间层。

func (a *App) getPlatform() string { return a.ensurePlatformSig().Get() }

// ensurePlatformSig 是当前平台的唯一状态，默认斗鱼（与 newApp 一致）。
func (a *App) ensurePlatformSig() *ui.Signal[string] {
	if a.platformSig == nil {
		a.platformSig = ui.NewSignal("douyu")
	}
	return a.platformSig
}

// setPlatform 是当前平台的唯一写入口。
func (a *App) setPlatform(id string) {
	sig := a.ensurePlatformSig()
	if sig.Peek() != id {
		sig.Set(id)
	}
}

func (a *App) ensureStreamers() *ui.Signal[[]Streamer] {
	if a.streamersSig == nil {
		a.streamersSig = ui.NewSignalFunc([]Streamer(nil), slices.Equal)
	}
	return a.streamersSig
}

func (a *App) getStreamers() []Streamer { return a.ensureStreamers().Get() }

func (a *App) setStreamers(v []Streamer) {
	sig := a.ensureStreamers()
	if !slices.Equal(sig.Peek(), v) {
		sig.Set(v)
	}
}

func sameCategoryGroups(x, y []CategoryGroup) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i].ID != y[i].ID || x[i].Name != y[i].Name ||
			!slices.Equal(x[i].Categories, y[i].Categories) ||
			!slices.Equal(x[i].CategoryIDs, y[i].CategoryIDs) {
			return false
		}
	}
	return true
}

func (a *App) ensureGroups() *ui.Signal[[]CategoryGroup] {
	if a.groupsSig == nil {
		a.groupsSig = ui.NewSignalFunc([]CategoryGroup(nil), sameCategoryGroups)
	}
	return a.groupsSig
}

func (a *App) getGroups() []CategoryGroup { return a.ensureGroups().Get() }

func (a *App) setGroups(v []CategoryGroup) {
	sig := a.ensureGroups()
	if !sameCategoryGroups(sig.Peek(), v) {
		sig.Set(v)
	}
}

func (a *App) ensureRooms() *ui.Signal[[]Streamer] {
	if a.roomsSig == nil {
		a.roomsSig = ui.NewSignalFunc([]Streamer(nil), slices.Equal)
	}
	return a.roomsSig
}

func (a *App) getRooms() []Streamer { return a.ensureRooms().Get() }

func (a *App) setRooms(v []Streamer) {
	sig := a.ensureRooms()
	if !slices.Equal(sig.Peek(), v) {
		sig.Set(v)
	}
}

func (a *App) ensureListLoading() *ui.Signal[bool] {
	if a.listLoadingSig == nil {
		a.listLoadingSig = ui.NewSignal(false)
	}
	return a.listLoadingSig
}

func (a *App) getListLoading() bool { return a.ensureListLoading().Get() }

func (a *App) setListLoading(v bool) { setSignal(a.ensureListLoading(), v) }

func (a *App) ensureListLoadingMore() *ui.Signal[bool] {
	if a.listLoadingMoreSig == nil {
		a.listLoadingMoreSig = ui.NewSignal(false)
	}
	return a.listLoadingMoreSig
}

func (a *App) getListLoadingMore() bool { return a.ensureListLoadingMore().Get() }

func (a *App) setListLoadingMore(v bool) { setSignal(a.ensureListLoadingMore(), v) }

func (a *App) ensureListHasMore() *ui.Signal[bool] {
	if a.listHasMoreSig == nil {
		a.listHasMoreSig = ui.NewSignal(false)
	}
	return a.listHasMoreSig
}

func (a *App) getListHasMore() bool { return a.ensureListHasMore().Get() }

func (a *App) setListHasMore(v bool) { setSignal(a.ensureListHasMore(), v) }

func (a *App) getCategoryQuery() string {
	return a.ensureCategoryQuery().Get()
}

func (a *App) ensureRemote() *ui.Signal[[]Streamer] {
	if a.remoteSig == nil {
		a.remoteSig = ui.NewSignalFunc([]Streamer(nil), slices.Equal)
	}
	return a.remoteSig
}

func (a *App) getRemote() []Streamer { return a.ensureRemote().Get() }

func (a *App) ensureSubs() *ui.Signal[[]Subscription] {
	if a.subsSig == nil {
		a.subsSig = ui.NewSignalFunc([]Subscription(nil), slices.Equal)
	}
	return a.subsSig
}

func (a *App) getSubs() []Subscription { return a.ensureSubs().Get() }

func (a *App) setSubs(v []Subscription) {
	sig := a.ensureSubs()
	if !slices.Equal(sig.Peek(), v) {
		sig.Set(v)
	}
}

func (a *App) ensureSubRooms() *ui.Signal[[]Streamer] {
	if a.subRoomsSig == nil {
		a.subRoomsSig = ui.NewSignalFunc([]Streamer(nil), slices.Equal)
	}
	return a.subRoomsSig
}

func (a *App) getSubRooms() []Streamer { return a.ensureSubRooms().Get() }

func (a *App) setSubRooms(v []Streamer) {
	sig := a.ensureSubRooms()
	if !slices.Equal(sig.Peek(), v) {
		sig.Set(v)
	}
}

func (a *App) ensureSubLoading() *ui.Signal[bool] {
	if a.subLoadingSig == nil {
		a.subLoadingSig = ui.NewSignal(false)
	}
	return a.subLoadingSig
}

func (a *App) getSubLoading() bool { return a.ensureSubLoading().Get() }

func (a *App) setSubLoading(v bool) { setSignal(a.ensureSubLoading(), v) }

func (a *App) ensureSubLoadingMore() *ui.Signal[bool] {
	if a.subLoadingMoreSig == nil {
		a.subLoadingMoreSig = ui.NewSignal(false)
	}
	return a.subLoadingMoreSig
}

func (a *App) getSubLoadingMore() bool { return a.ensureSubLoadingMore().Get() }

func (a *App) setSubLoadingMore(v bool) { setSignal(a.ensureSubLoadingMore(), v) }

func (a *App) ensureSubHasMore() *ui.Signal[bool] {
	if a.subHasMoreSig == nil {
		a.subHasMoreSig = ui.NewSignal(false)
	}
	return a.subHasMoreSig
}

func (a *App) getSubHasMore() bool { return a.ensureSubHasMore().Get() }

func (a *App) setSubHasMore(v bool) { setSignal(a.ensureSubHasMore(), v) }

func (a *App) ensureSubErr() *ui.Signal[string] {
	if a.subErrSig == nil {
		a.subErrSig = ui.NewSignal("")
	}
	return a.subErrSig
}

func (a *App) getSubErr() string { return a.ensureSubErr().Get() }

func (a *App) setSubErr(v string) { setSignal(a.ensureSubErr(), v) }

func (a *App) getDefaultVolume() float32 { return a.ensureDefaultVolume().Get() }

func (a *App) ensureDefaultVolume() *ui.Signal[float32] {
	if a.defaultVolumeSig == nil {
		a.defaultVolumeSig = ui.NewSignal(float32(1))
	}
	return a.defaultVolumeSig
}

// setDefaultVolume 是默认音量的唯一写入口。
func (a *App) setDefaultVolume(v float32) {
	sig := a.ensureDefaultVolume()
	if sig.Peek() != v {
		sig.Set(v)
	}
}

func (a *App) getWinFull() bool { return a.pl().winFull.Get() }

// setWinFull 是应用内窗口全屏（弹满窗口、顶栏让位）的唯一写入口。
func (a *App) setWinFull(v bool) {
	if a.pl().winFull.Peek() != v {
		a.pl().winFull.Set(v)
	}
}

func (a *App) getDanmuOn() bool { return a.pl().danmuOn.Get() }

func (a *App) ensureDanmuColor() *ui.Signal[s.Color] {
	if a.danmuColorSig == nil {
		a.danmuColorSig = ui.NewSignal(theme.White)
	}
	return a.danmuColorSig
}

func (a *App) ensureDanmuStroke() *ui.Signal[s.Color] {
	if a.danmuStrokeSig == nil {
		a.danmuStrokeSig = ui.NewSignal(theme.DanmuStrokeInk)
	}
	return a.danmuStrokeSig
}

func (a *App) getDanmuColor() s.Color  { return a.ensureDanmuColor().Get() }
func (a *App) getDanmuStroke() s.Color { return a.ensureDanmuStroke().Get() }

func (a *App) setDanmuColor(v s.Color)  { setSignal(a.ensureDanmuColor(), v) }
func (a *App) setDanmuStroke(v s.Color) { setSignal(a.ensureDanmuStroke(), v) }

func (a *App) ensureDanmuFilters() *ui.Signal[[]string] {
	if a.danmuFiltersSig == nil {
		a.danmuFiltersSig = ui.NewSignalFunc([]string(nil), slices.Equal)
	}
	return a.danmuFiltersSig
}

func (a *App) getDanmuFilters() []string { return a.ensureDanmuFilters().Get() }

// setDanmuFilters 是弹幕屏蔽词的唯一写入口。
func (a *App) setDanmuFilters(v []string) {
	sig := a.ensureDanmuFilters()
	if !slices.Equal(sig.Peek(), v) {
		sig.Set(v)
	}
}

func (a *App) getFollowsQuery() string {
	return a.ensureFollowsQuery().Get()
}

func (a *App) getSearchQuery() string {
	return a.ensureSearchQuery().Get()
}

func (a *App) ensureSearchResults() *ui.Signal[[]Streamer] {
	if a.searchResultsSig == nil {
		a.searchResultsSig = ui.NewSignalFunc([]Streamer(nil), slices.Equal)
	}
	return a.searchResultsSig
}

func (a *App) getSearchResults() []Streamer { return a.ensureSearchResults().Get() }

func (a *App) setSearchResults(v []Streamer) {
	sig := a.ensureSearchResults()
	if !slices.Equal(sig.Peek(), v) {
		sig.Set(v)
	}
}

func (a *App) ensureSearchLoading() *ui.Signal[bool] {
	if a.searchLoadingSig == nil {
		a.searchLoadingSig = ui.NewSignal(false)
	}
	return a.searchLoadingSig
}

func (a *App) getSearchLoading() bool { return a.ensureSearchLoading().Get() }

func (a *App) setSearchLoading(v bool) { setSignal(a.ensureSearchLoading(), v) }

func (a *App) ensureSearchErr() *ui.Signal[string] {
	if a.searchErrSig == nil {
		a.searchErrSig = ui.NewSignal("")
	}
	return a.searchErrSig
}

func (a *App) getSearchErr() string { return a.ensureSearchErr().Get() }

func (a *App) setSearchErr(v string) { setSignal(a.ensureSearchErr(), v) }

func (a *App) ensureSyncBusy() *ui.Signal[bool] {
	if a.syncBusySig == nil {
		a.syncBusySig = ui.NewSignal(false)
	}
	return a.syncBusySig
}

func (a *App) ensureSyncBusyAction() *ui.Signal[string] {
	if a.syncBusyActionSig == nil {
		a.syncBusyActionSig = ui.NewSignal("")
	}
	return a.syncBusyActionSig
}

func (a *App) ensureSyncNotice() *ui.Signal[string] {
	if a.syncNoticeSig == nil {
		a.syncNoticeSig = ui.NewSignal("")
	}
	return a.syncNoticeSig
}

func (a *App) ensureSyncPath() *ui.Signal[string] {
	if a.syncPathSig == nil {
		a.syncPathSig = ui.NewSignal("")
	}
	return a.syncPathSig
}

func (a *App) ensureSyncPlan() *ui.Signal[*importPlan] {
	if a.syncPlanSig == nil {
		a.syncPlanSig = ui.NewSignal[*importPlan](nil)
	}
	return a.syncPlanSig
}

func (a *App) ensureSyncCounts() *ui.Signal[configCounts] {
	if a.syncCountsSig == nil {
		a.syncCountsSig = ui.NewSignal(configCounts{})
	}
	return a.syncCountsSig
}

func (a *App) ensureSyncError() *ui.Signal[string] {
	if a.syncErrorSig == nil {
		a.syncErrorSig = ui.NewSignal("")
	}
	return a.syncErrorSig
}

func (a *App) ensureProfStarted() *ui.Signal[time.Time] {
	if a.profStartedSig == nil {
		a.profStartedSig = ui.NewSignal(time.Time{})
	}
	return a.profStartedSig
}

func (a *App) getSyncBusy() bool           { return a.ensureSyncBusy().Get() }
func (a *App) getSyncBusyAction() string   { return a.ensureSyncBusyAction().Get() }
func (a *App) getSyncNotice() string       { return a.ensureSyncNotice().Get() }
func (a *App) getSyncPath() string         { return a.ensureSyncPath().Get() }
func (a *App) getSyncPlan() *importPlan    { return a.ensureSyncPlan().Get() }
func (a *App) getSyncCounts() configCounts { return a.ensureSyncCounts().Get() }
func (a *App) getSyncError() string        { return a.ensureSyncError().Get() }
func (a *App) getProfStarted() time.Time   { return a.ensureProfStarted().Get() }

func (a *App) setSyncBusy(v bool) {
	if s := a.ensureSyncBusy(); s.Peek() != v {
		s.Set(v)
	}
}

func (a *App) setSyncBusyAction(v string) {
	if s := a.ensureSyncBusyAction(); s.Peek() != v {
		s.Set(v)
	}
}

func (a *App) setSyncNotice(v string) {
	if s := a.ensureSyncNotice(); s.Peek() != v {
		s.Set(v)
	}
}

func (a *App) setSyncPath(v string) {
	if s := a.ensureSyncPath(); s.Peek() != v {
		s.Set(v)
	}
}

func (a *App) setSyncPlan(v *importPlan) {
	if s := a.ensureSyncPlan(); s.Peek() != v {
		s.Set(v)
	}
}

func (a *App) setSyncCounts(v configCounts) {
	if s := a.ensureSyncCounts(); s.Peek() != v {
		s.Set(v)
	}
}

func (a *App) setSyncError(v string) {
	if s := a.ensureSyncError(); s.Peek() != v {
		s.Set(v)
	}
}

func (a *App) setProfStarted(v time.Time) {
	if s := a.ensureProfStarted(); s.Peek() != v {
		s.Set(v)
	}
}

func sameDiagGroups(x, y []diagGroup) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i].title != y[i].title || len(x[i].rows) != len(y[i].rows) {
			return false
		}
		for j := range x[i].rows {
			if x[i].rows[j] != y[i].rows[j] {
				return false
			}
		}
	}
	return true
}

func (a *App) ensureDiagGroups() *ui.Signal[[]diagGroup] {
	if a.diagGroupsSig == nil {
		a.diagGroupsSig = ui.NewSignalFunc([]diagGroup(nil), sameDiagGroups)
	}
	return a.diagGroupsSig
}

func (a *App) ensureDiagEmpty() *ui.Signal[bool] {
	if a.diagEmptySig == nil {
		a.diagEmptySig = ui.NewSignal(false)
	}
	return a.diagEmptySig
}

func (a *App) getDiagGroups() []diagGroup { return a.ensureDiagGroups().Get() }

func (a *App) getDiagEmpty() bool { return a.ensureDiagEmpty().Get() }

// setDiagSnapshot 是诊断指标快照的唯一写入口。
func (a *App) setDiagSnapshot(groups []diagGroup, empty bool) {
	g := a.ensureDiagGroups()
	if !sameDiagGroups(g.Peek(), groups) {
		g.Set(groups)
	}
	e := a.ensureDiagEmpty()
	if e.Peek() != empty {
		e.Set(empty)
	}
}

func (a *App) ensureFollows() *ui.Signal[[]FollowRecord] {
	if a.followsSig == nil {
		a.followsSig = ui.NewSignalFunc([]FollowRecord(nil), slices.Equal)
	}
	return a.followsSig
}

func (a *App) getFollows() []FollowRecord { return a.ensureFollows().Get() }

func (a *App) setFollows(v []FollowRecord) {
	sig := a.ensureFollows()
	if !slices.Equal(sig.Peek(), v) {
		sig.Set(v)
	}
}

func (a *App) ensurefollowsBusy() *ui.Signal[bool] {
	if a.followsBusySig == nil {
		a.followsBusySig = ui.NewSignal(false)
	}
	return a.followsBusySig
}

func (a *App) getfollowsBusy() bool { return a.ensurefollowsBusy().Get() }

func (a *App) setfollowsBusy(v bool) { setSignal(a.ensurefollowsBusy(), v) }

func (a *App) ensurefollowRefreshDone() *ui.Signal[int] {
	if a.followRefreshDoneSig == nil {
		a.followRefreshDoneSig = ui.NewSignal(0)
	}
	return a.followRefreshDoneSig
}

func (a *App) getfollowRefreshDone() int { return a.ensurefollowRefreshDone().Get() }

func (a *App) setfollowRefreshDone(v int) { setSignal(a.ensurefollowRefreshDone(), v) }

func (a *App) ensurefollowRefreshTotal() *ui.Signal[int] {
	if a.followRefreshTotalSig == nil {
		a.followRefreshTotalSig = ui.NewSignal(0)
	}
	return a.followRefreshTotalSig
}

func (a *App) getfollowRefreshTotal() int { return a.ensurefollowRefreshTotal().Get() }

func (a *App) setfollowRefreshTotal(v int) { setSignal(a.ensurefollowRefreshTotal(), v) }

func (a *App) getErrText() string { return a.ensureErrText().Get() }

func (a *App) ensureErrText() *ui.Signal[string] {
	if a.errTextSig == nil {
		a.errTextSig = ui.NewSignal("")
	}
	return a.errTextSig
}

// setErrText 是列表错误文案的唯一写入口。
func (a *App) setErrText(s string) {
	sig := a.ensureErrText()
	if sig.Peek() != s {
		sig.Set(s)
	}
}

func (a *App) ensureWatchRooms() *ui.Signal[[]Streamer] {
	if a.watchRoomsSig == nil {
		a.watchRoomsSig = ui.NewSignalFunc([]Streamer(nil), slices.Equal)
	}
	return a.watchRoomsSig
}

func (a *App) getWatchRooms() []Streamer { return a.ensureWatchRooms().Get() }

func (a *App) setWatchRooms(v []Streamer) {
	sig := a.ensureWatchRooms()
	if !slices.Equal(sig.Peek(), v) {
		sig.Set(v)
	}
}

func (a *App) ensureNavSeq() *ui.Signal[int] {
	if a.navSeqSig == nil {
		a.navSeqSig = ui.NewSignal(0)
	}
	return a.navSeqSig
}

func (a *App) getNavSeq() int { return a.ensureNavSeq().Get() }

func (a *App) ensureFollowsSeq() *ui.Signal[int] {
	if a.followsSeqSig == nil {
		a.followsSeqSig = ui.NewSignal(0)
	}
	return a.followsSeqSig
}

func (a *App) getFollowsSeq() int { return a.ensureFollowsSeq().Get() }

func (a *App) ensureDanmuFont() *ui.Signal[float32] {
	if a.danmuFontSig == nil {
		a.danmuFontSig = ui.NewSignal(float32(20))
	}
	return a.danmuFontSig
}

func (a *App) ensureDanmuDur() *ui.Signal[time.Duration] {
	if a.danmuDurSig == nil {
		a.danmuDurSig = ui.NewSignal(10 * time.Second)
	}
	return a.danmuDurSig
}

func (a *App) ensureDanmuArea() *ui.Signal[float32] {
	if a.danmuAreaSig == nil {
		a.danmuAreaSig = ui.NewSignal(float32(0.5))
	}
	return a.danmuAreaSig
}

func (a *App) ensureDanmuOpacity() *ui.Signal[float32] {
	if a.danmuOpacitySig == nil {
		a.danmuOpacitySig = ui.NewSignal(float32(1))
	}
	return a.danmuOpacitySig
}

func (a *App) ensureDanmuColorful() *ui.Signal[bool] {
	if a.danmuColorfulSig == nil {
		a.danmuColorfulSig = ui.NewSignal(true)
	}
	return a.danmuColorfulSig
}

func (a *App) ensureDanmuPanelOn() *ui.Signal[bool] {
	if a.danmuPanelOnSig == nil {
		a.danmuPanelOnSig = ui.NewSignal(true)
	}
	return a.danmuPanelOnSig
}

func (a *App) ensureDanmuPanelW() *ui.Signal[float32] {
	if a.danmuPanelWSig == nil {
		a.danmuPanelWSig = ui.NewSignal(float32(196))
	}
	return a.danmuPanelWSig
}

func (a *App) getDanmuFont() float32      { return a.ensureDanmuFont().Get() }
func (a *App) getDanmuDur() time.Duration { return a.ensureDanmuDur().Get() }
func (a *App) getDanmuArea() float32      { return a.ensureDanmuArea().Get() }
func (a *App) getDanmuOpacity() float32   { return a.ensureDanmuOpacity().Get() }
func (a *App) getDanmuColorful() bool     { return a.ensureDanmuColorful().Get() }
func (a *App) getDanmuPanelOn() bool      { return a.ensureDanmuPanelOn().Get() }
func (a *App) getDanmuPanelW() float32    { return a.ensureDanmuPanelW().Get() }

func setSignal[T comparable](sig *ui.Signal[T], v T) {
	if sig.Peek() != v {
		sig.Set(v)
	}
}

func (a *App) setDanmuFont(v float32)      { setSignal(a.ensureDanmuFont(), v) }
func (a *App) setDanmuDur(v time.Duration) { setSignal(a.ensureDanmuDur(), v) }
func (a *App) setDanmuArea(v float32)      { setSignal(a.ensureDanmuArea(), v) }
func (a *App) setDanmuOpacity(v float32)   { setSignal(a.ensureDanmuOpacity(), v) }
func (a *App) setDanmuColorful(v bool)     { setSignal(a.ensureDanmuColorful(), v) }
func (a *App) setDanmuPanelOn(v bool)      { setSignal(a.ensureDanmuPanelOn(), v) }
func (a *App) setDanmuPanelW(v float32)    { setSignal(a.ensureDanmuPanelW(), v) }
