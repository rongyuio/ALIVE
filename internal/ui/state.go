package ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"

	"alive/internal/appdir"
	"alive/internal/diag"
	"alive/internal/live"
	"alive/internal/theme"
)

// danmuPrefs 是弹幕设置的落盘形状，对应 state.json 与数据同步文件里的 danmu。
type danmuPrefs struct {
	Font    float32  `json:"font"`
	DurMs   int64    `json:"durationMs"`
	Area    float32  `json:"area"`
	Opacity float32  `json:"opacity"`
	Color   [4]uint8 `json:"color"`
	Stroke  [4]uint8 `json:"stroke"`
	// Colorful 是指针：区分「文件里没写」和「明确关掉」。缺失时保留默认（开），
	// 不能因为一个只写了 font 的 danmu 段就把「彩色弹幕」清零。
	Colorful *bool `json:"colorful,omitempty"`
}

func colorBytes(c style.Color) [4]uint8 { return [4]uint8{c.R, c.G, c.B, c.A} }

// colorFromBytes 是 colorBytes 的反向，也是「自己拼出来的颜色」唯一该走的路。
//
// 不能写 s.Color{R:…} 字面量：1.0 的 Color 带一个 set 位，字面量造出来是
// 「没设置」，属性层会把它整个丢掉（style/attrs_gen.go 的 colorConst 里
// !v.IsSet() 直接返回空 Attr）。后果是弹幕字色、取色器、配置导入这三条路
// 设的颜色全都不生效，而屏幕上只是「颜色没变」，看不出错在哪。
func colorFromBytes(r, g, b, a uint8) style.Color {
	return style.RGBA(r, g, b, float32(a)/255)
}

// persisted 是落地到 appdir.User()/state.json 的 UI 状态。登录态也在这个
// 文件里（auth 表），不再按平台分文件落盘。
// （目录名由 mygo.App.Name() 定：正式版 %APPDATA%\ALIVE，go run 是 %APPDATA%\ALIVE Dev。）
//
// 键名就是下面这些 json tag，全部是 alive 自己的形状。改 tag 等于改文件
// 格式，要连带迁移旧 state.json 和数据同步文件。
// 指针字段用来区分「没存过」和「存了一个空值」：用户可以把订阅和关注清空，
// 重启后必须还是空的。
type persisted struct {
	Palette       string   `json:"palette,omitempty"`
	ThemeMode     string   `json:"themeMode,omitempty"` // system / dark / light
	PlatformOrder []string `json:"platformOrder,omitempty"`
	// Tab 是上次停在顶栏哪一格：空串 = 某个平台（见 Platform），
	// "follows" = 关注页（含订阅分区 / 悲鸣观测）。
	// 播放页不落盘：落的是它的来路。
	Tab string `json:"tab,omitempty"`
	// Platform 是上次选中的平台 tab，也用来在关注页记下「上一个平台」。
	Platform string `json:"platform,omitempty"`
	// FollowsPlatform 是关注页平台筛选选中的那一家；空串 = 全部。
	FollowsPlatform string `json:"followsPlatform,omitempty"`
	// FollowsSectionOrder 是关注页一级分区的显示顺序，
	// FollowsSection 是上次停在哪一区（用身份串，顺序拖过也不会串）。
	FollowsSectionOrder []string        `json:"followsSectionOrder,omitempty"`
	FollowsSection      string          `json:"followsSection,omitempty"`
	Follows             *[]string       `json:"follows,omitempty"`       // 旧格式：只有「平台|昵称」
	FollowRecords       *[]FollowRecord `json:"followRecords,omitempty"` // 完整关注记录
	Subs                *[]Subscription `json:"subscriptions,omitempty"`
	WatchRooms          *[]watchRecord  `json:"watchRooms,omitempty"`
	// RoomChoices 是每个直播间自己的清晰度 / 线路（键 platform|roomID）。
	RoomChoices map[string]roomChoice `json:"roomChoices,omitempty"`
	// Quality / Line 是旧版的全局字段。新模型按房间存，读旧文件时无法
	// 判断这两个值属于哪一间房，只能丢弃；字段留着是为了旧 JSON 能解析，
	// 不再写盘。
	Quality      string      `json:"quality,omitempty"`
	Line         string      `json:"line,omitempty"`
	Volume       *float32    `json:"volume,omitempty"`
	DanmuOn      *bool       `json:"danmuOn,omitempty"`
	DanmuPanelW  *float32    `json:"danmuPanelW,omitempty"`
	DanmuPanelOn *bool       `json:"danmuPanelOn,omitempty"`
	Danmu        *danmuPrefs `json:"danmu,omitempty"`
	DanmuFilters *[]string   `json:"danmuFilters,omitempty"`
	// Auth 是各平台的登录态，键是平台 id（bilibili / douyu 等）。
	// 登录态也在这个文件里，不再按平台分文件落盘。
	Auth map[string]live.AuthSession `json:"auth,omitempty"`
}

