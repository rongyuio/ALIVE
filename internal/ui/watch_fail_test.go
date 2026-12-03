package ui

import (
	"context"
	"testing"
	"time"
)

// 首帧预算 20 秒比取流预算 25 秒短：慢取流一定先判首帧超时，五秒后那段
// goroutine 才带着自己的超时回来。它回来时 key/seq 都没变，守卫放行，于是
// 同一轮被再记一次失败——退避从 2 秒跳到 8 秒，一格慢取流要白等更久。
//
// 判据落在「这一轮被取消了」：取流回调只在 ctx.Err() 为空时回写失败，
// 取消之后它连记录的机会都没有。
func TestWatchFailCancelsTheRound(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲"}
	s := &roomSession{key: watchKey(room), room: room}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	a.watch.init()
	a.watch.sessions[s.key] = s

	a.watchFail(s, "first-frame", "首帧超时", nil)

	if s.ctx.Err() == nil {
		t.Fatal("watchFail 没有取消这一轮：在途取流回来会被同一轮再记一次失败")
	}
	if s.failures != 1 {
		t.Fatalf("失败次数 = %d，这一次只该记一笔", s.failures)
	}
	if !s.retryAt.After(time.Now()) {
		t.Fatal("失败之后必须有退避时刻")
	}
}

// 没有 cancel 的会话（视图测试、刚造出来的）不能把 watchFail 弄崩。
func TestWatchFailWithoutCancel(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "43", Name: "乙"}
	s := &roomSession{key: watchKey(room), room: room}
	a.watch.init()
	a.watch.sessions[s.key] = s

	a.watchFail(s, "fetch", "取流失败", nil)

	if s.failures != 1 {
		t.Fatalf("失败次数 = %d", s.failures)
	}
	if s.err != "取流失败" {
		t.Fatalf("格子上该显示取流失败，实际 %q", s.err)
	}
}
