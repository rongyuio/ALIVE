package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"alive/internal/images"
	"alive/internal/live"
)

// 真实数据接入：分区树与直播列表都通过 internal/live 拉取。
// 所有网络请求在后台 goroutine 里做，结果用 win.Update 回主线程；
// 请求带序号，切换平台/分区后过期的响应会被丢弃。

// ensureLiveData 在启动时把所有平台的分区树一起拉起来。
//
// 分区树本身很小（斗鱼十几 KB，虎牙和抖音还是随包静态表，根本不发请求），
// 各平台的 limiter 互相独立，并发拉不会互相拖慢。先拉全的好处是：首次切
// 平台是瞬时的，不会先闪一下「正在加载分区…」再等网络。
// StartPrefetch 在窗口就绪时立刻开拉各平台的分区树和首屏列表，
// 不等首页第一帧渲染。
//
// 首帧之前省下的那几百毫秒很值：切平台要用的首屏数据和封面都是从这里
// 开始下载的，晚一步，用户第一次切过去就正好撞在还没回来的路上。
func (a *App) StartPrefetch() { a.ensureLiveData() }

func (a *App) ensureLiveData() {
	if a.liveLoaded == nil {
		a.liveLoaded = map[string]bool{}
	}
	for _, id := range a.getPlatformOrder() {
		if a.liveLoaded[id] {
			continue
		}
		a.liveLoaded[id] = true
		if id == a.getPlatform() {
			a.loadCategories(id) // 当前平台走完整流程，会更新界面
			continue
		}
		a.prefetchCategories(id) // 其他平台只填缓存，不动界面
	}
}

// prefetchCategories 预热一个非当前平台的分区树。
//
// 只写 GroupsByPlatform，不碰 Groups / ListLoading 这些界面状态——
// 用户没切过去之前，界面上不该有任何东西因为它而变化。
func (a *App) prefetchCategories(platform string) {
	provider, ok := providerFor(live.Platform(platform))
	if !ok {
		return
	}
	win := a.Win
	if win == nil {
		return // 视图测试没有窗口，也不该发真实请求
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		groups, err := provider.Categories(ctx)
		if err != nil {
			return
		}
		converted := convertGroups(groups)
		win.Update(func() {
			if existing, ok := a.GroupsByPlatform[platform]; ok && len(existing) > 0 {
				return // 期间已经有人填过了
			}
			a.GroupsByPlatform[platform] = converted
			// 分区树到手了，顺手把这个平台的首屏列表也拉下来。
			// 列表接口和分区接口往往不是同一个域名（斗鱼是 www / m），
			// 切过去时才发请求要多付一次 TLS 握手——实测斗鱼首次 1.3 秒，
			// 之后只要 60 毫秒。预取之后切平台是直接命中。
			a.prefetchFirstPage(platform)
		})
	}()
}

// prefetchFirstPage 预取一个非当前平台的首屏列表（它的第一个分区）。
//
// 只是把数据放进 feedCache：界面状态一律不碰，用户没切过去之前
// 不该看到任何东西因为它变化。
func (a *App) prefetchFirstPage(platform string) {
	if platform == a.getPlatform() || a.Win == nil {
		return
	}
	groups := a.GroupsByPlatform[platform]
	if len(groups) == 0 || len(groups[0].CategoryIDs) == 0 {
		return
	}
	areaID := groups[0].CategoryIDs[0]
	// 和切过去之后 feedKey 算出来的完全一致：第一个一级分区的第一个二级分区
	key := feedKeyOf(platform, areaID)
	if _, ok := a.feedCache[key]; ok {
		return
	}
	provider, ok := providerFor(live.Platform(platform))
	if !ok {
		return
	}
	win := a.Win
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		chunk, err := fetchFeedChunk(ctx, provider, areaID, 0, listPageSize)
		if err != nil {
			return
		}
		rooms := convertRooms(chunk.Rooms)
		win.Update(func() {
			if _, ok := a.feedCache[key]; ok {
				return // 期间用户已经自己拉过了
			}
			a.feedCache[key] = feedEntry{
				rooms: rooms, cursor: chunk.Cursor, hasMore: chunk.HasMore, at: time.Now(),
			}
			// 连封面一起预取：切过去时数据在 feedCache、图已经落在磁盘上，
			// 用户看到的是一次瞬时切换，而不是骨架闪一下。
			// 只取前面这些——一屏放不下再多，后面滚动时再按需加载。
			n := min(len(rooms), prefetchCovers)
			covers := make([]string, 0, n)
			avatars := make([]string, 0, n)
			for i := range n {
				covers = append(covers, rooms[i].CoverURL)
				avatars = append(avatars, rooms[i].AvatarURL)
			}
			images.Preload(covers...)
			images.Preload(avatars...)
		})
	}()
}