// statePath 是状态文件的位置；拿不到用户配置目录时返回空串，调用方跳过落盘。
func statePath() string {
	dir := appdir.User()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "state.json")
}

func loadState() (persisted, bool) {
	path := statePath()
	if path == "" {
		diag.L().Warn().Str(diag.Event, diag.EvStateSaveFail).
			Str(diag.Stage, "path").Msg("拿不到配置目录，状态不会落盘")
		return persisted{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			diag.L().Warn().Str(diag.Event, diag.EvStateLoadFail).
				Str(diag.Stage, "read").Str("path", filepath.Base(path)).
				Dict(diag.ErrField, diag.Err(err)).Msg("读取状态失败")
		}
		return persisted{}, false
	}
	var p persisted
	if err := json.Unmarshal(data, &p); err != nil {
		// 坏文件会在下一次保存时被默认值覆盖。先挪到 .bak：这次启动用默认值，
		// 但用户原来那份还在旁边，日志里也留着「坏过」的证据。
		entry := diag.L().Warn().Str(diag.Event, diag.EvStateLoadFail).
			Str(diag.Stage, "parse").Str("path", filepath.Base(path)).
			Dict(diag.ErrField, diag.Err(err))
		bak := path + ".bak"
		// Windows 的 rename 不覆盖已存在的目标：上一次损坏留下的 .bak 会挡住
		// 这一次，坏文件就留在原处等着被下一次保存覆盖掉。先挪开旧的那份。
		if _, serr := os.Stat(bak); serr == nil {
			_ = os.Remove(bak)
		}
		if rerr := os.Rename(path, bak); rerr != nil {
			// 挪不动就至少说清坏文件还在原处，别让人以为已经备份过了。
			entry = entry.Dict("renameErr", diag.Err(rerr))
		} else {
			entry = entry.Str("backup", filepath.Base(bak))
		}
		entry.Msg("状态文件损坏，改用默认设置")
		return persisted{}, false
	}
	return p, true
}

// stateMu 串行化写盘：拖音量时会连着触发几次保存。
var (
	stateMu sync.Mutex
	// stateWriteSeq 是**已经写进盘**的最新快照序号。写盘只往新写。
	stateWriteSeq uint64
)

func (a *App) writeState(seq uint64, data []byte) bool {
	path := statePath()
	if path == "" {
		// 拿不到配置目录：静默返回等于「设置改了却永远不落盘」，用户在下一次
		// 启动时只会看到设置全没了。置旗标让界面下一帧变成一条通知，再留一条
		// 日志。这里在后台 goroutine 上，除了 diag 不能再碰视图状态。
		diag.L().Warn().Str(diag.Event, diag.EvStateSaveFail).
			Str(diag.Stage, "path").Msg("拿不到配置目录，状态不会落盘")
		a.warnStateSave()
		return false
	}
	stateMu.Lock()
	defer stateMu.Unlock()
	// 只往新写。
	//
	// 两次快照各起一个 goroutine，抢同一把锁——先拍的那份被调度得晚
	// （MkdirAll/WriteFile 期间被抢占）就会后写盘，state.json 回退到旧状态：
	// 用户看到的是"刚改的设置重启后没了"。序号比大小，旧的那份直接丢。
	if seq < stateWriteSeq {
		return false
	}
	stateWriteSeq = seq
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		diag.L().Warn().Str(diag.Event, diag.EvStateSaveFail).
			Str(diag.Stage, "mkdir").Str("path", filepath.Base(path)).
			Dict(diag.ErrField, diag.Err(err)).Msg("建状态目录失败")
		a.warnStateSave()
		return false
	}
	if err := writeFileAtomic(path, data); err != nil {
		diag.L().Warn().Str(diag.Event, diag.EvStateSaveFail).
			Str(diag.Stage, "write").Str("path", filepath.Base(path)).
			Dict(diag.ErrField, diag.Err(err)).Msg("写状态失败")
		a.warnStateSave()
		return false
	}
	return true
}

