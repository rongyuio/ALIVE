package ui

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"alive/internal/live"
)

// roomsN 造 n 个房间，房间号从 base 起。
func roomsN(base, n int) []live.Room {
	out := make([]live.Room, 0, n)
	for i := range n {
		out = append(out, live.Room{
			Platform: live.Bilibili, RoomID: fmt.Sprint(base + i),
			Nickname: fmt.Sprintf("r%d", base+i), Title: "t",
		})
	}
	return out
}

// 首页的首屏刷新不能把「加载更多」已经取回来的那一段打回去。
//
// 场景很日常：滚到底部时缓存刚好过期（feedTTL 60s）——补页和首屏刷新同时
// 在飞。补页先回（列表 40 → 120），首屏后回（只有 40 条、cursor 40）。
// 旧代码无条件换上去，列表被打回 40 条，而 feedCache 里记的是 120 条的
// cursor：界面和缓存两份真相，中间 80 条要等下次全量重取才回得来。
//
// 守卫在 applyFirstChunk **里面**，不在调用点——所以这条测试直接调它，
// 验的就是那条不变量本身，不依赖某个调用者记得先判一次。
func TestHomeFirstChunkRespectsTopUp(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setPlatform("bilibili")

	// 刷新发起时列表停在 40。
	a.setRooms(convertRooms(roomsN(0, 40)))
	a.homeCursor = 40
	startCursor := a.homeCursor

	// 补页先回：把列表推到 120。
	if !a.mergeMoreChunk(a.feedKey(), 40, live.Chunk{
		Rooms: roomsN(40, 80), Cursor: 120, HasMore: true,
	}) {
		t.Fatal("前提不成立：补页被判成旧代次")
	}
	if len(a.getRooms()) != 120 || a.homeCursor != 120 {
		t.Fatalf("前提不成立：补页后应有 120 条，实际 %d 条、cursor %d", len(a.getRooms()), a.homeCursor)
	}

	// 首屏后回：必须被判过期，列表不能被缩短。
	applied := a.applyFirstChunk(a.feedKey(), startCursor,
		live.Chunk{Rooms: roomsN(0, 40), Cursor: 40, HasMore: true})
	if applied {
		t.Fatal("首屏回包被判成仍然有效")
	}
	if len(a.getRooms()) != 120 {
		t.Fatalf("列表从 120 条被打回 %d 条：补页结果被整段丢弃", len(a.getRooms()))
	}
	if a.homeCursor != 120 {
		t.Fatalf("homeCursor 从 120 退回 %d：和 feedCache 的 cursor 对不上", a.homeCursor)
	}
}

// 没有补页插入时，首屏刷新必须正常生效（别把守卫写成永远拒绝）。
func TestHomeFirstChunkAppliesWhenUntouched(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setPlatform("bilibili")
	a.setRooms(convertRooms(roomsN(0, 40)))
	a.homeCursor = 40
	startCursor := a.homeCursor

	if !a.applyFirstChunk(a.feedKey(), startCursor,
		live.Chunk{Rooms: roomsN(0, 40), Cursor: 40, HasMore: true}) {
		t.Fatal("列表没动过，首屏却被判过期")
	}
	if len(a.getRooms()) != 40 {
		t.Fatalf("首屏没应用：%d 条", len(a.getRooms()))
	}
}

// 订阅页同一条不变量。
func TestSubFirstChunkRespectsTopUp(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setPlatform("bilibili")

	a.setSubRooms(convertRooms(roomsN(0, 40)))
	a.subCursor = 40
	startCursor := a.subCursor

	// 补页先回：接到 120。
	a.applySubChunk("k", 40, startCursor,
		live.Chunk{Rooms: roomsN(40, 80), Cursor: 120, HasMore: true})
	if len(a.getSubRooms()) != 120 || a.subCursor != 120 {
		t.Fatalf("前提不成立：订阅补页后应有 120 条，实际 %d 条、cursor %d",
			len(a.getSubRooms()), a.subCursor)
	}

	// 首屏后回：必须被判过期。
	applied := a.applySubChunk("k", 0, startCursor,
		live.Chunk{Rooms: roomsN(0, 40), Cursor: 40, HasMore: true})
	if applied {
		t.Fatal("订阅首屏回包被判成仍然有效")
	}
	if len(a.getSubRooms()) != 120 {
		t.Fatalf("订阅列表从 120 条被打回 %d 条", len(a.getSubRooms()))
	}
}