// onPlatformChanged 在切换平台后恢复该平台的分区树：
// 有缓存直接用，没有就重新拉。
func (a *App) onPlatformChanged() {
	if !a.LiveMode {
		return
	}
	if groups, ok := a.GroupsByPlatform[a.getPlatform()]; ok && len(groups) > 0 {
		a.applyLiveGroups(a.getPlatform(), nil, groups)
		return
	}
	a.setGroups(nil)
	a.setRooms(nil)
	a.loadCategories(a.getPlatform())
}

func (a *App) loadCategories(platform string) {
	// 当前平台的分区树现在由这次调用负责：重试路径会先把标记清掉，
	// 这里立刻填回来，否则下一帧 ensureLiveData 又会发一次同样的请求。
	// 加载失败时标记保持 true，自动预取不反复冲击接口，重试仍是用户显式触发的。
	if platform == a.getPlatform() && a.liveLoaded != nil {
		a.liveLoaded[platform] = true
	}
	provider, ok := providerFor(live.Platform(platform))
	if !ok {
		// 该平台还没接入：保持空态，不显示假数据。
		if platform == a.getPlatform() {
			a.setGroups(nil)
			a.setRooms(nil)
			a.setListLoading(false)
			a.setErrText("")
		}
		return
	}
	a.setListLoading(true)
	a.setErrText("")
	// 分区树用自己的代次 seq，不复用列表的 liveSeq：两个请求的生命周期互不
	// 相干，共用一个序号时切平台会把分区树的在途响应一起作废（A→B→A 快切
	// 一次，B 的分区树就永远填不进 GroupsByPlatform，下次切过去又重拉）。
	a.catSeq++
	seq := a.catSeq
	win := a.Win

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		groups, err := provider.Categories(ctx)
		if win == nil {
			return
		}
		// 走 runOnMain（= 窗口的 Update）：同一件事，测试里能换成当场执行的
		// 桩，序号守卫才算得清。catSeq 的守卫必须在回调里、不能在 goroutine
		// 里——回调跑在主线程，那时 a.Groups 才是这一帧的样子。
		a.scheduleOnMain(win, func() {
			if seq != a.catSeq {
				return
			}
			a.setListLoading(false)
			if err != nil {
				a.setErrText("分区加载失败：" + err.Error())
				return
			}
			converted := convertGroups(groups)
			a.GroupsByPlatform[platform] = converted
			if platform == a.getPlatform() {
				a.applyLiveGroups(platform, groups, converted)
			}
		})
	}()
}

// applyLiveGroups 把某个平台的分区树设为当前显示的分区。
func (a *App) applyLiveGroups(platform string, _ []live.CategoryGroup, groups []CategoryGroup) {
	if platform != a.getPlatform() {
		return
	}
	a.setGroups(groups)
	a.setGroupIndex(0)
	a.setCategoryIndex(0)
	a.moreFlag().Set(false)
	// 不在这里重置入场动画。
	//
	// 四个平台的分区树和首屏列表启动时就预取好了（ensureLiveData），切平台
	// 一般直接命中 feedCache：房间里已经有人、封面纹理也保住了。这时候再让
	// 整屏卡片从 opacity 0 淡入一次，用户看到的就是「切平台闪一下」。
	// 该有动画的是真的从网络取回来那一次，由 loadRooms 在写入新列表时重置。
	a.loadRooms()
}