// writeFileAtomic 先写临时文件再 rename。
//
// 截断重写写到一半失败就是一地半份 JSON，上一份也跟着没了；rename 在同一
// 分区上是替换，失败时盘上还是完整的那一份。
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写临时文件失败：%w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("替换目标文件失败：%w", err)
	}
	return nil
}

// warnStateSave 记一次「设置没能落盘」。
//
// writeState 跑在后台 goroutine，视图数据只能在主线程写：这里只落一个
// 原子旗标，Shell 下一帧取走再变成通知。
func (a *App) warnStateSave() { a.stateSaveFailed.Store(true) }

// markDirty 记一次状态变更，300ms 内的连续变更合并成一次落盘。
//
// 真正的序列化在主线程做（saveState），写文件才放到后台 goroutine。
//
// 没有窗口时（测试、启动早期）只置 dirty，不排定时器：定时器得借窗口的
// Update 回主线程。这一份靠关窗时的 FlushState 兜底落盘。
func (a *App) markDirty() {
	a.stateDirty = true
	if a.stateSavePending || a.Win == nil {
		return
	}
	a.stateSavePending = true
	win := a.Win
	// 句柄存下来。不存的话 FlushState（关窗）写完之后这颗定时器仍在跑，
	// 到点还会 saveState 一次——那一次是异步 goroutine 写盘，进程随时先退出，
	// 写盘悬空；而且 state.json 可能被写出一份"关窗之后"的半新状态。
	a.stateTimer = time.AfterFunc(300*time.Millisecond, func() {
		win.Update(func() { a.saveState() })
	})
}

// saveState 拍一份当前 UI 状态的快照并异步写盘。
func (a *App) saveState() {
	if data, seq, ok := a.stateSnapshot(); ok {
		go a.writeState(seq, data)
	}
}

// stateSnapshot 在主线程拍一份当前 UI 状态的快照；没有待写的改动时 ok=false。
//
// 顺带把排定中的定时器标记清掉：调用方既然已经把这一份写出去，定时器再来
// 一趟看到 stateDirty 也是空的。
func (a *App) stateSnapshot() ([]byte, uint64, bool) {
	a.stateSavePending = false
	// 取消排定中的定时器：调用方既然已经把这一份写出去/准备写了，就不该再有
	// 一颗到点又写一次的定时器活在后面。
	if a.stateTimer != nil {
		a.stateTimer.Stop()
		a.stateTimer = nil
	}
	// 先取走登录态的 dirty 位再拍 auth 快照：两次之间若有后台写入，dirty
	// 会重新立起来，下一轮再写一次；反过来先拍后取会把那次写进来的改动
	// 当成已写而丢掉。
	authDirty := a.auth.takeDirty()
	if !a.stateDirty && !authDirty {
		return nil, 0, false
	}
	// **先序列化，成功了才清 dirty。** 原来的顺序是先清后 marshal：
	// marshal 失败就直接 return，而这一轮的改动已经标记成"写过了"——
	// 永久丢失，连一条 warn 都不会亮。

	follows := append([]FollowRecord(nil), a.getFollows()...)
	subs := append([]Subscription(nil), a.getSubs()...)
	watchRooms := make([]watchRecord, 0, len(a.getWatchRooms()))
	for _, s := range a.getWatchRooms() {
		watchRooms = append(watchRooms, a.watchRecordOf(s))
	}
	volume := a.getDefaultVolume()
	panelW := a.panelWidth()
	panelOn := a.getDanmuPanelOn()
	danmuOn := a.getDanmuOn()
	// 屏蔽词也要落盘：用户加了一堆词，重启就该还在
	filters := append([]string(nil), a.getDanmuFilters()...)
	// 活 map / 活切片必须深拷贝再塞进快照。
	//
	// 以前直接把 a.roomChoices / a.PlatformOrder 放进去，靠「同一函数里同步
	// marshal」才没炸——谁把 marshal 挪进 goroutine 就是数据竞争。
	platformOrder := append([]string(nil), a.getPlatformOrder()...)
	roomChoices := make(map[string]roomChoice, len(a.roomChoices))
	maps.Copy(roomChoices, a.roomChoices)
	colorful := a.getDanmuColorful()
	danmu := danmuPrefs{
		Font:     a.getDanmuFont(),
		DurMs:    a.getDanmuDur().Milliseconds(),
		Area:     a.getDanmuArea(),
		Opacity:  a.getDanmuOpacity(),
		Color:    colorBytes(a.getDanmuColor()),
		Stroke:   colorBytes(a.getDanmuStroke()),
		Colorful: &colorful,
	}

	p := persisted{
		Palette:             a.getPaletteID(),
		ThemeMode:           a.getThemeMode(),
		PlatformOrder:       platformOrder,
		Tab:                 a.restoreTab(),
		Platform:            a.getPlatform(),
		FollowsPlatform:     a.getFollowsPlatform(),
		FollowsSectionOrder: a.followsSectionOrder(),
		FollowsSection:      followsSectionID(a.getFollowsSection()),
		FollowRecords:       &follows,
		Subs:                &subs,
		WatchRooms:          &watchRooms,
		RoomChoices:         roomChoices,
		Volume:              &volume,
		DanmuOn:             &danmuOn,
		DanmuPanelW:         &panelW,
		DanmuPanelOn:        &panelOn,
		Danmu:               &danmu,
		DanmuFilters:        &filters,
		Auth:                a.auth.snapshot(),
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		if authDirty {
			a.auth.dirty.Store(true)
		}
		diag.L().Warn().Str(diag.Event, diag.EvStateSaveFail).
			Str(diag.Stage, "marshal").
			Dict(diag.ErrField, diag.Err(err)).Msg("序列化状态失败，这一轮改动保留待下次再写")
		return nil, 0, false
	}
	a.stateDirty = false
	a.stateSaveSeq++
	return data, a.stateSaveSeq, true
}

