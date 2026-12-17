package ui

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// 投影层：把还不能直接观察的外部状态读成一份可比较的值写进信号。
//
// 选中项、岛、播放器舞台、墙会话、登录对象这些来源要么是引擎/会话句柄，
// 要么是每帧才变的外部状态，没有字段版本信号可跟，所以保留每帧投影。
// 纯 App 状态（开关、筛选、列表、选择项）已经全部是信号，不要往这里加。
// 迁一个域就删一轮这里的格子，不要再添加新的字段投影。

// wallSel 是观测墙选中态的投影。
//
// 墙格是否在出声、各格是否在播放依赖焦点与墙会话这些外部状态，仍每帧
// 核对一次，值变了才 Set。纯 App 状态不在这里。
type wallSel struct {
	// wallActive 是墙上正在出声那一格的身份（wallActiveKey）。格子的绿点与
	// AccessSelected 跟着它走，切焦点不重建整面墙。
	wallActive string
	// wallPlaying 是墙上各格播放态的指纹：底栏播放 / 暂停按钮跟着它换图标。
	wallPlaying uint64
}

// currentSel 读一遍选中项。
func (a *App) currentSel() wallSel {
	// 会话状态一变，墙上的播放标记与画面归属都可能跟着变：订阅会话代次
	// 让 Memo 在 pollWatchSessions 换代时重算，而不是每帧写一次信号。
	_ = a.ensureWatchSessVer().Get()
	return wallSel{
		wallActive:  a.wallActiveKey(),
		wallPlaying: a.wallPlayingSig(),
	}
}

// wallPlayingSig 是墙上各格播放态的指纹（按墙上的房间顺序取，不扫 map）。
func (a *App) wallPlayingSig() uint64 {
	h := uint64(14695981039346656037)
	for _, r := range a.getWatchRooms() {
		key := watchKey(r)
		h = fnvStr(h, key)
		if s := a.watch.sessions[key]; s != nil && s.player != nil && s.player.Playing() {
			h = fnvStr(h, "play")
		} else {
			h = fnvStr(h, "stop")
		}
	}
	return h
}

// subsSig 是订阅集合的指纹：平台、分组、分区名、分区 id。
func subsSig(subs []Subscription) uint64 {
	h := fnvInt(uint64(14695981039346656037), len(subs))
	for _, s := range subs {
		h = fnvStr(h, s.PlatformID)
		h = fnvStr(h, s.Group)
		h = fnvStr(h, s.Name)
		h = fnvStr(h, s.CategoryID)
	}
	return h
}

// ensureSel 是选中项那份投影。
func (a *App) ensureSel() *ui.Signal[wallSel] {
	if a.wallSelSig == nil {
		a.wallSelSig = ui.NewSignal(a.currentSel())
	}
	return a.wallSelSig
}

// publishSel 把这一帧的选中项写进投影，由 tickShell 每帧调一次。
func (a *App) publishSel() { a.ensureSel().Set(a.currentSel()) }