// loadRooms 拉当前平台 + 当前二级分区的第一页直播列表。
func (a *App) loadRooms() {
	if !a.LiveMode {
		return
	}
	provider, ok := providerFor(live.Platform(a.getPlatform()))
	if !ok {
		a.setRooms(nil)
		a.setListLoading(false)
		return
	}
	areaID := a.currentCategoryID()
	if areaID == "" {
		a.setRooms(nil)
		a.setListLoading(false)
		return
	}
	platform := a.getPlatform()
	key := a.feedKey()

	// 每次 loadRooms 都作废更早的在途请求，包括下面命中缓存直接返回的那次。
	//
	// 不推进序号的话，先前那个没有缓存的分区 A 的响应回来时 seq 仍然相等：
	// a.Rooms 会被换成 A 的列表（A 失败时还会在新分区上写 A 的 ErrText），
	// 之后 loadMoreRooms 按当前 key 把第二页拼到 A 的房间后面，污染缓存。
	a.liveSeq++
	seq := a.liveSeq

	// 缓存命中时先渲染缓存：切回看过的分区是瞬时的，不闪骨架、不等网络。
	// 60s 内直接返回；过期则保留缓存内容，后台静默刷新。
	cached, hit := a.feedCache[key]
	if hit {
		a.setRooms(cached.rooms)
		a.setListHasMore(cached.hasMore)
		a.homeCursor = cached.cursor
		a.setListLoading(false)
		a.setErrText("")
		if time.Since(cached.at) < feedTTL {
			return
		}
	} else {
		// 没缓存：**立刻清掉当前列表**，点完不留旧数据。
		//
		// 这是用户 2026-11-28 明确要求的：点完不要留旧数据。前一版为了对齐
		// 两站的"旧页留到新页能画"而保留了旧列表，那是错的——标签已经切到
		// 新分区，下面还挂着上一个分区的主播，读起来像切失败了。两个站能这么
		// 做是因为它们的切换是整页跳转（斗鱼的真链接、B站带 target="_blank"），
		// 浏览器替它们保留了"旧页"这一整块上下文；我们是 SPA，没有那个上下文。
		//
		// 清掉之后**不画骨架**（见 grid）：屏幕上只剩页面底色，新数据到了直接
		// 出现。两站之所以不闪，是因为它们从头到尾没在同一块区域画过第三种
		// 颜色；我们照着做——旧列表、空白、新列表，中间那一段是"什么都没有"，
		// 不是一个色块。
		a.setRooms(nil)
		a.homeCursor = 0
		a.setListLoading(true)
		a.setListHasMore(false)
		a.setErrText("")
	}
	win := a.Win
	// 视图测试没有窗口，不该发真实请求（别的取数入口都有这条早退）。
	// 位置必须在这里——上面"先渲染缓存"那一半在 Tester 里同样要跑，
	// 提前 return 会把过期缓存也挡掉。
	if win == nil {
		return
	}
	// 首屏刷新期间列表可能被「加载更多」接着往前推。那种情况下这一份首屏
	// 属于旧代次：无条件换上去会把它从 120 条打回 40 条，而缓存里记的还是
	// 120 条的 cursor——界面和缓存两份真相，中间那 80 条要等下次全量重取
	// 才回得来。发请求时记下位置，回包时比一次。
	startCursor := a.homeCursor

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		chunk, err := fetchFeedChunk(ctx, provider, areaID, 0, listPageSize)
		if win == nil {
			return
		}
		win.Update(func() {
			// 除了序号和平台，还要比列表 key：同一个序号下 feedKey 也可能已经
			// 变了（比如只改了三级分区、还没触发新的加载），旧列表不能写回来。
			if seq != a.liveSeq || platform != a.getPlatform() || key != a.feedKey() {
				return
			}
			a.setListLoading(false)
			if err != nil {
				a.noteTopUpFailure()
				if !hit {
					a.setErrText("直播间加载失败：" + err.Error())
				}
				return
			}
			a.applyFirstChunk(key, startCursor, chunk)
			// 新数据直接换上去，不播任何入场动画：卡片在最终位置、满不
			// 透明地出现，滚动位置也不跳。这里曾经只在「从骨架换成卡片」
			// 时播一次整屏淡入（260ms、带 10 DIP 上浮），而封面还在加载，
			// 那一下就是用户说的「切换后画面一直在抖」。
		})
	}()
}

// applyFirstChunk 把首屏的一段写进列表，报告这一份是否真的用上了。
//
// 部分结果照常换上去：Chunk 契约是「已经取到的部分照常交出来，Cursor 停在
// 真实消费位置」，下一次从 Cursor 续，不跳也不丢（见 live.Chunk）。
//
// startCursor 是**发起请求时**列表的位置（homeCursor）。期间「加载更多」
// 可能已经把列表推远了：那一份首屏属于旧代次，换上去会把列表从 120 条打回
// 40 条，而缓存里记的还是更远的 cursor——界面和缓存两份真相。
//
// 守卫在函数里面，不在调用点。放在调用点的话，任何新调用者（或者一条直接
// 调它的测试）都能绕过——而这条不变量正是「丢 80 条数据」和「不丢」的分界。
func (a *App) applyFirstChunk(key string, startCursor int, chunk live.Chunk) bool {
	if a.homeCursor != startCursor {
		return false
	}
	rooms := convertRooms(chunk.Rooms)
	a.setRooms(rooms)
	a.setListHasMore(chunk.HasMore)
	a.homeCursor = chunk.Cursor
	// 首屏这一段是刷新：缓存直接换成这一份，不跟旧缓存比新旧。过期刷新
	// 本来就要把列表收回平台当前的第一段。
	a.feedCache[key] = feedEntry{
		rooms: rooms, cursor: chunk.Cursor, hasMore: chunk.HasMore, at: time.Now(),
	}
	a.noteChunkOutcome(chunk)
	return true
}

// fetchFeedChunk 从 cursor 往后取一段。
//
// 能按 cursor 续取的平台（抖音）直接用；按页取数的平台把 cursor 换算成
// 页码，Cursor 仍然按 page*size 前进。界面只认 Chunk，不认页。
func fetchFeedChunk(ctx context.Context, provider live.Provider, areaID string, cursor, size int) (live.Chunk, error) {
	if cp, ok := provider.(live.CursorProvider); ok {
		return cp.RoomsFrom(ctx, areaID, cursor, size)
	}
	page := cursor/size + 1
	pageData, err := provider.Rooms(ctx, areaID, page, size)
	if err != nil {
		return live.Chunk{}, err
	}
	return live.Chunk{Rooms: pageData.Rooms, Cursor: page * size, HasMore: pageData.HasMore}, nil
}

