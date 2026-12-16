package ui

import (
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