// catTreeVer 是分区树（一级分组名 + 每组的二级分区）的指纹。读 getGroups
// 信号，键函数里调它随写随变。
func (a *App) catTreeVer() int64 {
	h := uint64(14695981039346656037)
	for _, g := range a.getGroups() {
		h = fnvStr(h, g.Name)
		for _, c := range g.Categories {
			h = fnvStr(h, c)
		}
		h = fnvStr(h, "|")
	}
	return int64(h)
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

// islandNow 是岛内容此刻读到的那一份普通字段的投影：这一路是谁、在不在
// 播放页、墙上有没有在响。
//
// islandBody 建出来的子树只建一次，建的时候就把这三样捕获进闭包；键里
// 没有它，换台或收起播放页之后岛还画着上一间（标题、头像、收藏星、热区
// 和 X 的文案全是旧的，星标点的也还是上一间的关注）。
type islandNow struct {
	room       Streamer
	onPlayer   bool
	wallActive bool
}

func (a *App) islandNowOf() islandNow {
	return islandNow{
		room:       a.current(),
		onPlayer:   a.routePath() == routePlayer,
		wallActive: a.wallActiveKey() != "",
	}
}

// ensureIslandNow 是上面那份投影的信号，第一次在视图里拿到时按当前值初始化。
func (a *App) ensureIslandNow() *ui.Signal[islandNow] {
	if a.islandNowSig == nil {
		a.islandNowSig = ui.NewSignal(a.islandNowOf())
	}
	return a.islandNowSig
}

// publishIslandNow 每帧核对一次，由 tickShell 调。
func (a *App) publishIslandNow() { a.ensureIslandNow().Set(a.islandNowOf()) }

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

// watchVerNow 是观测墙房间表的指纹（读 getWatchRooms 信号）。
func (a *App) watchVerNow() int64 {
	return int64(fnvStr(14695981039346656037, watchRoomsSig(a.getWatchRooms())))
}

func watchRoomsSig(rooms []Streamer) string {
	var b []byte
	for _, r := range rooms {
		b = append(b, watchKey(r)...)
		b = append(b, 0)
	}
	return string(b)
}

// shellKey 是外壳这一整棵树的身份：系统要的辅助设置。
//
// 1.0 的视图只建一次，而玻璃、脉冲环、动效开关只有构建期那一次机会，
// 所以它们变一代、Shell 的 ui.DynamicOn 就换一棵树。配色 / 高对比不在键
// 里：颜色令牌是读 shown 信号的函数，tickTheme 每帧推进过渡，不重建树
// （重建会丢列表滚动位置与焦点）。
//
// 键里只有可比较的值，同值不 Set，所以「什么都没变」的帧只花一次比较。
type shellKey struct {
	reduceMotion       bool
	reduceTransparency bool
}

// shellKeyNow 是这一刻的外壳身份。
func (a *App) shellKeyNow() shellKey {
	p := ui.Current().Preferences()
	return shellKey{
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

// ensureWinMaximized 是窗口最大化状态的可观察版本：顶栏那枚最大化 / 还原
// 按钮的图标与文案跟着它换。初值只在第一次要它时读一次窗口；之后由
// BindWindow 挂的 OnMaximize / OnUnmaximize 事件写，不再每帧问系统。
func (a *App) ensureWinMaximized() *ui.Signal[bool] {
	if a.winMaxSig == nil {
		a.winMaxSig = ui.NewSignal(windowMaximized(a.Win))
	}
	return a.winMaxSig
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
// searchViewKeyNow 是搜索结果的样子：读的全是 getSearch*() 信号，键函数里
// 调它就自动订阅。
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
	// hit 不进键：键盘 ↑↓ 只换高亮，整块结果（含滚动位置）不该重画。
	return searchViewKey{err: a.getSearchErr(), loading: a.getSearchLoading(), n: len(hits), sig: h}
}

type searchViewKey struct {
	err     string
	loading bool
	n       int
	sig     uint64 // 命中项身份（房间号）的指纹
}

// authViewKey 是一个平台登录态的一份摘要：按钮头像、面板里的二维码与文案
// 都跟着它换代。
//
// 扫码是异步的：面板打开时还没有码，码过一会儿才到；扫完还要等轮询确认。
// 内容建一次的话，用户看到的是永恒的「正在获取二维码…」。
// authViewKeyNow 是一个平台登录态的一份摘要：登录态住在 live 的 auth
// 对象里（异步变），没有字段版本信号可跟，所以它仍走每帧投影。
func (a *App) authViewKeyNow() authViewKey {
	// platform 取「这一屏属于哪家」，不取 auth 自报的平台：没有登录能力的
	// 平台（抖音）auth 为 nil，但键仍要跟着平台走，切到它时按钮才撤得掉；
	// 播放页换台也要让键换代，否则账号入口还挂着上一家的号。
	platform := a.viewPlatform()
	auth := authFor(platform)
	if auth == nil {
		return authViewKey{platform: platform}
	}
	st := auth.Auth()
	return authViewKey{
		platform: platform,
		loggedIn: st.LoggedIn,
		name:     st.Name,
		avatar:   st.Avatar,
		qrSeq:    st.QRSeq,
		status:   st.Status,
		err:      st.Err,
	}
}

func (a *App) ensureAuthViewKey() *ui.Signal[authViewKey] {
	if a.authViewSig == nil {
		a.authViewSig = ui.NewSignal(a.authViewKeyNow())
	}
	return a.authViewSig
}

func (a *App) publishAuthView() {
	sig := a.ensureAuthViewKey()
	if k := a.authViewKeyNow(); sig.Peek() != k {
		sig.Set(k)
	}
}

type authViewKey struct {
	platform string
	loggedIn bool
	name     string
	avatar   string
	qrSeq    int
	status   string
	err      string
}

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
		tab:       a.getSyncTab(),
		counts:    a.getSyncCounts(),
		plan:      importPlanSig(a.getSyncPlan()),
		busy:      a.getSyncBusy(),
		action:    a.getSyncBusyAction(),
		notice:    a.getSyncNotice(),
		err:       a.getSyncError(),
		path:      a.getSyncPath(),
		diag:      diagSig(a.getDiagGroups(), a.getDiagEmpty()),
		diagEmpty: a.getDiagEmpty(),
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
	if !a.getSyncBusy() || a.getSyncBusyAction() != syncActProfile {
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
	for _, r := range a.getWatchRooms() {
		key := watchKey(r)
		h = fnvStr(h, key)
		h ^= uint64(math.Float32bits(a.watchVolume(key)))
		h *= 1099511628211
	}
	return h ^ uint64(len(a.getWatchRooms()))<<40
}

// ensureWatchVolumes 是墙上音量表的代次，由 tickShell 每帧核对。
func (a *App) ensureWatchVolumes() *ui.Signal[int64] {
	if a.watchVolSig == nil {
		a.watchVolSig = ui.NewSignal(int64(0))
	}
	return a.watchVolSig
}

// wallSessState 是一格墙上会话里界面建好之后还会变的那几样。
//
// 墙格只建一次（见 watchWall 的身份），会话却是在它建好之后由 watchShow
// 开出来的：引擎指针、加载/失败/未开播/重连/缓冲这些普通字段变了，播放器
// 元素、封面遮罩、状态提示都得跟着换。它们全是可比的值，逐格存一份，变了
// 才换代。
type wallSessState struct {
	key                   string
	owner                 videoOwner
	sess                  *roomSession
	player                *ui.VideoPlayer
	playing               bool
	loading, offline      bool
	reconnecting, stalled bool
	err                   string
}

// wallSessStates 读出墙上每一格现在的会话状态（按墙上房间顺序）。
func (a *App) wallSessStates() []wallSessState {
	out := make([]wallSessState, len(a.getWatchRooms()))
	for i, r := range a.getWatchRooms() {
		key := watchKey(r)
		out[i].key = key
		// 画面归谁画随路由/焦点/全尺寸变，格子的画面层键靠这份状态换代才会
		// 重算：不回墙时它停在离开前算好的「不归格子」，回来画面就永远丢了。
		out[i].owner = a.videoOwnerOf(key)
		s := a.watch.sessions[key]
		if s == nil {
			continue
		}
		out[i] = wallSessState{
			key: key, owner: out[i].owner, sess: s, player: s.player,
			playing: s.player != nil && s.player.Playing(),
			loading: s.loading, offline: s.offline,
			reconnecting: s.reconnecting, stalled: s.stalled,
			err: s.err,
		}
	}
	return out
}

// ensureWatchSessVer 是墙上会话状态的代次。
func (a *App) ensureWatchSessVer() *ui.Signal[int64] {
	if a.watchSessSig == nil {
		a.watchSessSig = ui.NewSignal(int64(0))
	}
	return a.watchSessSig
}

// pollWatchSessions 核对墙上各格会话状态，变了才换代。
func (a *App) pollWatchSessions() {
	st := a.wallSessStates()
	if slices.Equal(st, a.watchSessState) {
		return
	}
	a.watchSessState = st
	a.ensureWatchSessVer().Update(func(v int64) int64 { return v + 1 })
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

// trackedRoute 同 routePath，但读 Router 自己的信号：在 binding / Dynamic
// 里调用时会订阅路由变化，activeTab 这类「走到别页就要重算」的地方用它。
func (a *App) trackedRoute() string {
	if a.Router == nil {
		return ""
	}
	return a.Router.Path()
}

// ---------------------------------------------------------------- 内容列表

// listState 是一份列表此刻处在哪一档：在取首屏、在补页、还有没有下一页、
// 错在哪。四样都从对应信号现算。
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
			loading:     a.getListLoading(),
			loadingMore: a.getListLoadingMore(),
			hasMore:     a.getListHasMore(),
			err:         a.getErrText(),
		},
		sub: listState{
			loading:     a.getSubLoading(),
			loadingMore: a.getSubLoadingMore(),
			hasMore:     a.getSubHasMore(),
			err:         a.getSubErr(),
		},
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
// 状态信号一起卷成一份指纹：切平台、换一二级分区、换订阅 chip、换关注
// 筛选或搜索词，都算换了一份内容。键函数消费这份指纹就能自动订阅。
func (a *App) listSigNow() uint64 {
	h := fnvStr(14695981039346656037, a.getPlatform())
	h = fnvStr(h, a.currentCategory())
	h = fnvStr(h, a.getFollowsPlatform())
	h = fnvStr(h, a.getFollowsQuery())
	h = fnvInt(h, a.getGroupIndex())
	h = fnvInt(h, a.getCategoryIndex())
	h = fnvInt(h, a.getSubIndex())
	for _, id := range a.getPlatformOrder() {
		h = fnvStr(h, id)
	}
	h = roomsSig(h, a.getStreamers())
	h = roomsSig(h, a.getRooms())
	h = roomsSig(h, a.getSubRooms())
	return followsSig(h, a.getFollows())
}

// listSeqNow 是处理函数显式换代的那一份：navFlip 数出来的两次代次。
//
// 有些换代数据本身看不出来——点已选中的分区是空操作，但点新分区时列表
// 还没回来，此刻两份 Rooms 可能一模一样。这两枚计数器就是那一路的显式
// 信号，和指纹并在一起算。
func (a *App) listSeqNow() [2]int { return [2]int{a.getNavSeq(), a.getFollowsSeq()} }

// listVerNow 是内容列表的代次指纹（由状态信号的 getter 算出，
// 键函数里调它就自动订阅）。
func (a *App) listVerNow() int64 {
	seq := a.listSeqNow()
	return int64(a.listSigNow() ^ uint64(seq[0])<<32 ^ uint64(seq[1])<<48)
}

// followRefresh 是关注刷新按钮这一刻的样子：在不在刷、刷到第几条。
//
// 三样都是信号，写口在 refreshFollows 的 worker 回包与收尾上。按钮只建
// 一次，读信号才会跟着走：点了刷新有反馈，圆环会走，图标也会转。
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
	return followRefresh{busy: a.getfollowsBusy(), done: a.getfollowRefreshDone(), total: a.getfollowRefreshTotal()}
}
