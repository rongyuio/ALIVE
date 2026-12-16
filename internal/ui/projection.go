package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// 投影层：把普通字段每帧读成一份可比较的值写进信号。
//
// 1.0 的视图只建一次，而应用的状态大多住在普通字段上——选中的是哪一格、
// 分区树是哪一棵、墙上现在有哪些房间。这些字段的写口遍布处理函数、后台回包
// 和测试，不可能全部改成信号；可界面必须跟着它们走。
//
// 做法是：字段仍是唯一真相，每帧把它读成一个可比较的值写进信号，界面绑那个
// 信号。同值不广播，所以一帧的成本是一次结构体比较；字段一变，下一帧的信号
// 就把它带到界面上。
//
// 这和 openflag.go 的「字段 ↔ 信号门面」是同一件事，只是那份管单个开关、
// 这份管每帧算的一整组。

// uiSel 是「哪一格被选中」这一组事实的投影。
//
// 选中项分散在六个字段里（顶栏 tab、一级分区、二级分区、关注页分区、关注页
// 平台筛选、订阅 chip、同步页签），而滑块要跟、字色要跟、字重要跟、垫在下面的
// hover 底也要跟着收场。一次 Set 里带上全部字段，读它的样式闭包在任一项变化
// 时重算。
type uiSel struct {
	tab      string
	group    int
	category int
	section  int
	follows  string
	sub      int
	sync     string
	// catHit 是分区搜索浮层里键盘 ↑↓ 选中的那一条。它不是「哪一格被选中」
	// 那种持久选择，但同样只写、一次读，浮层建好之后不会自己重算。
	catHit int
}

// currentSel 读一遍选中项。
func (a *App) currentSel() uiSel {
	return uiSel{
		tab:      a.activeTab(),
		group:    a.GroupIndex,
		category: a.CategoryIndex,
		section:  a.FollowsSection,
		follows:  a.FollowsPlatform,
		sub:      a.SubIndex,
		sync:     a.SyncTab,
		catHit:   a.CategoryHit,
	}
}

// ensureSel 是选中项那份投影。
func (a *App) ensureSel() *ui.Signal[uiSel] {
	if a.selSig == nil {
		a.selSig = ui.NewSignal(a.currentSel())
	}
	return a.selSig
}

// publishSel 把这一帧的选中项写进投影，由 tickShell 每帧调一次。
func (a *App) publishSel() { a.ensureSel().Set(a.currentSel()) }

// ensureCatVer 是分区树的代次：换一棵树就是一整代。
func (a *App) ensureCatVer() *ui.Signal[int64] {
	if a.catVer == nil {
		a.catVer = ui.NewSignal(int64(0))
	}
	return a.catVer
}

// bumpCategories 是一棵分区树变了的通知口。
//
// 只在信号已经建出来时写：applyLiveGroups 会在建视图的路径上跑，那里写一枚
// 还没人读的信号是白写，而且会把「建视图期写信号」的告警引出来。
func (a *App) bumpCategories() {
	if a.catVer != nil {
		a.catVer.Update(func(v int64) int64 { return v + 1 })
	}
}

// catTreeSig 是当前二级分区表的指纹，给 pollCategoryTree 比对用。
//
// 用 FNV 而不是 strings.Join：这条每帧跑一次，拼接每帧都要分配几百字节。
// 碰撞的后果只是「换了树而没重建」的那一格旧到下一次变化为止，值得。
func catTreeSig(cats []string) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range cats {
		for i := 0; i < len(c); i++ {
			h ^= uint64(c[i])
			h *= 1099511628211
		}
		h ^= 0xff
		h *= 1099511628211
	}
	return h ^ uint64(len(cats))<<40
}

// pollCategoryTree 核对手上这棵分区树还是不是上次那一棵。
//
// 树的正规写口（后台回包、切平台、导入）都走 bumpCategories；这条对付的是
// 直接写字段的那条路——测试，以及任何在别处就地改切片的地方。它只比指纹，
// 变了才换代，所以每帧跑一次也只是一次哈希。
func (a *App) pollCategoryTree() {
	cats := a.currentCategories()
	sig := catTreeSig(cats)
	if sig == a.catTreeSig {
		return
	}
	a.catTreeSig = sig
	a.bumpCategories()
}

