package ui

import (
	"context"
	"sync/atomic"
	"testing"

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
	origRun, origProvider := runOnMain, providerFor
	runOnMain = func(_ *mygo.Window, fn func()) bool { fn(); return true }
	providerFor = func(live.Platform) (live.Provider, bool) {
		return stubProvider{stream: live.Stream{RoomID: "1", Live: true, Nickname: "留下的"}}, true
	}
	t.Cleanup(func() { runOnMain, providerFor = origRun, origProvider })

	a := newApp()
	kept := FollowRecord{Platform: "bilibili", RoomID: "1", Name: "留下的"}
	gone := FollowRecord{Platform: "bilibili", RoomID: "2", Name: "被取关的"}
	// gone 不在列表里：这一轮刷新开始时用户已经把它取关了。
	a.Follows = []FollowRecord{kept}

	var updated, failed atomic.Int32
	a.refreshOne(nil, kept, &updated, &failed)
	a.refreshOne(nil, gone, &updated, &failed)

	if got := updated.Load(); got != 1 {
		t.Errorf("updated = %d，应为 1：只有真的写回成功的那条算刷新成功", got)
	}
	if got := failed.Load(); got != 1 {
		t.Errorf("failed = %d，应为 1：查到了但记录已被取关，这一条算失败", got)
	}
}