// loadMoreRooms 续取下一段：滚动到距底部 320px 以内时由触底哨兵触发。
//
// 三道闸：正在拉首屏、已经在拉下一页、上游说没有更多，都不重复发请求——
// 触底事件会连着来好几次。
func (a *App) loadMoreRooms() {
	if !a.LiveMode || a.getListLoading() || a.getListLoadingMore() || !a.getListHasMore() {
		return
	}
	// 视图测试没有窗口，也不该发真实请求（现在网格会自己触发补页，
	// 这条路径不再只由用户滚动进入）。
	if a.Win == nil {
		return
	}
	provider, ok := providerFor(live.Platform(a.getPlatform()))
	if !ok {
		return
	}
	areaID := a.currentCategoryID()
	if areaID == "" {
		return
	}

	platform := a.getPlatform()
	key := a.feedKey()
	entryCursor := a.homeCursor
	a.setListLoadingMore(true)
	win := a.Win

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		chunk, err := fetchFeedChunk(ctx, provider, areaID, entryCursor, listPageSize)
		if win == nil {
			return
		}
		win.Update(func() {
			// 先复位：即使这一段属于已经切走的分区，也不能让「正在加载更多」
			// 的标记挂在新分区上，否则新列表再也续不了。
			a.setListLoadingMore(false)
			// 期间切了平台或分区：这一段属于旧列表，直接丢
			if platform != a.getPlatform() || a.feedKey() != key {
				return
			}
			if err != nil {
				// 保留 hasMore：下次滚动到底还能再试一次，不把列表卡死。
				// 自动补页要退避，否则失败回包触发的重建会每帧再发一次。
				a.noteTopUpFailure()
				return
			}
			// 结果由 mergeMoreChunk 记：旧代次（返回 false）的那一段不算数。
			a.mergeMoreChunk(key, entryCursor, chunk)
		})
	}()
}

// mergeMoreChunk 把新取到的一段合进首页列表。
//
// cursor 是发起请求时首页列表自己的位置（homeCursor）。期间首屏刷新（过期
// 缓存）或别的写者推进了列表，这一段就属于旧代次：直接丢，否则会 append 到
// 一份已经重置的列表上，把中间的房间永久跳过。
func (a *App) mergeMoreChunk(key string, cursor int, chunk live.Chunk) bool {
	if a.homeCursor != cursor {
		return false
	}
	// 上游翻页偶尔会返回重复房间，按房间号去重
	seen := make(map[string]bool, len(a.getRooms()))
	for _, s := range a.getRooms() {
		seen[s.RoomID] = true
	}
	added := make([]Streamer, 0, len(chunk.Rooms))
	for _, s := range convertRooms(chunk.Rooms) {
		if seen[s.RoomID] {
			continue
		}
		seen[s.RoomID] = true
		added = append(added, s)
	}

	// 一段全是已经有的房间：可能只是上游深页重复了上一段（抖音
	// 匿名列表实测有），也可能真的续到头了。第一次把 cursor 推进到
	// 这一段之后的位置再试，连续两次才判死——否则一次抖动就把列表提前关掉。
	if len(added) == 0 {
		misses := a.feedCache[key].misses + 1
		hasMore := chunk.HasMore && misses < 2
		a.setListHasMore(hasMore)
		a.homeCursor = chunk.Cursor
		a.writeFeedCache(key, feedEntry{
			rooms: a.getRooms(), cursor: chunk.Cursor, hasMore: hasMore,
			at: time.Now(), misses: misses,
		})
		a.noteChunkOutcome(chunk)
		return true
	}

	// 不设上限：一直追加到上游没有更多为止。
	// 数据本身很小（一条一两百字节），真正贵的是封面图，
	// 而列表是虚拟化的——不可见的卡片根本不会请求图片。
	rooms := append(a.getRooms(), added...)
	hasMore := chunk.HasMore
	a.setRooms(rooms)
	a.setListHasMore(hasMore)
	a.homeCursor = chunk.Cursor
	a.writeFeedCache(key, feedEntry{
		rooms: rooms, cursor: chunk.Cursor, hasMore: hasMore, at: time.Now(),
	})
	a.noteChunkOutcome(chunk)
	return true
}

// writeFeedCache 把一段写进首页/订阅页共用的列表缓存。
//
// 只往前推：两个列表各有自己的 cursor，订阅页可能已经把缓存续到更远。
// 落后的一边续上来时只刷新时间戳，不能把缓存回退成更短的列表——否则另一
// 边下次进来会看到一份缩短的列表。
func (a *App) writeFeedCache(key string, entry feedEntry) {
	if cached, ok := a.feedCache[key]; ok && entry.cursor < cached.cursor {
		cached.at = time.Now()
		a.feedCache[key] = cached
		return
	}
	a.feedCache[key] = entry
}

// 自动补页失败后的退避：3s、6s、12s、24s，封顶 30s。
const (
	topUpBackoffMin = 3 * time.Second
	topUpBackoffMax = 30 * time.Second
)