// ensureIslandOpen 是岛形态（activityKey 非空）的可观察版本。
//
// islandFormOf 读的是 a.focus，而焦点只该通过 setFocus / closeFocus 改；
// 测试和少数路径会直接写这个字段，所以岛自己每帧核对一次（见 islandBody）。
func (a *App) ensureIslandOpen() *ui.Signal[bool] {
	if a.islandOpenSig == nil {
		a.islandOpenSig = ui.NewSignal(a.activityKey() != "")
	}
	return a.islandOpenSig
}

// ensureIslandClock 是岛显示的那一刻，纳秒精度。
//
// 秒级不够：翻牌那 160ms 里每秒要采四格，进度按 sub-second 算。仍是一枚
// int64 信号，同值不广播，所以「没有变化」的帧不会重建任何东西。
func (a *App) ensureIslandClock(now time.Time) *ui.Signal[int64] {
	if a.islandClockSig == nil {
		a.islandClockSig = ui.NewSignal(now.UnixNano())
	}
	return a.islandClockSig
}

// ensureWatchVer 是观测墙房间表的代次。
func (a *App) ensureWatchVer() *ui.Signal[int64] {
	if a.watchVer == nil {
		a.watchVer = ui.NewSignal(int64(0))
	}
	return a.watchVer
}

// watchRoomsSig 是墙上房间表的指纹：身份与顺序。
//
// 写口太多（加入、移出、拖拽换位、导入、平台回包补元数据），一处一处去
// 通知迟早漏一条；这里每帧比一次指纹，变了才换代。最多十二间，成本是
// 十二次字符串比较。
func watchRoomsSig(rooms []Streamer) string {
	var b []byte
	for _, r := range rooms {
		b = append(b, watchKey(r)...)
		b = append(b, 0)
	}
	return string(b)
}

// pollWatchRooms 核对墙上房间表还是不是上次那一份，变了就换代。
func (a *App) pollWatchRooms() {
	sig := watchRoomsSig(a.WatchRooms)
	if sig == a.watchRoomsKey {
		return
	}
	a.watchRoomsKey = sig
	if a.watchVer != nil {
		a.watchVer.Update(func(v int64) int64 { return v + 1 })
	}
}

// syncCategoryQuery 把「只写了字段」的搜索词搬进信号。
//
// 输入框那一向由 categorySearch 里的 Watch 当场对齐（信号 → 字段）；这里补
// 另一向——字段被直接写了（Esc 清词、选中一条结果、测试），而信号还停在旧值。
func (a *App) syncCategoryQuery() {
	if a.catQuerySig == nil {
		return
	}
	if a.catQuerySig.Peek() != a.CategoryQuery {
		a.catQuerySig.Set(a.CategoryQuery)
	}
}

// shellKey 是外壳这一整棵树的身份：当前配色，加上系统要的那三种辅助设置。
//
// 1.0 的视图只建一次，而颜色令牌（theme.BgPrimary 这些）是构建期读的常量，
// 玻璃、脉冲环、动效开关也只有构建期那一次机会。所以这四样一起变一代：
// Shell 的 ui.DynamicOn 按它换代，换一次整棵树重来一遍。
//
// 键里只有可比较的值，同值不 Set，所以「什么都没变」的帧只花一次比较。
type shellKey struct {
	theme              string
	highContrast       bool
	reduceMotion       bool
	reduceTransparency bool
}

// shellKeyNow 是这一刻的外壳身份。
//
// 配色取的是**目标**（a.PaletteID 归一过的那个），不是 theme.Current()：
// 令牌由 applyTheme 在构建时写，读 Current() 会让键和构建互相等——键不变
// 就不重建，不重建就不换令牌，键永远不变。
func (a *App) shellKeyNow() shellKey {
	p := ui.Current().Preferences()
	return shellKey{
		theme:              themeTargetID(a.PaletteID),
		highContrast:       p.HighContrast,
		reduceMotion:       p.ReduceMotion,
		reduceTransparency: p.ReduceTransparency,
	}
}

