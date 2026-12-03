package live

import (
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