// 过期缓存要先渲染出来：切回看过的分区是瞬时的，不闪骨架。
func TestStaleCacheRendersBeforeRefresh(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setPlatform("bilibili")
	// loadRooms 要有 areaID 才会往下走：铺一个最小分区。
	a.setGroups([]CategoryGroup{{Name: "网游", Categories: []string{"英雄联盟"}, CategoryIDs: []string{"1"}}})
	key := a.feedKey()
	cached := convertRooms(roomsN(0, 40))
	a.feedCache[key] = feedEntry{
		rooms: cached, cursor: 40, hasMore: true,
		at: time.Now().Add(-2 * feedTTL),
	}
	// Win 是 nil：loadRooms 的 goroutine 会立刻返回，只留下"渲染缓存"这一半。
	a.loadRooms()
	if len(a.getRooms()) != 40 {
		t.Fatalf("过期缓存没有先渲染：列表 %d 条", len(a.getRooms()))
	}
	if a.getListLoading() {
		t.Error("有缓存时不该显示骨架")
	}
}

// 自动补页的退避不能靠"刚加过 1"来保证移位是正的。
//
// Go 里负移位直接 panic。原来的写法 topUpFailures-1 在它被写成 0 的路径上
// 就会炸；这里把边界钉住。
func TestTopUpBackoffNeverShiftsNegative(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("退避计算 panic 了：%v", r)
		}
	}()
	a := newApp()
	// 直接算若干次，覆盖 0 / 1 / 溢出到封顶
	for range 12 {
		a.noteTopUpFailure()
	}
	if a.topUpFailures != 12 {
		t.Fatalf("失败计数 %d", a.topUpFailures)
	}
	// 封顶：无论多少次都不超过 30s
	if d := time.Until(a.topUpAfter); d > topUpBackoffMax+time.Second {
		t.Errorf("退避 %v 超过封顶 %v", d, topUpBackoffMax)
	}
}

// 首页、预取、订阅页必须算在同一个 key 空间里。
//
// 三条路曾经各拼各的：feedKey 两段，预取与 subFeedKey 三段（末尾 -1）。两段
// 对三段永远不相等，于是 prefetchFirstPage 写进去的项没人读——切平台时该瞬时
// 出现的列表照样闪一屏骨架，封面预取白做，feedCache 里每平台留一颗孤儿项。
func TestFeedKeyIsOneKeySpace(t *testing.T) {
	a := newApp()
	a.setPlatform("douyu")
	a.setGroups([]CategoryGroup{{
		Name: "网游", Categories: []string{"英雄联盟"}, CategoryIDs: []string{"1"},
	}})
	a.setCategoryIndex(0)

	home := a.feedKey()
	prefetch := feedKeyOf("douyu", "1")
	sub := subFeedKey(Subscription{PlatformID: "douyu", CategoryID: "1"})

	if home != prefetch || home != sub {
		t.Fatalf("同一个列表算出了三个 key：首页 %q、预取 %q、订阅 %q", home, prefetch, sub)
	}
}

// 缓存热着的时候，点平台 tab 必须**当场**换过去。
//
// platformSwitchReady 曾经自己拼了一份三段键（末尾 -1），而 prefetchFirstPage
// 和 feedKey 写的是两段：两套键永不相交，每个预热好的平台都被判成「首屏还没
// 到位」，点了 tab 要干等 14×50ms 的看门狗才换内容。判据只看用户看得见的那
// 件事：点下去的那一帧平台已经换了。
func TestPlatformSwitchUsesWarmCache(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setPlatform("douyu")
	a.GroupsByPlatform["douyin"] = []CategoryGroup{{
		Name: "网游", Categories: []string{"英雄联盟"}, CategoryIDs: []string{"1"},
	}}
	// 预取写进去的就是这一份：feedKeyOf(平台, 第一个二级分区)。
	a.feedCache[feedKeyOf("douyin", "1")] = feedEntry{
		rooms: convertRooms(roomsN(0, 12)), cursor: 12, hasMore: true, at: time.Now(),
	}

	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	if err := tt.Click("抖音"); err != nil {
		t.Fatalf("点不到抖音 tab：%v", err)
	}
	// 看门狗只在「这一帧切不过去」时才走一格：计数非零就说明用户点完还
	// 得干等一个轮询周期，而不是当场换内容。
	if a.pendingTries != 0 {
		t.Fatalf("缓存热着还轮询了 %d 次看门狗才换，用户白等 %v",
			a.pendingTries, time.Duration(a.pendingTries)*platformSwitchPoll)
	}
	if a.getPlatform() != "douyin" {
		t.Fatalf("点了抖音 tab，平台还是 %q", a.getPlatform())
	}
	if len(a.getRooms()) != 12 {
		t.Fatalf("切过去没接上缓存里的首屏：%d 条", len(a.getRooms()))
	}
}