// ensureShellKey 是外壳身份的那枚信号。
//
// 初值当场算一遍（Untrack：这是一次性读，之后的每帧由 publishShellKey
// 维护）：留成零值会让启动后再重建一遍树，白花一次构建。
func (a *App) ensureShellKey() *ui.Signal[shellKey] {
	if a.shellKeySig == nil {
		a.shellKeySig = ui.NewSignal(ui.Untrack(a.shellKeyNow))
	}
	return a.shellKeySig
}

// publishShellKey 每帧核对一次外壳的身份，由 tickShell 调。
func (a *App) publishShellKey() {
	sig := a.ensureShellKey()
	if k := a.shellKeyNow(); sig.Peek() != k {
		sig.Set(k)
	}
}

// searchViewKey 是搜索浮层内容的一份摘要：结果集、加载态、错误、高亮项。
//
// 浮层内容是「打开那一刻建一次」的，而结果是**晚到**的（防抖 220ms 加一次
// 网络往返）：没有这一代，用户输入完只会停在「0 条 / 未找到结果」上，直到
// 关掉再开一次才看见结果。
type searchViewKey struct {
	err     string
	loading bool
	n       int
	sig     uint64 // 命中项身份（房间号）的指纹
	hit     int
}

// ensureSearchKey 是搜索浮层内容的那枚换代信号。
func (a *App) ensureSearchKey() *ui.Signal[searchViewKey] {
	if a.searchViewSig == nil {
		a.searchViewSig = ui.NewSignal(ui.Untrack(a.searchViewKeyNow))
	}
	return a.searchViewSig
}

// searchViewKeyNow 读一遍当前搜索结果的样子。
func (a *App) searchViewKeyNow() searchViewKey {
	hits := a.searchHits()
	h := uint64(14695981039346656037)
	for _, x := range hits {
		for i := 0; i < len(x.S.RoomID); i++ {
			h ^= uint64(x.S.RoomID[i])
			h *= 1099511628211
		}
		h ^= 0xff
		h *= 1099511628211
	}
	return searchViewKey{err: a.SearchErr, loading: a.SearchLoading, n: len(hits), sig: h, hit: a.SearchHit}
}

// publishSearchView 每帧核对一次搜索结果的样子，由 tickShell 调。
func (a *App) publishSearchView() {
	sig := a.ensureSearchKey()
	if k := a.searchViewKeyNow(); sig.Peek() != k {
		sig.Set(k)
	}
}

// authViewKey 是一个平台登录态的一份摘要：按钮头像、面板里的二维码与文案
// 都跟着它换代。
//
// 扫码是异步的：面板打开时还没有码，码过一会儿才到；扫完还要等轮询确认。
// 内容建一次的话，用户看到的是永恒的「正在获取二维码…」。
type authViewKey struct {
	platform string
	loggedIn bool
	name     string
	avatar   string
	qrSeq    int
	status   string
	err      string
}

// ensureAuthViewKey 是登录态的那枚换代信号。
func (a *App) ensureAuthViewKey() *ui.Signal[authViewKey] {
	if a.authViewSig == nil {
		a.authViewSig = ui.NewSignal(ui.Untrack(a.authViewKeyNow))
	}
	return a.authViewSig
}

// authViewKeyNow 读一遍当前平台的登录态；没有登录能力的平台给零值。
func (a *App) authViewKeyNow() authViewKey {
	auth := a.currentAuth()
	if auth == nil {
		return authViewKey{}
	}
	st := auth.Auth()
	return authViewKey{
		platform: string(st.Platform),
		loggedIn: st.LoggedIn,
		name:     st.Name,
		avatar:   st.Avatar,
		qrSeq:    st.QRSeq,
		status:   st.Status,
		err:      st.Err,
	}
}

// publishAuthView 每帧核对一次登录态的样子，由 tickShell 调。
func (a *App) publishAuthView() {
	sig := a.ensureAuthViewKey()
	if k := a.authViewKeyNow(); sig.Peek() != k {
		sig.Set(k)
	}
}

// syncViewKey 是数据同步面板内容的一份摘要。
//
// 面板是模态，内容在打开那一刻建一次；可它显示的东西几乎全是**之后**才到
// 的：切页签、选完文件才有的导入预览、剖析跑完才有的指标、上一次动作的
// 结果。没有这一代，用户点「诊断」页签看到的还是导出页的内容。
type syncViewKey struct {
	tab       string
	counts    configCounts
	plan      uint64 // 导入预览的身份（文件名 + 新增概要 + 覆盖条目）
	busy      bool
	action    string
	notice    string
	err       string
	path      string
	diag      uint64
	diagEmpty bool
}

