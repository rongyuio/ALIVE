package memtrim

import (
	"testing"
	"time"
)

type fakeTimer struct {
	fn      func()
	d       time.Duration
	stopped bool
}

func (f *fakeTimer) Stop() bool { f.stopped = true; return true }

func TestClampHeaps(t *testing.T) {
	if clampHeaps(3, 5) != 3 {
		t.Fatal("小于上限应原样返回")
	}
	if clampHeaps(7, 5) != 5 {
		t.Fatal("超过缓冲区应夹到上限，避免 slice 越界")
	}
}

func TestRequestDebounce(t *testing.T) {
	savedTimer, savedNow := newTrimTimer, trimNow
	defer func() {
		newTrimTimer, trimNow = savedTimer, savedNow
		trimMu.Lock()
		trimPending, trimGen = nil, 0
		trimMu.Unlock()
	}()

	var timers []*fakeTimer
	newTrimTimer = func(d time.Duration, f func()) trimTimer {
		ft := &fakeTimer{fn: f, d: d}
		timers = append(timers, ft)
		return ft
	}
	trimmed := 0
	trimNow = func() { trimmed++ }

	idle := true
	Request(func() bool { return idle })
	if len(timers) != 1 || timers[0].d != trimDelay {
		t.Fatalf("应排一次、延时 %v", trimDelay)
	}

	// 再请求顶掉上一次。
	Request(func() bool { return idle })
	if len(timers) != 2 || !timers[0].stopped {
		t.Fatalf("第二次请求应停掉上一次")
	}

	// 过期代到点：不回收。
	timers[0].fn()
	if trimmed != 0 {
		t.Fatalf("过期回调不该回收")
	}

	// 到点但此刻不空闲：不回收。
	idle = false
	timers[1].fn()
	if trimmed != 0 {
		t.Fatalf("不空闲时不该回收")
	}

	// 到点且空闲：回收一次。
	idle = true
	Request(func() bool { return idle })
	timers[len(timers)-1].fn()
	if trimmed != 1 {
		t.Fatalf("空闲时应回收一次，得到 %d", trimmed)
	}
}
