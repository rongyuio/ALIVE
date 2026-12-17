package ui

import (
	"context"
	"image"
	"io"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"alive/internal/live"
	"alive/internal/watch"
)

// 平台不认识的格子必须停在终态上，不能每帧重开一次。
//
// 原来那条分支只写一句 s.err 就返回：loading / retryAt / offline 全留在零值，
// watchTick 于是把这一格当成「可以开」，每一帧都再进来一次——一格一秒六十行
// 同样的告警，而且永远不退避。
func TestUnsupportedPlatformCellStopsRetrying(t *testing.T) {
	a := newApp()
	a.Win = new(mygo.Window)
	room := Streamer{Platform: "nosuch", RoomID: "7", Name: "房"}
	s := &roomSession{key: watchKey(room), room: room}
	a.watch.init()
	a.watch.sessions[s.key] = s

	orig := providerFor
	providerFor = func(live.Platform) (live.Provider, bool) { return nil, false }
	t.Cleanup(func() { providerFor = orig })

	a.watchOpenSession(s)
	if s.err != "该平台还不支持取流" {
		t.Fatalf("err = %q，格子上该说明为什么打不开", s.err)
	}
	if s.failures != 1 {
		t.Fatalf("failures = %d，这一次只该记一笔", s.failures)
	}
	if !s.retryAt.After(time.Now()) {
		t.Fatal("没有退避时刻：下一帧就会再开一轮")
	}
	if s.loading {
		t.Fatal("没有在取流，loading 不该为真")
	}

	// 再来一拍：退避里不许再进来。
	a.watchTick(time.Now())
	if s.failures != 1 {
		t.Fatalf("failures = %d，退避期间又开了一轮（每帧一次就是每秒六十行日志）", s.failures)
	}
}

// 未开播和取流失败是两条终态，处理必须一样：都要取消这一轮。
//
// 只落 offline 不取消的话，在途的取流回来时守卫看的是「同一个会话 + 同一个
// seq」，两样都没变，一份「还没下播」的旧结论就把解码器挂到一格已经写着
// 未开播的画面上。
func TestWatchOfflineCancelsTheRound(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "p", RoomID: "1", Name: "房"}
	s := &roomSession{key: watchKey(room), room: room}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	a.watch.init()
	a.watch.sessions[s.key] = s

	a.watchOffline(s)

	if s.ctx.Err() == nil {
		t.Fatal("watchOffline 没有取消这一轮：在途取流回来仍会被接纳")
	}
	if s.seq != 1 {
		t.Fatalf("seq = %d，未开播之后这一轮必须作废", s.seq)
	}
	if !s.offline || !s.retryAt.After(time.Now()) {
		t.Fatalf("offline = %v retryAt = %v：没有落到蹲开播那一档", s.offline, s.retryAt)
	}
}

// blockingInfoer 在 RoomInfo 里等测试放行：探测「在途」的那一段因此是确定的，
// 不靠 sleep 去赌。
type blockingInfoer struct {
	stubProvider
	started, release chan struct{}
}

func (p *blockingInfoer) RoomInfo(ctx context.Context, _ string) (live.Room, error) {
	close(p.started)
	select {
	case <-p.release:
	case <-ctx.Done():
	}
	return live.Room{RoomID: "1", Live: true, Nickname: "开播了"}, nil
}

// 探测的结论属于发起它的那一轮。
//
// 探测最久十五秒，用户在这中间点一次「重新加载」这一格就换了一轮。旧实现只比
// 「还是不是同一个会话」，于是一份陈旧的「开播了」会把新一轮的未开播结论抹掉
// ——格子上那句「主播暂时没有开播」变成一张什么都没说的封面。
func TestProbeVerdictBelongsToItsRound(t *testing.T) {
	a := newApp()
	a.Win = new(mygo.Window)
	room := Streamer{Platform: "p", RoomID: "1", Name: "房"}
	s := &roomSession{key: watchKey(room), room: room}
	a.watch.init()
	a.watch.sessions[s.key] = s

	probe := &blockingInfoer{started: make(chan struct{}), release: make(chan struct{})}
	origProv, origRun := providerFor, a.runOnMain
	providerFor = func(live.Platform) (live.Provider, bool) { return probe, true }
	done := make(chan struct{}, 4)
	a.runOnMain = func(_ *mygo.Window, fn func()) bool { fn(); done <- struct{}{}; return true }
	t.Cleanup(func() { providerFor, a.runOnMain = origProv, origRun })

	a.watchProbe(s, time.Now())
	<-probe.started
	if !s.probing {
		t.Fatal("前提不成立：探测应当标着在查")
	}

	// 用户点了「重新加载」：这一轮取流回来说没开播。
	providerFor = func(live.Platform) (live.Provider, bool) {
		return stubProvider{stream: live.Stream{RoomID: "1", Live: false}}, true
	}
	a.watchReload(room)
	<-done
	if !s.offline {
		t.Fatalf("前提不成立：新一轮没有落到未开播（err = %q）", s.err)
	}

	// 这时那一份属于上一轮的「开播了」才回来。
	close(probe.release)
	<-done

	if !s.offline || s.err != "主播暂时没有开播" {
		t.Fatalf("上一轮的结论写进了新一轮：offline = %v err = %q", s.offline, s.err)
	}
	if s.probing {
		t.Fatal("探测标记卡死：这一格再也不会探了")
	}
}