// noteTopUpFailure 记一次「加载更多」失败。
//
// 补页写在渲染路径里，失败回包会触发重建；没有退避就会每帧再发一次请求。
// 只影响自动补页，用户滚动触发的 EndReached 不受它约束。
func (a *App) noteTopUpFailure() {
	a.topUpFailures++
	// 移位数必须是正的：Go 里负移位直接 panic。这里靠 topUpFailures
	// 刚加过 1 才安全，说清楚，别让后来人把两行调换。
	shift := min(max(a.topUpFailures-1, 0), 4)
	d := min(topUpBackoffMin<<shift, topUpBackoffMax)
	a.topUpAfter = time.Now().Add(d)
}

func (a *App) noteTopUpSuccess() {
	a.topUpFailures = 0
	a.topUpAfter = time.Time{}
}

// noteChunkOutcome 按 Chunk 的契约记一次取数结果。
//
// Partial 表示这一段没取满、中途有失败：Rooms 照常使用，下一次从 Cursor 续，
// 但自动补页要退避一下——失败回包会触发重建，没有退避就是每帧再发一次请求。
func (a *App) noteChunkOutcome(chunk live.Chunk) {
	if chunk.Partial {
		a.noteTopUpFailure()
		return
	}
	a.noteTopUpSuccess()
}

func (a *App) topUpAllowed() bool {
	return a.topUpAfter.IsZero() || !time.Now().Before(a.topUpAfter)
}

// reloadRooms 在切换分区后按需重新拉列表。
func (a *App) reloadRooms() {
	if a.LiveMode {
		a.loadRooms()
	}
}

const (
	// listPageSize 是一次续取的条数，不是界面的「页」。列表是无限流，
	// 这个值只决定每次向平台要多少条。
	listPageSize = 40
	// prefetchCovers 是预取首屏时连带拉多少张封面。
	//
	// 取一整页：List 除了可见的那几行，还会多建几行（list.md 的
	// "the rows in view, and a few beyond"），窗口宽的时候六行就是三十多张。
	// 只备两三行的话，切过去第一帧会有几张卡空着封面，等下载回来才补上。
	prefetchCovers = listPageSize
	// feedTTL 是分区列表的缓存时间：60s 内切回同一个分区直接渲染缓存，
	// 不重新请求。
	feedTTL = 60 * time.Second
)

// feedEntry 是某个分区已经加载到的位置。
type feedEntry struct {
	rooms []Streamer
	// cursor 是已经消费到的上游位置（平台自己的 offset 单位）。列表是
	// 无限流，page 只是取数单位；cursor 才是续取的真值。
	cursor  int
	hasMore bool
	at      time.Time
	// misses 是连续「一段全是已有房间」的次数。上游深页偶尔会重复上一段
	// （抖音匿名列表实测有），一次就判死会把还能续的列表提前停掉。
	misses int
}

// feedKeyOf 唯一标识一个列表：平台 + 二级分区 id。
//
// 首页、预取、订阅页三条路都从这里算。它们曾经各拼各的（两段对三段），后果
// 不是报错，是预取永远命不中：切平台时该瞬时出现的列表照样闪一屏骨架，封面
// 与头像白取一遍，缓存里还留着一颗没人读的项。
//
// 用分区 id 而不是索引：订阅项只知道「哪个平台的哪个分区」，不知道它在分区树
// 里的位置。
func feedKeyOf(platform, areaID string) string { return platform + "|" + areaID }

// feedKey 是当前首页列表的缓存 key。
func (a *App) feedKey() string { return feedKeyOf(a.getPlatform(), a.currentCategoryID()) }

func convertGroups(groups []live.CategoryGroup) []CategoryGroup {
	out := make([]CategoryGroup, 0, len(groups))
	for _, g := range groups {
		names := make([]string, 0, len(g.Categories))
		ids := make([]string, 0, len(g.Categories))
		for _, c := range g.Categories {
			names = append(names, c.Name)
			ids = append(ids, c.ID)
		}
		out = append(out, CategoryGroup{
			ID:          g.ID,
			Name:        g.Name,
			Categories:  names,
			CategoryIDs: ids,
		})
	}
	return out
}

func convertRooms(rooms []live.Room) []Streamer {
	out := make([]Streamer, 0, len(rooms))
	for i, r := range rooms {
		out = append(out, Streamer{
			Platform:    string(r.Platform),
			RoomID:      r.RoomID,
			Name:        r.Nickname,
			Title:       r.Title,
			Category:    r.Area,
			Viewers:     int(r.Viewers),
			Live:        r.Live,
			Hue:         float32(i * 37 % 360),
			CoverURL:    r.Cover,
			AvatarURL:   r.Avatar,
			BackdropURL: r.Background,
		})
	}
	return out
}

// currentCategoryIDs 是当前一级分区下各二级分区的接口 id。
func (a *App) currentCategoryIDs() []string { return a.currentGroup().CategoryIDs }

// ---------------------------------------------------------------- 顶栏搜索

const (
	// searchDebounce 是搜索框的 220ms 防抖：
	// 连续输入只在停下来之后发一次请求。
	searchDebounce = 220 * time.Millisecond
	// searchTimeout 比列表请求短：搜索是前台交互，等不起 20 秒。
	searchTimeout = 12 * time.Second
)

