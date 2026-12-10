package ui

import (
	"testing"
	"time"
)

// 流光的相位只由帧时间决定，所以它必须自己收敛在一圈里：绕回起点不能漂、
// 不能出负数。以前这件事由框架的 Element.Loop 保证，现在在这里算。
func TestIslandRingPhaseWrapsAndStaysInRange(t *testing.T) {
	base := islandRingOrigin
	for _, d := range []time.Duration{0, time.Millisecond, islandRingPeriod / 3, islandRingPeriod - time.Millisecond} {
		p := islandRingPhase(base.Add(d))
		if p < 0 || p >= 1 {
			t.Fatalf("相位 %.4f 在 [0,1) 之外（偏移 %v）", p, d)
		}
	}
	// 一圈之后回到同一个位置：它按周期取模，不是一直累积。
	for _, d := range []time.Duration{0, 1234 * time.Millisecond, 3 * islandRingPeriod} {
		a := islandRingPhase(base.Add(d))
		b := islandRingPhase(base.Add(d + islandRingPeriod))
		if a != b {
			t.Fatalf("偏移 %v：一圈之后相位从 %.4f 变成 %.4f", d, a, b)
		}
	}
	// 起点在 0：缓动在两端相等，所以从 0 起算与从一整圈起算同值。
	if got := islandRingPhase(base); got != islandSweep(0) {
		t.Fatalf("起点相位 %v，想要 %v", got, islandSweep(0))
	}
}
