package ui

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"

	"alive/internal/live"
)

// 偶发拒绝要重试一次再判死：第一次被拒、第二次查到了，这一位就算刷新成功，
// 不该记进 blocked 也不该拖着整轮退避。
//
// 412 实测是时间性的——同一秒交替发两个请求，一个 200、一个 412。旧代码一次
// 就放弃，等于把 48 位主播的成功率交给了运气。
func TestFollowRetriesBlockedOnce(t *testing.T) {
	a := newApp()
	origRun, origProvider := a.runOnMain, providerFor
	a.runOnMain = func(_ *mygo.Window, fn func()) bool { fn(); return true }
	flaky := &flakyInfoer{}
	providerFor = func(live.Platform) (live.Provider, bool) { return flaky, true }
	t.Cleanup(func() { a.runOnMain, providerFor = origRun, origProvider })
	rec := FollowRecord{Platform: "bilibili", RoomID: "1", Name: "旧名字"}
	a.setFollows([]FollowRecord{rec})

	var updated, failed, blocked atomic.Int32
	a.refreshOne(nil, rec, &updated, &failed, &blocked)

	if got := flaky.calls.Load(); got != 2 {
		t.Fatalf("查询次数 = %d，应为 2：第一次被拒，重试一次", got)
	}
	if got := updated.Load(); got != 1 {
		t.Fatalf("updated = %d，应为 1：重试成功的那一条算刷新成功", got)
	}
	if got := blocked.Load(); got != 0 {
		t.Fatalf("blocked = %d，应为 0：救回来的不该拖着整轮退避", got)
	}
	if a.getFollows()[0].Name != "重试成功" {
		t.Fatalf("Name = %q，重试拿到的结果没有写回", a.getFollows()[0].Name)
	}
}

// flakyInfoer 第一次回 412，第二次成功。
type flakyInfoer struct {
	stubProvider
	calls atomic.Int32
}

func (f *flakyInfoer) RoomInfo(context.Context, string) (live.Room, error) {
	if f.calls.Add(1) == 1 {
		return live.Room{}, fmt.Errorf("%w: HTTP 412", live.ErrBlocked)
	}
	return live.Room{RoomID: "1", Live: true, Nickname: "重试成功"}, nil
}
