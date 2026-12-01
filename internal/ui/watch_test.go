package ui

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/rs/zerolog"

	"alive/internal/diag"
	"alive/internal/live"
	"alive/internal/playback"
	"alive/internal/theme"
	"alive/internal/watch"
)

// 焦点那一间的「重新加载」必须归媒体层，不管它在不在全尺寸视图里。
//
// 原来按 `s == a.focus && a.fullSize()` 分流：焦点收进岛（后台收听）时
// fullSize() 为假，落到墙路径，watchOpenSession 再开一枚引擎，而
// acceptWallEngine 里 attachPlayer 只是 `s.player = p`——旧引擎不关。同一间房
// 两个引擎，媒体层的 m.ctx 还描述着上一轮。
func TestWatchReloadOwnedByMediaRegardlessOfFullSize(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲"}
	s := &roomSession{key: watchKey(room), room: room}
	other := &roomSession{key: watchKey(Streamer{Platform: "bilibili", RoomID: "9"})}
	a.watch.init()
	a.focus = s

	// 播放页上（fullSize 为真）：归媒体层。
	a.Router = ui.NewRouter(routePlayer)
	if !a.watchReloadBelongsToMedia(s) {
		t.Fatal("播放页上的焦点不归媒体层")
	}

	// **收进岛**（不在播放页，fullSize 为假）：仍然归媒体层。
	// 这一条是修复的核心——旧实现在这里返回假，转去墙路径开第二个引擎。
	a.Router = ui.NewRouter(routeFollows)
	if a.fullSize() {
		t.Fatal("前提不成立：此时 fullSize 应为假")
	}
	if !a.watchReloadBelongsToMedia(s) {
		t.Fatal("焦点收进岛之后被判成墙层管：会再开一枚引擎，旧的不关")
	}

	// 非焦点：归墙层。
	if a.watchReloadBelongsToMedia(other) {
		t.Error("非焦点会话被判成媒体层管")
	}
	if a.watchReloadBelongsToMedia(nil) {
		t.Error("nil 会话被判成媒体层管")
	}
}

// acceptWallEngine 必须接住 runOnMain 的返回值：窗口不在的那一瞬，引擎要就地关掉。
//
// 判据是**次数**：`win == nil` 时真实的 runOnMain 返回 false，回调永远不会跑，
// 那枚刚开出来的引擎（一条流、一个解码器、一块显存）必须被关一次、且只关一次。
// 窗口销毁/重建的间隙每走过一次就漏一个。
//
// 真引擎要 libmpv，测试里造不出来，所以「关」这个动作本身是接缝（closeEngine），
// 换成计数壳来断——不是去 grep 源码里有没有 else 分支。
func TestAcceptWallEngineClosesEngineWhenCallbackCannotRun(t *testing.T) {
	var closed int
	orig := closeEngine
	closeEngine = func(*playback.Engine) { closed++ }
	t.Cleanup(func() { closeEngine = orig })

	a := newApp()
	s := &roomSession{key: "p|1", room: Streamer{Platform: "p", RoomID: "1"}}
	// win 为 nil：不需要替换 runOnMain，真实实现就走「回调跑不起来」这条路。
	a.acceptWallEngine(s, context.Background(), 0, nil, nil, live.Stream{}, live.Variant{})

	if closed != 1 {
		t.Fatalf("窗口没了，引擎被关 %d 次，应为 1 次：漏一次就是一条流没人管", closed)
	}
}

// 探测失败要记上，退避才会升级。
//
// 原来两条早退分支用 `offlineProbeBackoff(s.failures+1, ...)` 算延迟却不写回
// s.failures：每一次都拿到同一个延迟，退避永远升不了级，一个接不进来的平台
// 会被按固定节拍一直问（其中一条还会每次都完整取流一次）。
func TestWatchProbeBackoffEscalates(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲"}
	s := &roomSession{key: watchKey(room), room: room}
	a.watch.init()
	a.watch.sessions[s.key] = s

	origProv := providerFor
	providerFor = func(live.Platform) (live.Provider, bool) { return nil, false }
	defer func() { providerFor = origProv }()

	now := time.Now()
	a.watchProbe(s, now)
	if s.failures != 1 {
		t.Fatalf("第一次探测失败后 failures = %d，应为 1（没记上退避就永远不升级）", s.failures)
	}
	first := s.retryAt.Sub(now)

	// 第二次：退避要更长。
	now2 := now.Add(time.Hour)
	a.watchProbe(s, now2) // lastProbe 的 500ms 错峰已过
	if s.failures != 2 {
		t.Fatalf("第二次之后 failures = %d，应为 2", s.failures)
	}
	second := s.retryAt.Sub(now2)
	if second <= first {
		t.Errorf("第二次退避 %v 不比第一次 %v 长：退避没有升级", second, first)
	}
}