// syncSearch 在查询词或平台变化时启动一次防抖搜索。
//
// view 每帧重建，所以用「已经发起的查询词」判断，只有真的变了才调度一次；
// 连续输入时更早的响应靠代次丢弃。
func (a *App) syncSearch() {
	q := strings.TrimSpace(a.getSearchQuery())
	platform := a.viewPlatform()
	if q == a.searchQuery && platform == a.searchPlatform {
		return
	}
	a.searchQuery, a.searchPlatform = q, platform
	a.setSearchHit(0)
	seq := a.searchSeq.Add(1)
	// 查询词或平台已经变了：上一份结果不属于这一次查询。这段窗口至少
	// 220ms 防抖加一次网络往返，留着旧结果时列表画的是上一个词的房间，
	// 按 Enter 打开的也是上一个词的首条命中。
	a.setSearchResults(nil)

	if q == "" {
		a.setSearchResults(nil)
		a.setSearchLoading(false)
		a.setSearchErr("")
		return
	}
	// 视图测试没有窗口：不发真实请求，也不留后台 goroutine。
	//
	// SearchErr 也要清：上一个查询词的错误文案挂在新词下面是明确的谎——
	// 用户会以为新词也失败了。这份状态在别的分支里都是"设或清"，只有
	// 这一条以前只清了 Loading。
	if a.Win == nil {
		a.setSearchLoading(false)
		a.setSearchErr("")
		return
	}
	provider, ok := providerFor(live.Platform(platform))
	if !ok {
		a.setSearchResults(nil)
		a.setSearchLoading(false)
		a.setSearchErr("该平台暂未接入搜索")
		return
	}
	a.setSearchLoading(true)
	a.setSearchErr("")
	win := a.Win

	go func() {
		time.Sleep(searchDebounce)
		if a.searchSeq.Load() != seq {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), searchTimeout)
		defer cancel()
		rooms, err := provider.Search(ctx, q)
		if win == nil {
			return
		}
		win.Update(func() {
			if a.searchSeq.Load() != seq {
				return
			}
			a.setSearchLoading(false)
			if err != nil {
				a.setSearchResults(nil)
				a.setSearchErr(searchErrorText(err))
				return
			}
			a.setSearchResults(convertRooms(rooms))
		})
	}()
}

// searchErrorText 是给用户看的失败文案：风控、需要登录各自单独说，
// 不要把 HTTP 状态码和上游报文直接甩到浮层上。
func searchErrorText(err error) string {
	if live.IsBlocked(err) {
		return "请求过于频繁，请稍后再试"
	}
	if errors.Is(err, live.ErrAuth) {
		return "这个平台要登录才能搜，先去登录"
	}
	return "搜索失败：" + err.Error()
}

// ---------------------------------------------------------------- 订阅页

// subFeedKey 是订阅项对应列表的缓存 key：同一平台同一分区就是同一条列表，
// 和首页命中同一份缓存。
func subFeedKey(sub Subscription) string { return feedKeyOf(sub.PlatformID, sub.CategoryID) }

// subResolveRetry 是「缺分区 id」的订阅回填失败后隔多久再试。
//
// 回填由 ensureSubFeed 在渲染路径上触发，每帧都会跑；没有冷却就是每帧一条
// Categories 请求。上游挂了时每帧撞墙也没有意义——30s 一次，直到成功。
const subResolveRetry = 30 * time.Second

// subResolveKey 是回填去重的身份串：平台 + 一级分组 + 二级分区名。
//
// 不能用下标：订阅列表会增删重排，同一条订阅换了个位置仍是同一条。
func subResolveKey(s Subscription) string { return s.PlatformID + "|" + s.Group + "|" + s.Name }

