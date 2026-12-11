package live

import (
	"context"
	"errors"
	"testing"
	"time"
)

// 一次的 412 是抖动，不是风控。旧行为「一被拒就静默整平台一分钟」把一次抖动
// 放大成 48 个房间全失败——2026-12-03 的 log 就是这么写的。判据钉住两条：
// 单次不冷，连续才冷。
func TestBlockNeedsConsecutiveStrikes(t *testing.T) {
	l := newLimiter("bilibili", 1, 0)

	l.block(60 * time.Second)
	if !l.cool.IsZero() {
		t.Fatalf("单次拒绝就冷却了整个平台：%v", l.cool)
	}

	l.block(60 * time.Second)
	if !l.cool.After(time.Now()) {
		t.Fatal("连续两次拒绝没有冷却")
	}
}

// 两次拒绝隔得足够远，不算「连续」：窗口外的一次不该把平台冷下来。
func TestBlockStrikesResetOutsideWindow(t *testing.T) {
	l := newLimiter("bilibili", 1, 0)
	l.block(60 * time.Second)
	l.block(60 * time.Second)
	before := l.cool

	// 把上一次拒绝推到窗口之外，模拟「隔了很久又拒了一次」。
	l.lastBlock = time.Now().Add(-blockWindow - time.Second)
	l.block(60 * time.Second)

	if l.cool.After(before) {
		t.Fatalf("窗口外的一次拒绝延长了冷却：%v → %v", before, l.cool)
	}
}

// 只是排队慢，不是风控。
//
// 旧代码把 max(节奏间隔, 冷却) 整个报成「风控冷却中」并带上 ErrBlocked，
// 上层 wrapUpstream 见到 ErrBlocked 就 block()，于是一条落在队尾的慢请求能
// 把整个平台冻结一分钟——它连一个请求都没发出去，界面还写着风控。
func TestAcquirePacingIsNotBlocked(t *testing.T) {
	l := newLimiter("douyu", 1, time.Hour)
	release, err := l.acquire(context.Background())
	if err != nil {
		t.Fatalf("第一次请求不该等: %v", err)
	}
	release()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err = l.acquire(ctx)
	if err == nil {
		t.Fatal("预算不够排队时应该立刻报错，而不是空等")
	}
	if errors.Is(err, ErrBlocked) {
		t.Fatalf("单纯的排队被报成了风控: %v", err)
	}
	if !l.cool.IsZero() {
		t.Fatalf("排队让平台冷却了: %v", l.cool)
	}
}

// 真冷却仍然是风控：上层要 errors.Is 到 ErrBlocked 才会 block()。
func TestAcquireCooldownIsBlocked(t *testing.T) {
	l := newLimiter("douyu", 1, 0)
	l.block(10 * time.Minute)
	l.block(10 * time.Minute)
	if l.cool.IsZero() {
		t.Fatal("连续两次拒绝没有冷却")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err := l.acquire(ctx)
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("冷却中的请求没被认成风控: %v", err)
	}
}