// 焦点会话在没有引擎的那一段（取流中 / 取流失败 / 未开播）也必须有看门狗。
//
// 媒体层的 trackFirstFrame 在 eng()==nil 时直接返回；墙层的 watchTick 又
// 因为 s == a.focus 跳过。两边都不管：焦点会话永久停在 loading，骨架屏
// 不消、重试不触发——用户看到的是「一直在转圈，点重试也没反应」。
func TestFocusSessionGetsWatchdogWithoutEngine(t *testing.T) {
	a := newApp()
	s := &roomSession{
		key:      "p|1",
		room:     Streamer{Platform: "p", RoomID: "1", Name: "房"},
		loading:  true,
		openedAt: time.Now().Add(-time.Minute), // 早就超过 firstFrameBudget
		log:      wallLog("p|1", ""),
	}
	a.watch.init()
	a.watch.sessions[s.key] = s
	a.focus = s

	a.watchTick(time.Now())

	if s.loading && s.err == "" {
		t.Fatal("焦点会话在取流中超时了却没人管：loading 永久为真，重试永不触发")
	}
	if s.err == "" {
		t.Logf("焦点会话落到：err=%q loading=%v（只要有终态就算有人管）", s.err, s.loading)
	}
}

// 重连中的格子显示"正在重连…"，不显示内部原因。
//
// 内部原因（首帧超时 / 地址到期 / user-reload）是排障字眼；用户看到
// "地址到期"会以为这一路坏了，而地址到期是正常续期。
func TestReconnectingTileShowsUserFacingText(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "p", RoomID: "1", Name: "房"}
	s := &roomSession{key: "p|1", room: room}
	a.watchRestart(s, "地址到期")

	if s.err != "" {
		t.Errorf("内部原因被写进了用户可见的 err：%q", s.err)
	}
	if !s.reconnecting {
		t.Error("重连状态没有置位")
	}

	// 画出来的文案里不能出现内部原因
	tt := ui.NewTester(func(c *ui.Context) {
		a.watchState(c, room, s, nil, true)
	}, 320, 180)
	tt.Frame()
	if tt.HasText("地址到期") {
		t.Error("格子上画出了内部原因「地址到期」")
	}
	if !tt.HasText("正在重连") {
		t.Error("格子上没有「正在重连」")
	}
}

// 日志里仍然要留下内部原因：它只是换了个去处，没有消失。
//
// 判据落在真日志上：换一个写进 buffer 的 logger，断言这次重启在日志里留下了
// event=wall.restart 和 cause=<内部原因>。只验「s.err 不含原因」是不够的——
// 那说明的是没漏到界面，原因是丢了还是进了日志，它答不了。
func TestWatchRestartStillLogsReason(t *testing.T) {
	var buf bytes.Buffer
	lg := zerolog.New(&buf)
	diag.SetLogger(&lg)
	t.Cleanup(func() { diag.SetLogger(nil) })

	a := newApp()
	room := Streamer{Platform: "p", RoomID: "1", Name: "房"}
	// s.log 要在 SetLogger 之后建：diag.Ref.Logger() 从那一刻的进程级 logger 派生。
	s := &roomSession{key: "p|1", room: room, log: wallLog("p|1", "")}
	a.watchRestart(s, "首帧超时")

	if strings.Contains(s.err, "首帧超时") {
		t.Error("内部原因漏进了 s.err：它会被原样画到格子上")
	}
	out := buf.String()
	if !strings.Contains(out, diag.EvWallRestart) {
		t.Errorf("日志里没有 %q 这条事件：%q", diag.EvWallRestart, out)
	}
	if !strings.Contains(out, `"cause":"首帧超时"`) {
		t.Errorf("日志里没有这次重启的内部原因：%q", out)
	}
}

// 观测墙的格子比例是统一值，没有 per-room 入口。
//
// `watchAspect(key)` 曾经收一个 key 却恒返回 DefaultAspect——留着那个签名
// 会让人以为「墙上按房间算比例」。现在建 items 时直接读
// watch.DefaultAspect，每一格的比例必然相同。
func TestWatchLayoutUsesUniformAspect(t *testing.T) {
	rooms := []Streamer{
		{Platform: "bilibili", RoomID: "1", Name: "甲"},
		{Platform: "bilibili", RoomID: "2", Name: "乙"},
		{Platform: "douyu", RoomID: "3", Name: "丙"},
	}
	items := make([]watch.Item, len(rooms))
	for i, r := range rooms {
		items[i] = watch.Item{Key: watchKey(r), Aspect: watch.DefaultAspect}
	}
	rects := watch.Layout(items, 1280, 720, theme.GridGap)
	if len(rects) != len(rooms) {
		t.Fatalf("布局返回 %d 个矩形，应为 %d", len(rects), len(rooms))
	}
	for i, r := range rects {
		if r.W <= 0 || r.H <= 0 {
			t.Fatalf("第 %d 格是空矩形 %+v", i, r)
		}
		if got := r.W / r.H; got != rects[0].W/rects[0].H {
			t.Errorf("第 %d 格比例 %.3f，和第 0 格 %.3f 不同：比例不是统一的",
				i, got, rects[0].W/rects[0].H)
		}
	}
}