// 列表滚到深处之后变短，不能拿上一帧的可见范围去索引。
//
// 关注列表从几百条刷回第一屏时，可见范围还停在靠后的行号上，`list[first]`
// 就越界，而框架的帧循环没有 recover，这一下是整个进程崩掉。1.0 的可见范围
// 住在列表自己手里、按行身份对齐，换代时整棵子树重来；这条钉的是后果：
// 滚深处再换一份短列表，不许 panic。
func TestGridSurvivesListShrinkingUnderView(t *testing.T) {
	a := newApp()
	list := convertRooms(roomsN(0, 400))
	gen := ui.NewSignal(0)
	tt := ui.NewTesterWith(func() {
		ui.DynamicOn(gen.Get, func(int) {
			a.grid(func() []Streamer { return list }, nil)
		})
	}, 900, 600, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})

	// 先滚到深处，让可见范围落在靠后的行号上。
	tt.Wheel(ui.Point{X: 450, Y: 400}, 0, 12000, false, 0)

	// 列表变短：上一帧的可见范围落在新长度之外。
	list = convertRooms(roomsN(0, 6))
	gen.Set(1)
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("列表变短后重建网格 panic 了（新长度 %d）：%v", len(list), r)
			}
		}()
		tt.Frame()
	}()
}

// 首屏回包晚于建视图时，网格必须自己长出来。
//
// 首页曾经空到底：gridBody 在建视图那一帧把 feed() 与三个加载态读成快照，
// ui.List 拿到的是一份当场算好的 []gridRow。首屏回包落地时网格早已建完，
// 那一份空列表和「加载中什么都不画」的分支一起冻在屏幕上。
func TestGridFollowsListArrivingAfterBuild(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setListLoading(true)
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()
	// 加载中只留页面底色，不画骨架、也不画空态。
	if tt.HasText("这里还没有直播间") {
		t.Fatal("首屏还没回来就先画了空态")
	}

	// 回包落地：列表从空变成 12 条。
	a.setListLoading(false)
	a.setRooms(convertRooms(roomsN(0, 12)))
	tt.Frame()
	tt.Frame()
	if !tt.HasText("r0") {
		t.Fatalf("房间到了，网格还是空的，可见文本：%q", tt.Texts())
	}
	if tt.HasText("这里还没有直播间") {
		t.Fatal("有房间的时候还挂着空态")
	}
}

// 取完了还是空：网格从「什么都不画」换成空态。这一步同样只能在视图建好
// 之后发生——空态与留白是两档，靠的是同一份加载态。
func TestGridShowsEmptyStateWhenListSettlesEmpty(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setListLoading(true)
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()

	a.setListLoading(false)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("这里还没有直播间") {
		t.Fatalf("列表取完是空的，没画空态，可见文本：%q", tt.Texts())
	}
}

// 网格末尾的页脚要在，而且三态跟着列表状态走。
//
// 迁移中页脚整行被当成死代码删了：首页没有它，就少了「已显示最近 N 条 /
// 继续下滑加载更多 / 正在加载更多…」这一档反馈。
func TestGridShowsFooterWithListState(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setRooms(convertRooms(roomsN(0, 12)))
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()
	tt.Frame()
	if !tt.HasText("已显示最近 12 条") {
		t.Fatalf("网格底部没有页脚，可见文本：%q", tt.Texts())
	}

	// 还有下一页：同一行换成提示。
	a.setListHasMore(true)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("继续下滑加载更多") {
		t.Fatalf("有下一页时页脚没换成提示，可见文本：%q", tt.Texts())
	}
}

