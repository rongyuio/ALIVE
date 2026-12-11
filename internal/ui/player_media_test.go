package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"alive/internal/live"
)

// 一轮取流被取消之后，会话不能停在「正在取流」上。
//
// loading 是「这一轮还在取流」的记号，而这一轮已经作废。留着它就没有人接手：
// ensureFocusMedia 见 loading 就早退；观测墙的看门狗只接没有活轮次的焦点
// 会话，可它撞上 loading 为真、openedAt 又是 beginSession 清过的零值，那一路
// 只有一个 continue。于是取流途中离开播放页的那一格永远在转圈，而那块
// spinner 上没有重试按钮。
func TestCancelSessionLowersLoading(t *testing.T) {
	a := newApp()
	a.focus = &roomSession{key: "p|1", room: Streamer{Platform: "p", RoomID: "1"}}
	a.media.setLoading(true)

	a.media.cancelSession()

	if a.media.isLoading() {
		t.Fatal("cancelSession 之后 loading 还立着：播放页和观测墙都不会接手这一格")
	}
}

// 换了引擎，上一路的「时间轴停在哪」不能带过去。
//
// 直播起播常见 pos=0，旧的一路如果也停在 0，deadReason 的 `pos != stillPos`
// 不成立，于是跳过「换个位置重新计时」，直接拿旧的 bufferStallSince 判超时：
// 刚接上的一路第一帧就被判「缓冲太久」，再派一次热切换。
func TestNewEngineDropsPreviousStallClock(t *testing.T) {
	a := newApp()
	a.focus = &roomSession{key: "p|1", room: Streamer{Platform: "p", RoomID: "1"}}
	// 上一路：停在 pos=0，已经缓冲了一分钟。
	a.media.stillPos = 0
	a.media.bufferStallSince = time.Now().Add(-time.Minute)

	a.stopPlayback()

	if !a.media.bufferStallSince.IsZero() {
		t.Fatalf("bufferStallSince 还停在 %v：新的一路会继承这个起点", a.media.bufferStallSince)
	}
	if why := a.media.deadReason(true, true, true, 0, time.Now()); why != "" {
		t.Fatalf("新接上的一路第一帧就被判死（%s）：会立刻多派一次热切换", why)
	}
}

// 降档提示说的是某一间房的事，焦点换了它就不能留在画面上。
func TestNoticeDoesNotOutliveItsRoom(t *testing.T) {
	a := newApp()
	a.focus = &roomSession{key: "p|1", room: Streamer{Platform: "p", RoomID: "1"}}
	a.notifyPlayback("该直播间没有「原画」，已切到「蓝光4M」")

	now := time.Now()
	if !a.media.noticeActive(now) {
		t.Fatal("前提不成立：同一间房里的提示应当还画着")
	}

	a.focus = &roomSession{key: "p|2", room: Streamer{Platform: "p", RoomID: "2"}}
	if a.media.noticeActive(now) {
		t.Fatal("换了一间房，上一间的降档提示还挂在画面上")
	}
}

// swapProbe 记下热切换取地址时拿到的 ctx，然后立刻失败：这条用例只问
// 「这一步有没有预算」。取流之外的四件事由 stubProvider 提供。
type swapProbe struct {
	stubProvider
	calls    int
	deadline time.Time
	bounded  bool
}

func (p *swapProbe) StreamForPlayback(ctx context.Context, _, _, _ string) (live.Stream, live.Variant, error) {
	p.calls++
	p.deadline, p.bounded = ctx.Deadline()
	return live.Stream{}, live.Variant{}, errors.New("stub")
}

// 热切换取地址这一段跑在 refreshing 闸门里面，必须有预算。
//
// 闸门不放下，排在它后面的地址续期和断流重连全都在 scheduleSwap 第一行被
// 挡掉。平台慢一次、请求挂住，画面就冻在原地没人接手——没有任何东西会来
// 解开它。起播那条路一直有 streamFetchBudget，热切换这条没有。
func TestHotSwapFetchHasBudget(t *testing.T) {
	a := newApp()
	probe := &swapProbe{}
	orig := providerFor
	providerFor = func(live.Platform) (live.Provider, bool) { return probe, true }
	t.Cleanup(func() { providerFor = orig })

	sess := playbackSession{ctx: context.Background(), log: newLogRef("player", "p|1", "取流#1", time.Now())}
	a.runHotSwap(sess, swapRequest{platform: "p", roomID: "1"}, "dead-stalled")

	if probe.calls != 1 {
		t.Fatalf("取地址被调用 %d 次，应为 1", probe.calls)
	}
	if !probe.bounded {
		t.Fatal("热切换取地址没有预算：这一次请求挂住，闸门就一直立着")
	}
	if left := time.Until(probe.deadline); left <= 0 || left > streamFetchBudget {
		t.Fatalf("预算剩 %v，应在 (0, %v] 之内", left, streamFetchBudget)
	}
}