// FlushState 立刻把还没落盘的状态写出去，写完才返回（主线程调用）。
//
// 关窗时用（main.go 的 OnClose）：markDirty 的 300ms 合并窗口意味着最后那点
// 改动还停在定时器上，进程一退就丢。这里既不再排定时器，也不能交给后台
// goroutine —— OnClose 返回后进程随时可能结束，异步写来不及。
func (a *App) FlushState() {
	if data, seq, ok := a.stateSnapshot(); ok {
		a.writeState(seq, data)
	}
}

// restore 把落盘的状态盖回新 App 的默认值上；文件不存在或坏掉就保持默认。
func (a *App) restore() {
	p, ok := loadState()
	// 登录态和 UI 状态在同一个文件里；文件不在时也要把旧版按平台分的会话
	// 文件并进来。
	a.auth.restore(p.Auth)
	if !ok {
		a.restoreLegacyAuth()
		return
	}
	if p.Palette != "" && theme.Find(p.Palette) != nil {
		a.setPaletteID(p.Palette)
	}
	switch p.ThemeMode {
	case themeModeSystem, themeModeDark, themeModeLight:
		a.setThemeMode(p.ThemeMode)
	}
	if len(p.PlatformOrder) > 0 {
		a.setPlatformOrder(normalizePlatformOrder(p.PlatformOrder))
	}
	if len(p.FollowsSectionOrder) > 0 {
		a.setFollowsSectionOrder(normalizeFollowsSectionOrder(p.FollowsSectionOrder))
	}
	if validFollowsSectionID(p.FollowsSection) {
		a.setFollowsSection(followsSectionOf(p.FollowsSection))
	}
	// 顶栏 tab 的持久化：先认上次选中的平台，再认是「关注」还是某一家。
	// 播放页不落盘，落的是它的来路——见 restoreTab。
	if validPlatformID(p.Platform) {
		a.setPlatform(p.Platform)
	}
	switch p.Tab {
	case "follows":
		if a.Router != nil {
			a.Router.Replace(routeFollows)
		}
	default:
		if validPlatformID(p.Tab) {
			a.setPlatform(p.Tab)
		}
	}
	switch {
	case p.FollowRecords != nil:
		a.setFollows(*p.FollowRecords)
	case p.Follows != nil:
		// 旧格式只有「平台|昵称」，没有房间号：迁移成记录，房间号留空，
		// isFollowed 会按昵称兜底匹配，用户下次关注/取关时自然补全。
		for _, key := range *p.Follows {
			platform, name, ok := strings.Cut(key, "|")
			if !ok {
				continue
			}
			a.setFollows(append(a.getFollows(), FollowRecord{Platform: platform, Name: name}))
		}
	}
	// 关注页平台筛选：选中值跟着关注记录走，没有对应主播就收拢回「全部」。
	if validPlatformID(p.FollowsPlatform) {
		a.setFollowsPlatform(p.FollowsPlatform)
		a.clampFollowsPlatform()
	}
	if p.Subs != nil {
		a.setSubs(*p.Subs)
		// 旧版本把 NewApp 的示例订阅一并写进了 state.json：四条、CategoryID
		// 全空、顺序和示例池完全一致。这种组合只可能来自默认值——真订阅过
		// 的分区至少有 CategoryID，或者组合不同。整体丢掉，不然用户从没
		// 订阅过，订阅页却一直挂着四个假分区，删了下次启动还会回来。
		if isLegacyDemoSubs(a.getSubs()) {
			a.setSubs(nil)
		}
	}
	if p.WatchRooms != nil {
		rooms := make([]Streamer, 0, len(*p.WatchRooms))
		a.watch.init()
		for _, r := range *p.WatchRooms {
			s := r.streamer()
			rooms = append(rooms, s)
			// 每格音量是墙状态的一部分，和房间一起恢复；没存过的不写，
			// 下次上墙继续继承全局音量。存过的和 DefaultVolume 一样钳一次。
			if r.Volume != nil {
				a.watch.volumes[watchKey(s)] = min(1, max(0, *r.Volume))
			}
		}
		a.setWatchRooms(normalizeWatchRooms(rooms))
	}
	if p.RoomChoices != nil {
		a.roomChoices = p.RoomChoices
	}
	if p.Volume != nil {
		// 手改或导入的文件能写进任意值：音量会流进引擎、进控件几何、也进
		// 界面上的百分比，读回来就在这个入口钳一次。
		a.setDefaultVolume(min(1, max(0, *p.Volume)))
	}
	if p.DanmuOn != nil {
		a.setDanmuOn(*p.DanmuOn)
	}
	if p.DanmuPanelOn != nil {
		a.setDanmuPanelOn(*p.DanmuPanelOn)
	}
	if p.DanmuPanelW != nil && *p.DanmuPanelW > 0 {
		// 拖拽宽度是本地布局，不进弹幕偏好；手改过的文件可能越界，读回来就钳一次。
		a.setDanmuPanelW(*p.DanmuPanelW)
		a.setDanmuPanelW(a.panelWidth())
	}
	if p.DanmuFilters != nil {
		a.setDanmuFilters(*p.DanmuFilters)
	}
	if p.Danmu != nil {
		if p.Danmu.Font > 0 {
			a.setDanmuFont(clampDanmuFont(p.Danmu.Font))
		}
		if p.Danmu.DurMs > 0 {
			a.setDanmuDur(millisDuration(p.Danmu.DurMs))
		}
		if p.Danmu.Area > 0 {
			a.setDanmuArea(clampDanmuArea(p.Danmu.Area))
		}
		if p.Danmu.Opacity > 0 {
			a.setDanmuOpacity(clampDanmuOpacity(p.Danmu.Opacity))
		}
		// 颜色 / 描边只在文件里真的写了颜色时才覆盖。空段（{"danmu":{}}）
		// 解出来是全零，alpha 也是 0——无条件覆盖会把弹幕变成全透明，
		// 用户看到的是「弹幕开着但一条都不显示」。
		if !zeroColor(p.Danmu.Color) {
			a.setDanmuColor(rgbaColor(p.Danmu.Color))
		}
		if !zeroColor(p.Danmu.Stroke) {
			a.setDanmuStroke(rgbaColor(p.Danmu.Stroke))
		}
		// 同理：没写 colorful 就保留默认（开），不要把「彩色弹幕」清零。
		if p.Danmu.Colorful != nil {
			a.setDanmuColorful(*p.Danmu.Colorful)
		}
	}
	a.restoreLegacyAuth()
}