// 滚轮改的是这一格**此刻**记着的音量。
//
// 处理函数里读的是建这一帧时抓到的快照，一帧里积了好几个滚轮事件时它们都从
// 同一个值起算，只有最后一个落地。判据落在格子的音量上：连滚两下必须落两档。
func TestTileWheelWritesTheLiveVolume(t *testing.T) {
	a := newApp()
	a.Router = ui.NewRouter(routeFollows)
	a.setFollowsSection(followsSectionWatch)
	room := Streamer{Platform: "p", RoomID: "1", Name: "房"}
	key := watchKey(room)
	a.setWatchRooms([]Streamer{room})
	s := &roomSession{key: key, room: room, volume: 0.5, playing: true}
	a.watch.init()
	a.watch.sessions[key] = s

	tt := ui.NewTesterWith(func() {
		a.watchTile(room, func() watch.Rect { return watch.Rect{X: 0, Y: 0, W: 320, H: 180} })
	}, 320, 180, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})

	// 底栏只有 hover 时才吃输入。
	tt.MoveTo(ui.Point{X: 160, Y: 90})
	tt.Frame()
	r, ok := tt.Find("音量 " + room.Name)
	if !ok {
		t.Fatalf("找不到音量热区：%q", tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2

	tt.Scroll(ui.Point{X: x, Y: y}, 0, -40)
	tt.Scroll(ui.Point{X: x, Y: y}, 0, -40)

	want := 0.5 + 2*watchWheelStep(-40)
	if math.Abs(float64(s.volume-want)) > 1e-6 {
		t.Fatalf("滚两下之后音量 = %v，应为 %v：两次事件没有都落上", s.volume, want)
	}

	// 上一次建帧之后这一格的值又被改过（同一帧里的上一个滚轮、或者点滑条）。
	// 这正是那半个缺陷的形状：处理函数手里的是建帧时那份快照，读快照就会把
	// 这中间改的值整个盖掉。
	a.setTileVolume(room, 0.8)
	tt.Scroll(ui.Point{X: x, Y: y}, 0, -40)

	want = 0.8 + watchWheelStep(-40)
	if math.Abs(float64(s.volume-want)) > 1e-6 {
		t.Fatalf("滚轮落在 %v 上，应为 %v：处理函数读的是快照，不是此刻的值", s.volume, want)
	}
}

// failingDecoder 交出第一帧之后报错：引擎进失败态，再也不会 Ready。
// NewVideoPlayer 建的时候就要一帧，所以第一帧必须成功。
type failingDecoder struct{ n int }

func (d *failingDecoder) Next() (ui.VideoFrame, error) {
	if d.n == 0 {
		d.n++
		return ui.VideoFrame{
			Image:    image.NewRGBA(image.Rect(0, 0, 16, 9)),
			Duration: 100 * time.Millisecond,
		}, nil
	}
	return ui.VideoFrame{}, io.ErrUnexpectedEOF
}

func (d *failingDecoder) Rewind() error { d.n = 0; return nil }

// 引擎自己失败的格子也要有一句状态。
//
// 播放页有「播放失败」这一档（stagePlaybackFailed），墙上原来一条都不画：
// 只剩一张封面，或者一直转着"正在拉取直播流…"。用户看不出这一格已经死了，
// 而失败本该是状态，不是只进日志。
func TestFailedEngineShowsStatusOnTile(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "p", RoomID: "1", Name: "房"}
	s := &roomSession{key: watchKey(room), room: room}
	p, err := ui.NewVideoPlayer(&failingDecoder{})
	if err != nil {
		t.Fatalf("造播放器失败：%v", err)
	}
	t.Cleanup(p.Close)
	// 往后拖到解不出来的那一帧上：解码器的错误就是这么落到播放器上的。
	p.Seek(5 * time.Second)
	if p.Err() == nil {
		t.Fatal("前提不成立：播放器没有进入失败态")
	}

	tt := ui.NewTesterWith(func() {
		a.watchState(room, s, p, true)
	}, 320, 180, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()

	if !tt.HasText("播放失败") {
		t.Fatalf("引擎失败的一格没有状态文案：%q", tt.Texts())
	}
}
