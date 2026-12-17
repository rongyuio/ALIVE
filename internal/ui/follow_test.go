package ui

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"alive/internal/live"
)

// stubProvider 只实现刷新要用的那两样：能列（Provider 的方法给空），能取流。
type stubProvider struct{ stream live.Stream }

func (stubProvider) Platform() live.Platform                                  { return live.Bilibili }
func (stubProvider) Categories(context.Context) ([]live.CategoryGroup, error) { return nil, nil }
func (stubProvider) Rooms(context.Context, string, int, int) (live.Page, error) {
	return live.Page{}, nil
}
func (stubProvider) Search(context.Context, string) ([]live.Room, error) { return nil, nil }
func (s stubProvider) Stream(context.Context, string, string) (live.Stream, error) {
	return s.stream, nil
}

// 刷新的成败按**写回那一刻**算，不按「查到了什么」算。
//
// 用户在这一轮刷新进行中被取关：查询是成功的（patch 非 nil），但记录已经不在
// 关注列表里，写回失败。那一条必须算 failed——按 `patch != nil` 判会算成
// updated，「已刷新 N 位」比实际多，退避也跟着按错的数算。
//
// 判据全是可观察的量：两个计数器。数据源走 providerFor、回主线程走 runOnMain，
// 两个接缝都是仓库现成的。
func TestFollowRefreshScoresInsideWriteback(t *testing.T) {
	a := newApp()
	origRun, origProvider := a.runOnMain, providerFor
	a.runOnMain = func(_ *mygo.Window, fn func()) bool { fn(); return true }
	providerFor = func(live.Platform) (live.Provider, bool) {
		return stubProvider{stream: live.Stream{RoomID: "1", Live: true, Nickname: "留下的"}}, true
	}
	t.Cleanup(func() { a.runOnMain, providerFor = origRun, origProvider })
	kept := FollowRecord{Platform: "bilibili", RoomID: "1", Name: "留下的"}
	gone := FollowRecord{Platform: "bilibili", RoomID: "2", Name: "被取关的"}
	// gone 不在列表里：这一轮刷新开始时用户已经把它取关了。
	a.setFollows([]FollowRecord{kept})

	var updated, failed, blocked atomic.Int32
	a.refreshOne(nil, kept, &updated, &failed, &blocked)
	a.refreshOne(nil, gone, &updated, &failed, &blocked)

	if got := updated.Load(); got != 1 {
		t.Errorf("updated = %d，应为 1：只有真的写回成功的那条算刷新成功", got)
	}
	if got := failed.Load(); got != 1 {
		t.Errorf("failed = %d，应为 1：查到了但记录已被取关，这一条算失败", got)
	}
}

// 一轮里只要有平台明确拒了我们，就要退避——哪怕别的平台查到了。
//
// 2026-12-03 的现场：55 位里 7 位（虎牙/斗鱼/抖音）每轮都成功，48 位 B 站
// 全被 412。旧规则「部分成功不退避」于是每 5 分钟再打 48 次，把冷却期一直
// 踩住，每一轮四分半。这条判据钉的就是那个缺口。
func TestFollowSettleBacksOffWhenBlocked(t *testing.T) {
	now := time.Now()

	// 部分成功 + 有风控：退避，并且连续轮次递增。
	at, streak := followSettle(now, 7, 48, 48, 0)
	if !at.After(now) {
		t.Fatalf("有风控却没有退避：retryAt=%v", at)
	}
	if streak != 1 {
		t.Fatalf("失败轮数 = %d，应为 1", streak)
	}

	// 部分成功但没有风控：照旧不退避——数据确实新了，没查到的那几位下轮再试。
	at, streak = followSettle(now, 7, 48, 0, 3)
	if !at.IsZero() || streak != 0 {
		t.Fatalf("没有风控却退避了：retryAt=%v streak=%d", at, streak)
	}

	// 整轮全灭仍然退避，轮数继续往上加。
	at, streak = followSettle(now, 0, 48, 0, 2)
	if !at.After(now) || streak != 3 {
		t.Fatalf("全灭没有退避：retryAt=%v streak=%d", at, streak)
	}
}
