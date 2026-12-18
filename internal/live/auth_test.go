package live

import (
	"context"
	"errors"
	"testing"
	"time"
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

// fakeQRDriver 是 TestApplySession 用的最小驱动：只记会话相关的调用。
type fakeQRDriver struct {
	loaded  string
	token   string
	cookies string
}

func (d *fakeQRDriver) beginQR(context.Context) ([]byte, string, time.Duration, error) {
	return nil, "", 0, errors.New("not used")
}

func (d *fakeQRDriver) pollQR(context.Context, string) (qrPoll, error) {
	return qrPoll{}, errors.New("not used")
}

func (d *fakeQRDriver) finishQR(context.Context) (authUser, error) {
	return authUser{}, errors.New("not used")
}

func (d *fakeQRDriver) verifyQR(context.Context) (authUser, error) {
	return authUser{}, errors.New("not used")
}

func (d *fakeQRDriver) logoutQR() {}

func (d *fakeQRDriver) loadCookies(raw string) {
	d.loaded = raw
	d.cookies = raw
}

func (d *fakeQRDriver) cookieString() string { return d.cookies }

func (d *fakeQRDriver) setRefreshToken(token string) { d.token = token }

func (d *fakeQRDriver) refreshToken() string { return d.token }

// fakeSessionStore 是内存版 SessionStore。
type fakeSessionStore struct {
	sessions map[Platform]AuthSession
}

func (s *fakeSessionStore) LoadAuthSession(p Platform) (AuthSession, bool) {
	sess, ok := s.sessions[p]
	return sess, ok
}

func (s *fakeSessionStore) SaveAuthSession(p Platform, sess AuthSession) {
	s.sessions[p] = sess
}

func (s *fakeSessionStore) DeleteAuthSession(p Platform) {
	delete(s.sessions, p)
}

// 导入登录态立刻生效：取消在飞的扫码、推进代次、换驱动 cookie、写 store、
// 点亮登录状态。空 cookie 是坏条目，整份不动。
func TestApplySession(t *testing.T) {
	store := &fakeSessionStore{sessions: map[Platform]AuthSession{}}
	SetSessionStore(store)
	t.Cleanup(func() { SetSessionStore(nil) })

	drv := &fakeQRDriver{}
	a := newQRAuth(Bilibili, drv)
	// 模拟一轮扫码在飞、还没落地。
	cancelled := false
	a.mu.Lock()
	a.seq = 7
	a.cancel = func() { cancelled = true }
	a.mu.Unlock()

	sess := AuthSession{Cookies: "SESSDATA=1", UID: "9", Name: "甲", Avatar: "https://a", RefreshToken: "rt"}
	a.ApplySession(sess)

	if !cancelled {
		t.Error("在飞的扫码没有被取消")
	}
	if a.currentSeq() != 8 {
		t.Error("代次没有推进：旧轮次的回调仍会写回来")
	}
	st := a.Auth()
	if !st.LoggedIn || st.Name != "甲" || st.Avatar != "https://a" {
		t.Error("状态没有切到导入的账号")
	}
	if drv.loaded != sess.Cookies || drv.token != sess.RefreshToken {
		t.Error("驱动没有换上导入的会话")
	}
	if got, ok := store.LoadAuthSession(Bilibili); !ok || got != sess {
		t.Error("会话没有写进 store")
	}

	a.ApplySession(AuthSession{})
	if a.Auth().Name != "甲" || a.currentSeq() != 8 {
		t.Error("空会话不该改动当前登录态")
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