// restoreLegacyAuth 把旧版按平台分的 <platform>.json 并进 state.json 的
// auth 表。
//
// 只有并进去的那一份真的写进 state.json 之后才删旧文件：写盘失败时旧文件
// 留在原地、stateDirty 立着，关窗的 FlushState 会再写一次。state.json 里
// 已有该平台的会话就不动，文件里的那份旧会话不会盖掉它。
func (a *App) restoreLegacyAuth() {
	dir := appdir.User()
	if dir == "" {
		return
	}
	var legacy []string
	for _, p := range []live.Platform{live.Bilibili, live.Douyu} {
		path := filepath.Join(dir, string(p)+".json")
		if _, ok := a.auth.LoadAuthSession(p); ok {
			// state.json 里已经有这一家：旧文件只是升级前留下的过期副本，
			// 不再读它，顺手清掉。
			_ = os.Remove(path)
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var sess live.AuthSession
		if json.Unmarshal(data, &sess) != nil || sess.Cookies == "" {
			continue
		}
		a.auth.SaveAuthSession(p, sess)
		legacy = append(legacy, path)
	}
	if len(legacy) == 0 {
		return
	}
	a.stateDirty = true
	data, seq, ok := a.stateSnapshot()
	if !ok {
		return
	}
	if !a.writeState(seq, data) {
		a.stateDirty = true
		return
	}
	for _, path := range legacy {
		_ = os.Remove(path)
	}
}

// zeroColor 报告一份 4 字节颜色是不是全零（含 alpha）。
//
// state.json 里没写颜色时解出来就是这个值，所以它同时是「这一项没存过」的
// 判据。
func zeroColor(c [4]uint8) bool { return c == [4]uint8{} }

// legacyDemoSubs 是 NewApp 曾经写死的示例订阅。只用来识别被固化进
// state.json 的脏数据，不参与任何渲染。
var legacyDemoSubs = []Subscription{
	{PlatformID: "douyu", Platform: "斗鱼", Group: "网游", Name: "英雄联盟"},
	{PlatformID: "bilibili", Platform: "B站", Group: "娱乐", Name: "虚拟主播"},
	{PlatformID: "huya", Platform: "虎牙", Group: "手游", Name: "王者荣耀"},
	{PlatformID: "bilibili", Platform: "B站", Group: "单机", Name: "主机游戏"},
}

// isLegacyDemoSubs 报告 subs 是否就是当年那组示例订阅。
//
// 判据是「四条、顺序与示例池一致、CategoryID 全空」：真订阅至少有
// CategoryID（订阅页拉列表要用它），或者条数、组合不同。这个组合只可能
// 来自默认值，所以命中就整组丢掉。
func isLegacyDemoSubs(subs []Subscription) bool {
	if len(subs) != len(legacyDemoSubs) {
		return false
	}
	for i, s := range subs {
		want := legacyDemoSubs[i]
		if s.PlatformID != want.PlatformID || s.Group != want.Group || s.Name != want.Name {
			return false
		}
		if s.CategoryID != "" {
			return false
		}
	}
	return true
}

// movePlatform 把拖起来的平台放到目标 tab 的位置。
//
// 拖拽项的交换也可以边拖边换；这里在释放时一次落位，最终顺序一致：
// 先摘掉拖拽项，再插到目标原来的索引上。
func (a *App) movePlatform(dragID, targetID string) {
	order := normalizePlatformOrder(a.getPlatformOrder())
	from, to := -1, -1
	for i, id := range order {
		switch id {
		case dragID:
			from = i
		case targetID:
			to = i
		}
	}
	if from < 0 || to < 0 || from == to {
		return
	}
	order = append(order[:from], order[from+1:]...)
	order = append(order, "")
	copy(order[to+1:], order[to:])
	order[to] = dragID
	a.setPlatformOrder(order)
	a.markDirty()
}

// normalizePlatformOrder 把任意顺序整理成「认识的平台各一次，缺的补在后面」。
func normalizePlatformOrder(in []string) []string {
	known := map[string]bool{"douyu": true, "huya": true, "douyin": true, "bilibili": true}
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	for _, id := range in {
		if known[id] && !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	for _, id := range []string{"douyu", "huya", "douyin", "bilibili"} {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

// validPlatformID 报告 id 是否是认识的平台之一。
//
// 与 normalizePlatformOrder 同一份名单：认识的是这几个，其余一律不认。
func validPlatformID(id string) bool {
	switch id {
	case "douyu", "huya", "douyin", "bilibili":
		return true
	}
	return false
}

// restoreTab 是下次启动要落回顶栏哪一格。
//
// 播放页不落盘，落的是它的来路：从关注页（含悲鸣观测）来的落回关注，
// 从平台列表来的落回那家平台。pendingSwitch 是点了还没换完的一格，
// 用户要的是它。
func (a *App) restoreTab() string {
	if a.getPendingSwitch() != "" {
		return a.getPendingSwitch()
	}
	if a.Router != nil {
		switch a.Router.Path() {
		case routeFollows:
			return "follows"
		case routePlayer:
			if a.playerReturnRoute == routeFollows {
				return "follows"
			}
		}
	}
	return a.getPlatform()
}
