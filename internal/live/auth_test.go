package live

import (
	"context"
	"errors"
	"testing"
)

// 同一时刻只许一次续期在网上飞。
//
// 定时续期和 RenewNow 读的是同一份会话快照，两边同时飞的时候，晚回来的
// 那份响应会把先到的新票据覆盖掉——commitRenew 只核对登录代次 seq，而两份
// 续期之间 seq 没变。所以后到的调用等这一次的结果，不自己再打一次上游。
func TestRenewFlightJoinsInFlight(t *testing.T) {
	boom := errors.New("boom")
	a := &qrAuth{platform: Douyu}
	started := make(chan struct{})
	release := make(chan struct{})
	flying := make(chan error, 1)
	go func() {
		flying <- a.renewFlight(context.Background(), false, func() error {
			close(started)
			<-release
			return boom
		})
	}()
	<-started

	// 等待方带着自己的 ctx 来：它不另起一次续期，也不陪着一起卡住。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := a.renewFlight(ctx, false, func() error {
		t.Error("等待方不该自己去续期")
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("等待方应该拿到自己的 ctx 错误，拿到 %v", err)
	}

	close(release)
	if err := <-flying; !errors.Is(err, boom) {
		t.Fatalf("在飞的那次续期的结果丢了: %v", err)
	}

	// 续期落地之后通道是空的：下一次调用是真的自己去续期。
	called := false
	if err := a.renewFlight(context.Background(), false, func() error { called = true; return nil }); err != nil || !called {
		t.Fatalf("上一次续期之后通道没清干净: %v", err)
	}
}

// 强制续期不能被定时续期「本地看着还没到期」的结果顶掉：它等定时续期落地
// 之后仍然自己去续一次。
func TestForceRenewRunsAfterScheduledFlight(t *testing.T) {
	a := &qrAuth{platform: Douyu}
	started := make(chan struct{})
	release := make(chan struct{})
	plain := make(chan error, 1)
	go func() {
		plain <- a.renewFlight(context.Background(), false, func() error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started

	forcedRan := false
	forced := make(chan error, 1)
	go func() {
		forced <- a.renewFlight(context.Background(), true, func() error {
			forcedRan = true
			return nil
		})
	}()
	close(release)
	if err := <-plain; err != nil {
		t.Fatalf("定时续期失败: %v", err)
	}
	if err := <-forced; err != nil {
		t.Fatalf("强制续期失败: %v", err)
	}
	if !forcedRan {
		t.Fatal("强制续期被定时续期吃掉了")
	}
}