// fnvStr 把一段文本卷进指纹。每个调用后都再乘一次质数，所以串着调不会
// 出现「abc」和「ab」+「c」分不出来的情况。
func fnvStr(h uint64, s string) uint64 {
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h * 1099511628211
}

// importPlanSig 是待确认导入的身份；没有预览时为零值。
func importPlanSig(p *importPlan) uint64 {
	if p == nil {
		return 0
	}
	h := fnvStr(14695981039346656037, p.FileName)
	h = fnvStr(h, p.Adds)
	for _, line := range p.Overwrites {
		h = fnvStr(h, line)
	}
	return h
}

// diagSig 是指标卡的指纹：分组、行标签、值、标红与否。
func diagSig(groups []diagGroup, empty bool) uint64 {
	h := uint64(14695981039346656037)
	if empty {
		h = fnvStr(h, "empty")
	}
	for _, g := range groups {
		h = fnvStr(h, g.title)
		for _, r := range g.rows {
			h = fnvStr(h, r.label)
			h = fnvStr(h, r.value)
			if r.bad {
				h = fnvStr(h, "!")
			}
		}
	}
	return h
}

// syncViewKeyNow 读一遍同步面板当前的样子。
func (a *App) syncViewKeyNow() syncViewKey {
	return syncViewKey{
		tab:       a.SyncTab,
		counts:    a.SyncCounts,
		plan:      importPlanSig(a.SyncPlan),
		busy:      a.SyncBusy,
		action:    a.SyncBusyAction,
		notice:    a.SyncNotice,
		err:       a.SyncError,
		path:      a.SyncPath,
		diag:      diagSig(a.DiagGroups, a.DiagEmpty),
		diagEmpty: a.DiagEmpty,
	}
}

// ensureSyncView 是同步面板内容的那枚换代信号。
func (a *App) ensureSyncView() *ui.Signal[syncViewKey] {
	if a.syncViewSig == nil {
		a.syncViewSig = ui.NewSignal(ui.Untrack(a.syncViewKeyNow))
	}
	return a.syncViewSig
}

// publishSyncView 每帧核对一次同步面板的样子，由 tickShell 调。
func (a *App) publishSyncView() {
	sig := a.ensureSyncView()
	if k := a.syncViewKeyNow(); sig.Peek() != k {
		sig.Set(k)
	}
}

// ensureProfSecs 是剖析倒计时的秒级时钟。
//
// 按钮上的「停止剖析 · 29s」得自己往下数，而视图只建一次：给它一枚每秒换
// 一次的整数信号，读到它的那个文本节点才会重算。只在剖析真跑着的时候写，
// 空闲帧一次 Set 都不花。
func (a *App) ensureProfSecs() *ui.Signal[int64] {
	if a.profSecs == nil {
		a.profSecs = ui.NewSignal(int64(0))
	}
	return a.profSecs
}

// publishProfSecs 在剖析期间每秒推一次秒数，由 tickShell 调。
func (a *App) publishProfSecs() {
	if !a.SyncBusy || a.SyncBusyAction != syncActProfile {
		return
	}
	sec := time.Now().Unix()
	sig := a.ensureProfSecs()
	if sig.Peek() != sec {
		sig.Set(sec)
	}
}

// tileVolumesSig 是墙上各格音量的指纹。
//
// 每格那条滑条的值住在 a.watch（会话或落盘的那一份）上，写口有三个：滚轮、
// 按下、导入。它们都只是改数，没有一处会去通知界面；而墙上那一层建一次之后
// 就再也不算了，滑条会永远停在进墙那一刻的位置。
func (a *App) tileVolumesSig() uint64 {
	h := uint64(14695981039346656037)
	for _, r := range a.WatchRooms {
		key := watchKey(r)
		h = fnvStr(h, key)
		h ^= uint64(math.Float32bits(a.watchVolume(key)))
		h *= 1099511628211
	}
	return h ^ uint64(len(a.WatchRooms))<<40
}

