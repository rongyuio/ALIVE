package playback

import "testing"

func TestReleaseNotifiesIdle(t *testing.T) {
	savedLive, savedIn := liveEngine.Load(), inflight.Load()
	defer func() {
		liveEngine.Store(savedLive)
		inflight.Store(savedIn)
		SetIdleHook(nil)
	}()
	inflight.Store(0)

	calls := 0
	SetIdleHook(func() { calls++ })

	// 两路里先停一路：不通知。
	liveEngine.Store(2)
	a, b := &Engine{live: true}, &Engine{live: true}
	a.release()
	if calls != 0 {
		t.Fatalf("还有一路活着却通知了")
	}
	// 最后一路停下：通知一次。
	b.release()
	if calls != 1 {
		t.Fatalf("最后一路停下应通知一次，得到 %d", calls)
	}

	// 有一路正在初始化（inflight>0）时归零：不通知。
	liveEngine.Store(1)
	inflight.Store(1)
	(&Engine{live: true}).release()
	if calls != 1 {
		t.Fatalf("有引擎正在初始化却通知了")
	}

	// 全空时才 Idle。
	liveEngine.Store(0)
	inflight.Store(0)
	if !Idle() {
		t.Fatalf("全部为空时 Idle 应为 true")
	}
}