// 顶栏只在平台页摆搜索入口：切到关注页要收起来，切回来要回来。
//
// 顶栏建一次不再每帧重建，searchAvailable() 却在建视图那帧读成布尔的话，
// 从首页切关注页后那颗放大镜会一直挂在顶栏上（升级前每帧重建不会）。
func TestNavbarSearchFollowsTab(t *testing.T) {
	a := newApp()
	a.setPlatform("douyu")
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()
	if _, ok := tt.Find("搜索"); !ok {
		t.Fatal("首页顶栏没有搜索入口")
	}
	if err := tt.Click("关注"); err != nil {
		t.Fatalf("点不到关注 tab：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("搜索"); ok {
		t.Fatal("关注页还挂着搜索入口")
	}
	if err := tt.Click("斗鱼"); err != nil {
		t.Fatalf("点不到斗鱼 tab：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("搜索"); !ok {
		t.Fatal("回到首页后搜索入口没回来")
	}
}

// recordingFeed 是订阅列表的假数据源：记下被要过几次，回一份固定的首屏。
type recordingFeed struct {
	stubProvider
	calls atomic.Int32
}

func (p *recordingFeed) Rooms(context.Context, string, int, int) (live.Page, error) {
	p.calls.Add(1)
	return live.Page{Rooms: roomsN(100, 40), HasMore: false}, nil
}

// 进入订阅分区时要按 feedCache 的 TTL 复核：过期就刷新首屏。
//
// 旧实现用 subKey 做永久闩，同一 chip 重进永远走不到过期检查，列表停在
// 上一次看到的那一份。
func TestEnteringSubsRefreshesStaleFeed(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setSubs([]Subscription{{PlatformID: "bilibili", Platform: "B站", Group: "手游", Name: "鸣潮", CategoryID: "1"}})
	a.setSubIndex(0)
	a.setFollowsSection(followsSectionStreamers)

	key := subFeedKey(a.getSubs()[0])
	old := convertRooms(roomsN(0, 40))
	a.setSubRooms(old)
	a.subKey = key
	a.subCursor = 40
	a.feedCache[key] = feedEntry{
		rooms: old, cursor: 40, hasMore: true,
		at: time.Now().Add(-2 * feedTTL),
	}

	probe := &recordingFeed{}
	origProvider := providerFor
	providerFor = func(live.Platform) (live.Provider, bool) { return probe, true }
	t.Cleanup(func() { providerFor = origProvider })

	origWin := a.Win
	a.Win = new(mygo.Window)
	t.Cleanup(func() { a.Win = origWin })

	done := make(chan struct{}, 4)
	origRun := a.runOnMain
	a.runOnMain = func(_ *mygo.Window, fn func()) bool {
		fn()
		done <- struct{}{}
		return true
	}
	t.Cleanup(func() { a.runOnMain = origRun })

	t.Cleanup(func() {
		if a.stateTimer != nil {
			a.stateTimer.Stop()
		}
	})

	a.selectFollowsSection(followsSectionSubs)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("进入订阅分区没有刷新过期的订阅列表")
	}

	if got := probe.calls.Load(); got != 1 {
		t.Fatalf("provider 被调 %d 次，应为 1", got)
	}
	got := a.getSubRooms()
	if len(got) == 0 || got[0].RoomID != roomsN(100, 40)[0].RoomID {
		t.Fatalf("订阅列表没有刷新成新房间：%+v", got)
	}
	if a.subFetching {
		t.Error("首屏回包后 subFetching 没有清掉")
	}
}

// 路由回到关注页也要复核订阅列表：页面可能被复用，内容层的 DynamicOn
// 不会重跑，只有 FollowsEntered 这条边沿能补上。
func TestFollowsEnteredRefreshesStaleSubsFeed(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setSubs([]Subscription{{PlatformID: "bilibili", Platform: "B站", Group: "手游", Name: "鸣潮", CategoryID: "1"}})
	a.setSubIndex(0)
	a.setFollowsSection(followsSectionSubs)
	a.setFollows([]FollowRecord(nil))

	key := subFeedKey(a.getSubs()[0])
	old := convertRooms(roomsN(0, 40))
	a.setSubRooms(old)
	a.subKey = key
	a.subCursor = 40
	a.feedCache[key] = feedEntry{
		rooms: old, cursor: 40, hasMore: true,
		at: time.Now().Add(-2 * feedTTL),
	}

	probe := &recordingFeed{}
	origProvider := providerFor
	providerFor = func(live.Platform) (live.Provider, bool) { return probe, true }
	t.Cleanup(func() { providerFor = origProvider })

	origWin := a.Win
	a.Win = new(mygo.Window)
	t.Cleanup(func() { a.Win = origWin })

	done := make(chan struct{}, 4)
	origRun := a.runOnMain
	a.runOnMain = func(_ *mygo.Window, fn func()) bool {
		fn()
		done <- struct{}{}
		return true
	}
	t.Cleanup(func() { a.runOnMain = origRun })

	t.Cleanup(func() {
		if a.stateTimer != nil {
			a.stateTimer.Stop()
		}
	})

	a.FollowsEntered()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("FollowsEntered 没有刷新过期的订阅列表")
	}

	if got := probe.calls.Load(); got != 1 {
		t.Fatalf("provider 被调 %d 次，应为 1", got)
	}
	got := a.getSubRooms()
	if len(got) == 0 || got[0].RoomID != roomsN(100, 40)[0].RoomID {
		t.Fatalf("订阅列表没有刷新成新房间：%+v", got)
	}
	if a.subFetching {
		t.Error("首屏回包后 subFetching 没有清掉")
	}
}