// ensureWatchVolumes 是墙上音量表的代次，由 tickShell 每帧核对。
func (a *App) ensureWatchVolumes() *ui.Signal[int64] {
	if a.watchVolSig == nil {
		a.watchVolSig = ui.NewSignal(int64(0))
	}
	return a.watchVolSig
}

// pollWatchVolumes 每帧核一次音量表，变了才换代。最多十二格，一次哈希。
func (a *App) pollWatchVolumes() {
	sig := a.tileVolumesSig()
	if sig == a.watchVolKey {
		return
	}
	a.watchVolKey = sig
	a.ensureWatchVolumes().Update(func(v int64) int64 { return v + 1 })
}

// routePath 读当前路由，但不订阅它。
//
// 换页由 Router.View 自己负责；构建期问一句「现在在哪一页」只是一次判断，
// 不该让整个视图跟着路由重建。
func (a *App) routePath() string {
	if a.Router == nil {
		return ""
	}
	return ui.Untrack(a.Router.Path)
}

// ---------------------------------------------------------------- 内容列表

// listState 是一份列表此刻处在哪一档：在取首屏、在补页、还有没有下一页、
// 错在哪。四样都是界面要跟着走的，且都住在普通字段上。
type listState struct {
	loading     bool
	loadingMore bool
	hasMore     bool
	err         string
}

// feedState 是首页和订阅分区两份列表的状态。
//
// 两层共用同一套网格，状态却不能共用：订阅分区曾经读首页的 ListLoading
// 与 retryLive，留白和空态都画成首页那一份。
type feedState struct {
	home listState
	sub  listState
}

// of 取某一层列表的状态。
func (f feedState) of(source gridSource) listState {
	if source == gridSubs {
		return f.sub
	}
	return f.home
}

// feedStateNow 读一遍两份列表的状态。
func (a *App) feedStateNow() feedState {
	return feedState{
		home: listState{
			loading:     a.ListLoading,
			loadingMore: a.ListLoadingMore,
			hasMore:     a.ListHasMore,
			err:         a.ErrText,
		},
		sub: listState{
			loading:     a.SubLoading,
			loadingMore: a.SubLoadingMore,
			hasMore:     a.SubHasMore,
			err:         a.SubErr,
		},
	}
}

// ensureFeedState 是两份列表状态的那枚投影。
func (a *App) ensureFeedState() *ui.Signal[feedState] {
	if a.feedStateSig == nil {
		a.feedStateSig = ui.NewSignal(a.feedStateNow())
	}
	return a.feedStateSig
}

// publishFeedState 每帧核对一次列表状态，由 tickShell 调。
func (a *App) publishFeedState() {
	sig := a.ensureFeedState()
	if now := a.feedStateNow(); sig.Peek() != now {
		sig.Set(now)
	}
}

// fnvInt 把一个整数卷进指纹。加一之后才混，零值不会把前一位抹成零。
func fnvInt(h uint64, v int) uint64 { return (h ^ uint64(v+1)) * 1099511628211 }

// roomsSig 把一份房间列表卷进指纹：身份、展示文本、在播与否。
//
// 人气和色相不算：它们随时在变，算进来等于每帧换代，可视的那几行会被
// 反复重建成新的卡，滑一下就掉帧。
func roomsSig(h uint64, rooms []Streamer) uint64 {
	h = fnvInt(h, len(rooms))
	for _, r := range rooms {
		h = fnvStr(h, r.Platform)
		h = fnvStr(h, r.RoomID)
		h = fnvStr(h, r.Name)
		h = fnvStr(h, r.Title)
		h = fnvStr(h, r.CoverURL)
		h = fnvStr(h, r.AvatarURL)
		if r.Live {
			h = fnvStr(h, "live")
		}
	}
	return h
}

// followsSig 把关注记录卷进指纹。关注行显示的正是这几个字段。
func followsSig(h uint64, recs []FollowRecord) uint64 {
	h = fnvInt(h, len(recs))
	for _, r := range recs {
		h = fnvStr(h, r.Platform)
		h = fnvStr(h, r.RoomID)
		h = fnvStr(h, r.Name)
		h = fnvStr(h, r.Title)
		h = fnvStr(h, r.AvatarURL)
		h = fnvStr(h, r.CoverURL)
		if r.Live {
			h = fnvStr(h, "live")
		}
	}
	return h
}