// ensureSubFeed 在当前选中的订阅变化时拉第一页。
//
// 订阅页的平台和分区可以跟首页完全不同，所以它有一套自己的列表状态，
// 但缓存跟首页共用 feedCache——同一个分区在哪边看都是同一份数据。
//
// 新鲜度规则和首页 loadRooms 一致：同一项 60s 后重进也复核，不再让
// subKey 永久挡住。
func (a *App) ensureSubFeed() {
	if !a.LiveMode || len(a.getSubs()) == 0 {
		return
	}
	chips := a.subChips()
	if a.getSubIndex() < 0 || a.getSubIndex() >= len(chips) {
		return
	}
	// 一枚 chip 可能挂着好几家平台，房间列表只显示当前选中的那一家的
	sub := a.activeSub(chips[a.getSubIndex()])
	if sub.CategoryID == "" {
		// 旧版本存下来的订阅没有分区 id：先按名字回填。
		//
		// 这个函数在渲染路径上每帧都会跑，而 resolveSubID 自己没有在途去重：
		// 不在这里记账，一条缺分区 id 的旧订阅就是每帧一次 Categories 请求。
		// 发起时把「下次可再试」记成 now+subResolveRetry，在途和刚失败都算
		// 在这段冷却里；失败就一直按这个节奏退避，不是每帧重试。
		key := subResolveKey(sub)
		if a.subResolve == nil {
			a.subResolve = map[string]time.Time{}
		}
		if next, tried := a.subResolve[key]; tried && time.Now().Before(next) {
			return
		}
		i := a.subIndex(sub)
		if i < 0 {
			return
		}
		a.subResolve[key] = time.Now().Add(subResolveRetry)
		a.resolveSubID(i)
		return
	}
	key := subFeedKey(sub)
	same := key == a.subKey
	cached, hit := a.feedCache[key]
	if same && hit && time.Since(cached.at) < feedTTL {
		return
	}
	if same && a.subFetching {
		return
	}
	a.subKey = key
	a.subSeq++
	// 新代次作废旧请求：旧回包不会再清 subFetching，旧标记要当场抹掉，
	// 否则它挂在新的这一项上，下次过期刷新会被当成在途而直接跳过。
	a.subFetching = false
	seq := a.subSeq
	a.subCursor = 0
	a.setSubLoadingMore(false)

	if _, ok := providerFor(live.Platform(sub.PlatformID)); !ok {
		a.setSubRooms(nil)
		a.setSubHasMore(false)
		a.setSubLoading(false)
		a.setSubErr("该平台暂未接入")
		return
	}

	if hit {
		a.setSubRooms(cached.rooms)
		a.setSubHasMore(cached.hasMore)
		a.setSubLoading(false)
		a.setSubErr("")
		a.subCursor = cached.cursor
		if !same && time.Since(cached.at) < feedTTL {
			return
		}
	} else {
		a.setSubRooms(nil)
		a.setSubHasMore(false)
		a.setSubLoading(true)
		a.setSubErr("")
	}
	a.fetchSubChunk(sub.PlatformID, sub.CategoryID, key, seq, 0)
}

// fetchSubChunk 从 cursor 往后取订阅列表的一段；cursor 0 是首屏重置。
func (a *App) fetchSubChunk(platform, areaID, key string, seq, cursor int) {
	win := a.Win
	if win == nil {
		return // 视图测试没有窗口，也不该发真实请求
	}
	provider, ok := providerFor(live.Platform(platform))
	if !ok {
		return
	}
	if cursor == 0 {
		a.subFetching = true
	}
	// 首屏刷新（cursor 0）期间「加载更多」可能已经把列表往前推了。那一份
	// 首屏属于旧代次：换上去会把列表从 120 条打回 40 条，而缓存里记的还是
	// 更远的 cursor，界面和缓存两份真相。发请求时记下位置，回包时比一次。
	// 和首页 loadRooms 同一条判据。
	startCursor := a.subCursor
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		chunk, err := fetchFeedChunk(ctx, provider, areaID, cursor, listPageSize)
		a.scheduleOnMain(win, func() {
			if seq != a.subSeq {
				return
			}
			if cursor == 0 {
				a.subFetching = false
			}
			a.setSubLoading(false)
			a.setSubLoadingMore(false)
			// 首屏刷新会把列表重置到 cursor 0；在途的旧 cursor 属于旧代次，
			// 不能再接到新列表后面（会把中间一段跳过）。
			if !a.subCursorAppendAllowed(cursor) {
				return
			}
			if err != nil {
				a.noteTopUpFailure()
				if cursor == 0 {
					a.setSubErr("直播间加载失败：" + err.Error())
				}
				return
			}
			a.applySubChunk(key, cursor, startCursor, chunk)
		})
	}()
}

// applySubChunk 把订阅列表的一段合进去。
//
// cursor 是发起请求时的位置：0 是首屏重置，其余按房间号去重后接在后面。
// 部分结果照常使用（Chunk 契约），共享缓存只往前写：订阅列表从 cursor 0
// 重新拉时，不能把首页已经续到的更长列表覆盖成短的那一份。
// startCursor 只在 cursor==0（首屏重置）时用得上：它是**发起请求时**列表的
// 位置。期间补页已经把这页推远了的话，这一份首屏属于旧代次，换上去会把订阅
// 列表从 120 条打回 40 条。
//
// 守卫在函数里面，不在调用点——和 applyFirstChunk 同一个理由。
func (a *App) applySubChunk(key string, cursor, startCursor int, chunk live.Chunk) bool {
	if cursor == 0 && a.subCursor != startCursor {
		return false
	}
	a.setSubErr("")
	rooms := convertRooms(chunk.Rooms)
	if cursor == 0 {
		a.setSubRooms(rooms)
	} else {
		// 上游续取会返回重复房间，按房间号去重
		seen := make(map[string]bool, len(a.getSubRooms()))
		for _, s := range a.getSubRooms() {
			seen[s.RoomID] = true
		}
		for _, s := range rooms {
			if seen[s.RoomID] {
				continue
			}
			seen[s.RoomID] = true
			a.setSubRooms(append(a.getSubRooms(), s))
		}
	}
	a.setSubHasMore(chunk.HasMore)
	a.subCursor = chunk.Cursor
	a.writeFeedCache(key, feedEntry{
		rooms: a.getSubRooms(), cursor: chunk.Cursor, hasMore: chunk.HasMore,
		// misses 是首页「这一段是不是全是重复房间」的连续计数（两次才判死）。
		// 订阅页也写同一份缓存，不带上的话会把首页的计数清零，一条上游深页
		// 重复的段之后就再判不出来，列表只能靠别的信号收尾。
		misses: a.feedCache[key].misses,
		at:     time.Now(),
	})
	a.noteChunkOutcome(chunk)
	return true
}