// 旧订阅回填 CategoryID 后内容层身份必须变，否则 DynamicOn 不重跑，
// 列表一直是空的。
func TestFollowsFeedKeyChangesOnCategoryBackfill(t *testing.T) {
	a := newApp()
	a.setFollowsSection(followsSectionSubs)
	a.setSubs([]Subscription{{PlatformID: "bilibili", Platform: "B站", Group: "手游", Name: "鸣潮"}})
	before := a.followsFeedKeyNow().chip
	a.setSubs([]Subscription{{PlatformID: "bilibili", Platform: "B站", Group: "手游", Name: "鸣潮", CategoryID: "1"}})
	after := a.followsFeedKeyNow().chip
	if before == "" || after == "" {
		t.Fatalf("内容层身份为空：回填前 %q、回填后 %q", before, after)
	}
	if before == after {
		t.Fatalf("回填 CategoryID 后内容层身份没变：%q", after)
	}
}

// gatedFeed 的第一项请求卡在 release 上，第二项立刻回；用来构造
// 「旧代次首屏还在路上时切到一项新鲜缓存」的时序。
type gatedFeed struct {
	stubProvider
	aStarted chan struct{}
	release  chan struct{}
	bCalls   atomic.Int32
}

func (p *gatedFeed) Rooms(ctx context.Context, areaID string, _, _ int) (live.Page, error) {
	if areaID == "1" {
		close(p.aStarted)
		select {
		case <-p.release:
		case <-ctx.Done():
			return live.Page{}, ctx.Err()
		}
		return live.Page{Rooms: roomsN(200, 40)}, nil
	}
	p.bCalls.Add(1)
	return live.Page{Rooms: roomsN(300, 40)}, nil
}

// 旧代次的首屏被切走作废后，不能把 subFetching 留在新的一项上：
// 那份旧回包按序号被丢弃、不会清标记，留下的话新一项的过期刷新会被
// 「在途」挡住，永远不发请求。
func TestSupersededSubFirstPageDoesNotBlockLaterRefresh(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setSubs([]Subscription{
		{PlatformID: "bilibili", Platform: "B站", Group: "手游", Name: "鸣潮", CategoryID: "1"},
		{PlatformID: "bilibili", Platform: "B站", Group: "手游", Name: "原神", CategoryID: "2"},
	})
	a.setSubIndex(0)
	a.setFollowsSection(followsSectionStreamers)

	keyB := subFeedKey(a.getSubs()[1])
	oldB := convertRooms(roomsN(10, 40))
	a.feedCache[keyB] = feedEntry{rooms: oldB, cursor: 40, hasMore: false, at: time.Now()}

	probe := &gatedFeed{aStarted: make(chan struct{}), release: make(chan struct{})}
	origProvider := providerFor
	providerFor = func(live.Platform) (live.Provider, bool) { return probe, true }
	t.Cleanup(func() { providerFor = origProvider })

	origWin := a.Win
	a.Win = new(mygo.Window)
	t.Cleanup(func() { a.Win = origWin })

	done := make(chan struct{}, 4)
	origRun := a.runOnMain
	a.runOnMain = func(_ *mygo.Window, fn func()) bool {
		fn()
		done <- struct{}{}
		return true
	}
	t.Cleanup(func() { a.runOnMain = origRun })
	t.Cleanup(func() {
		if a.stateTimer != nil {
			a.stateTimer.Stop()
		}
	})

	// 进第一项：首屏在途。
	a.selectFollowsSection(followsSectionSubs)
	<-probe.aStarted

	// 切到第二项，命中新鲜缓存，不请求。
	a.setSubIndex(1)
	a.ensureSubFeed()

	// 第一项的回包这时才回来：序号不匹配，被丢弃。
	close(probe.release)
	<-done

	// 第二项缓存过期后重进：必须能发请求，不能被旧的 subFetching 挡住。
	entry := a.feedCache[keyB]
	entry.at = time.Now().Add(-2 * feedTTL)
	a.feedCache[keyB] = entry
	a.ensureSubFeed()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("旧代次的 subFetching 没清，第二项过期后没有刷新")
	}
	if got := probe.bCalls.Load(); got != 1 {
		t.Fatalf("第二项 provider 被调 %d 次，应为 1", got)
	}
	got := a.getSubRooms()
	if len(got) == 0 || got[0].RoomID != roomsN(300, 40)[0].RoomID {
		t.Fatalf("第二项没刷成新房间：%+v", got)
	}
	if a.subFetching {
		t.Error("第二项首屏回包后 subFetching 没有清掉")
	}
}