// listSigNow 是「屏幕上这份内容列表」的指纹。
//
// 三份列表（首页房间、订阅房间、关注主播）加上决定「筛哪一份」的那几个
// 普通字段一起卷进来：切平台、换一二级分区、换订阅 chip、换关注筛选或
// 搜索词，都算换了一份内容。写口太多（首屏回包、补页、缓存命中、关注
// 回包、导入），一处一处去通知迟早漏一条；这里每帧比一次指纹，变了才换代。
func (a *App) listSigNow() uint64 {
	h := fnvStr(14695981039346656037, a.Platform)
	h = fnvStr(h, a.currentCategory())
	h = fnvStr(h, a.FollowsPlatform)
	h = fnvStr(h, a.FollowsQuery)
	h = fnvInt(h, a.GroupIndex)
	h = fnvInt(h, a.CategoryIndex)
	h = fnvInt(h, a.SubIndex)
	for _, id := range a.PlatformOrder {
		h = fnvStr(h, id)
	}
	h = roomsSig(h, a.Streamers)
	h = roomsSig(h, a.Rooms)
	h = roomsSig(h, a.SubRooms)
	return followsSig(h, a.Follows)
}

// listSeqNow 是处理函数显式换代的那一份：navFlip 数出来的两次代次。
//
// 有些换代数据本身看不出来——点已选中的分区是空操作，但点新分区时列表
// 还没回来，此刻两份 Rooms 可能一模一样。这两枚计数器就是那一路的显式
// 信号，和指纹并在一起算。
func (a *App) listSeqNow() [2]int { return [2]int{a.navSeq, a.followsSeq} }

// ensureListVer 是内容列表的代次：一份新列表就 +1。
func (a *App) ensureListVer() *ui.Signal[int64] {
	if a.listVer == nil {
		a.listVer = ui.NewSignal(int64(0))
	}
	return a.listVer
}

// pollListVer 每帧核一次内容列表，变了才换代。由 tickShell 调。
func (a *App) pollListVer() {
	sig, seq := a.listSigNow(), a.listSeqNow()
	if sig == a.listKey && seq == a.listSeq {
		return
	}
	a.listKey, a.listSeq = sig, seq
	a.ensureListVer().Update(func(v int64) int64 { return v + 1 })
}

// followRefresh 是关注刷新按钮这一刻的样子：在不在刷、刷到第几条。
//
// 三样都是普通字段，写口在 refreshFollows 的 worker 回包与收尾上。按钮只建
// 一次，读普通字段就永远停在空闲态：点了刷新没有任何反馈，圆环一格也不走，
// 图标也不转。
type followRefresh struct {
	busy  bool
	done  int
	total int
}

// progress 是圆环该填多少：没在刷、或者不知道总数时是 0。
func (f followRefresh) progress() float32 {
	if !f.busy || f.total <= 0 {
		return 0
	}
	return float32(f.done) / float32(f.total)
}

// label 是这颗按钮的读屏文案：刷新中报进度，空闲时报动作。
func (f followRefresh) label() string {
	if !f.busy {
		return "刷新关注状态"
	}
	if f.total > 0 {
		return fmt.Sprintf("正在刷新 %d/%d", f.done, f.total)
	}
	return "正在刷新…"
}

// followRefreshNow 读一遍刷新按钮的状态。
func (a *App) followRefreshNow() followRefresh {
	return followRefresh{busy: a.followsBusy, done: a.followRefreshDone, total: a.followRefreshTotal}
}

// ensureFollowRefresh 是刷新按钮状态的那枚投影。
func (a *App) ensureFollowRefresh() *ui.Signal[followRefresh] {
	if a.followRefSig == nil {
		a.followRefSig = ui.NewSignal(a.followRefreshNow())
	}
	return a.followRefSig
}

// publishFollowRefresh 每帧核对一次，由 tickShell 调。
func (a *App) publishFollowRefresh() {
	sig := a.ensureFollowRefresh()
	if now := a.followRefreshNow(); sig.Peek() != now {
		sig.Set(now)
	}
}
