package live

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
)

// 等待别人那次加载时，自己的 ctx 先结束就该立刻带着自己的错误走：
// 上游一次列表请求能打几秒，陪着一起卡住等于把调用方的取消权交给别人。
func TestCacheWaiterHonoursContext(t *testing.T) {
	c := newCache[string]()
	started := make(chan struct{})
	release := make(chan struct{})
	loaded := make(chan error, 1)
	go func() {
		_, err := c.load(context.Background(), "k", time.Minute, func() (string, error) {
			close(started)
			<-release
			return "v", nil
		})
		loaded <- err
	}()
	<-started

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := c.load(ctx, "k", time.Minute, func() (string, error) {
		t.Error("等待方不该自己去打上游")
		return "bad", nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("等待方应该拿到自己的 ctx 错误，拿到 %v", err)
	}
	if got != "" {
		t.Fatalf("取消时不该交出结果，拿到 %q", got)
	}

	close(release)
	if err := <-loaded; err != nil {
		t.Fatalf("加载方失败: %v", err)
	}
	// flight 收干净了：这个 key 现在命中缓存，不再打上游。
	hit, err := c.load(context.Background(), "k", time.Minute, func() (string, error) {
		t.Error("加载完成后应该命中缓存")
		return "", nil
	})
	if err != nil || hit != "v" {
		t.Fatalf("命中缓存失败: %q %v", hit, err)
	}
}

// fn panic 之后这个 key 必须还能重新加载：flight 留在 inflight 里，
// 之后每次调用都会挂在那条永远不关的 done 上。
func TestCacheStaysUsableAfterPanic(t *testing.T) {
	c := newCache[string]()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("加载协程的 panic 应该照原样抛出来")
			}
		}()
		_, _ = c.load(context.Background(), "k", time.Minute, func() (string, error) {
			panic("boom")
		})
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := c.load(ctx, "k", time.Minute, func() (string, error) { return "v", nil })
	if err != nil {
		t.Fatalf("panic 之后重新加载失败: %v", err)
	}
	if got != "v" {
		t.Fatalf("panic 之后拿到 %q", got)
	}
}

// 游标和搜索词会一直往缓存里塞新 key，所以表必须有上限；
// 上限也不能把正在用的 key 挤掉——那等于缓存对自己都没用。
func TestCacheSweepKeepsHotKeys(t *testing.T) {
	c := newCache[int]()
	hotLoads := 0
	touch := func() {
		if _, err := c.load(context.Background(), "hot", time.Minute, func() (int, error) {
			hotLoads++
			return 1, nil
		}); err != nil {
			t.Fatalf("读热 key 失败: %v", err)
		}
	}
	for i := range cacheMaxItems * 2 {
		touch()
		if _, err := c.load(context.Background(), "cursor|"+strconv.Itoa(i), time.Minute, func() (int, error) {
			return i, nil
		}); err != nil {
			t.Fatalf("写冷 key 失败: %v", err)
		}
	}
	if n := len(c.items); n > cacheMaxItems {
		t.Fatalf("缓存没有上限：%d 条", n)
	}
	touch()
	if hotLoads != 1 {
		t.Fatalf("热 key 被淘汰了：又打了 %d 次上游", hotLoads-1)
	}
}