// retrySubFeed 重发当前订阅项的第一页。
//
// ensureSubFeed 用 subKey 记住「这一项已经发起过」，首屏失败后不会自己
// 再发第二次；所以重试不能只清 SubErr，必须亲手把第一页再发一遍并推进
// 代次，让在途的旧响应作废。成功后 fetchSubChunk 会清掉 SubErr。
func (a *App) retrySubFeed() {
	a.setSubErr("")
	// 视图测试没有窗口：只清错误，不发真实请求，也不留后台 goroutine。
	if a.Win == nil || !a.LiveMode {
		return
	}
	chips := a.subChips()
	if a.getSubIndex() < 0 || a.getSubIndex() >= len(chips) {
		return
	}
	sub := a.activeSub(chips[a.getSubIndex()])
	if sub.CategoryID == "" {
		return
	}
	if _, ok := providerFor(live.Platform(sub.PlatformID)); !ok {
		a.setSubErr("该平台暂未接入")
		return
	}
	key := subFeedKey(sub)
	a.subKey = key
	a.subSeq++
	a.subCursor = 0
	a.setSubLoading(true)
	a.setSubLoadingMore(false)
	a.fetchSubChunk(sub.PlatformID, sub.CategoryID, key, a.subSeq, 0)
}

// loadMoreSubRooms 是订阅页的触底预取。
func (a *App) loadMoreSubRooms() {
	if !a.LiveMode || a.getSubLoading() || a.getSubLoadingMore() || !a.getSubHasMore() {
		return
	}
	// 视图测试没有窗口：不能先置位 SubLoadingMore 再让 fetchSubChunk 直接
	// 返回，那会把「正在加载更多」永久挂住。
	if a.Win == nil {
		return
	}
	chips := a.subChips()
	if a.getSubIndex() < 0 || a.getSubIndex() >= len(chips) {
		return
	}
	sub := a.activeSub(chips[a.getSubIndex()])
	if sub.CategoryID == "" {
		return
	}
	key := subFeedKey(sub)
	a.setSubLoadingMore(true)
	a.fetchSubChunk(sub.PlatformID, sub.CategoryID, key, a.subSeq, a.subFetchCursor())
}

// subFetchCursor 是订阅列表自己的续取位置。
//
// 不能读 feedCache 的 cursor：那个 cursor 首页和订阅页共用，首页续过之后
// 订阅页会从中间某处开始，把它没取到的一段整段跳过。
func (a *App) subFetchCursor() int { return a.subCursor }

// subCursorAppendAllowed 报告这一段能不能接在当前订阅列表后面。
//
// 首屏刷新（cursor 0）随时可以重置；其余只有正好接在 subCursor 后面才算数。
// 在途的旧代次响应晚到时，列表已经被重置，直接丢。
func (a *App) subCursorAppendAllowed(cursor int) bool {
	return cursor == 0 || a.subCursor == cursor
}

// resolveSubID 给没有分区 id 的旧订阅回填 id：
// 拿该平台的二级分区表按「一级分组名 + 二级分区名」反查，命中就写回去。
func (a *App) resolveSubID(i int) {
	if i < 0 || i >= len(a.getSubs()) || a.Win == nil {
		return
	}
	sub := a.getSubs()[i]
	provider, ok := providerFor(live.Platform(sub.PlatformID))
	if !ok {
		return
	}
	win := a.Win
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		groups, err := provider.Categories(ctx)
		if err != nil {
			return
		}
		id := ""
		for _, g := range groups {
			if g.Name != sub.Group {
				continue
			}
			for _, c := range g.Categories {
				if c.Name == sub.Name {
					id = c.ID
					break
				}
			}
		}
		if id == "" {
			return
		}
		win.Update(func() {
			// 期间用户可能已经删掉或重排了订阅，按内容再确认一次
			if i >= len(a.getSubs()) {
				return
			}
			if a.getSubs()[i].PlatformID != sub.PlatformID || a.getSubs()[i].Name != sub.Name {
				return
			}
			if a.getSubs()[i].CategoryID == "" {
				next := slices.Clone(a.getSubs())
				next[i].CategoryID = id
				a.setSubs(next)
				a.markDirty()
			}
		})
	}()
}

// currentCategoryID 是当前选中的二级分区 id（真实数据模式下用于请求列表）。
func (a *App) currentCategoryID() string {
	ids := a.currentCategoryIDs()
	if a.getCategoryIndex() < 0 || a.getCategoryIndex() >= len(ids) {
		return ""
	}
	return ids[a.getCategoryIndex()]
}
