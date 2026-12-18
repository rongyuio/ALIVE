package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"alive/internal/live"
)

// fakeAuth 是一份能记账的登录入口：只记动作，不发网络。
type fakeAuth struct {
	platform live.Platform
	state    live.AuthState
	begin    int
	refresh  int
	logout   int
	// applied 记下导入登录态时传进来的会话。
	applied []live.AuthSession
}

func (f *fakeAuth) Platform() live.Platform { return f.platform }
func (f *fakeAuth) Auth() live.AuthState    { return f.state }
func (f *fakeAuth) BeginLogin()             { f.begin++ }
func (f *fakeAuth) RefreshQRCode()          { f.refresh++ }
func (f *fakeAuth) Logout() {
	f.logout++
	f.state.LoggedIn = false
}
func (f *fakeAuth) ApplySession(sess live.AuthSession) {
	f.applied = append(f.applied, sess)
	if sess.Cookies != "" {
		f.state = live.AuthState{Platform: f.platform, LoggedIn: true, Name: sess.Name, Avatar: sess.Avatar}
	}
}
func (f *fakeAuth) SetAuthListener(func()) {}

// 顶栏账号入口的动作必须落在「这一屏属于的平台」上，不是建视图那一刻的
// 平台。切 tab 之后登录按钮还在同一棵 Show 分支里，外层捕获的 auth 不会
// 跟着换——这个用例把扫码动作的落点钉死。
func TestAuthButtonActsOnCurrentPlatformAfterSwitch(t *testing.T) {
	douyu := &fakeAuth{platform: live.Douyu, state: live.AuthState{Platform: live.Douyu, Status: ""}}
	bili := &fakeAuth{platform: live.Bilibili, state: live.AuthState{Platform: live.Bilibili, Status: ""}}
	prev := authFor
	authFor = func(p string) live.Authenticator {
		switch p {
		case "douyu":
			return douyu
		case "bilibili":
			return bili
		}
		return nil
	}
	t.Cleanup(func() { authFor = prev })

	a := newApp()
	a.setPlatform("douyu")
	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()

	if err := tt.Click("登录"); err != nil {
		t.Fatalf("点登录入口：%v", err)
	}
	if douyu.begin != 1 {
		t.Fatalf("斗鱼入口应发起一次扫码，实际 %d", douyu.begin)
	}
	if !tt.HasText("登录 斗鱼") {
		t.Fatalf("面板标题应是斗鱼：%v", tt.Texts())
	}

	// 切到 B 站：面板按设计收起，按钮重画。再点开时动作必须落在 B 站。
	switchTabThroughUI(t, tt, "B站")
	if err := tt.Click("登录"); err != nil {
		t.Fatalf("切平台后点登录入口：%v", err)
	}
	if bili.begin != 1 {
		t.Fatalf("B站入口应发起一次扫码，实际 %d", bili.begin)
	}
	if douyu.begin != 1 {
		t.Fatalf("切平台后不该再动斗鱼的入口，实际 %d", douyu.begin)
	}
	if !tt.HasText("登录 B站") {
		t.Fatalf("面板标题应换成 B站：%v", tt.Texts())
	}
}

// 已登录时退出登录同样要落在当前平台。旧代码里 auth 被建视图那一刻捕获，
// 切到另一家后点退出退的是上一家。
func TestAuthLogoutActsOnCurrentPlatform(t *testing.T) {
	douyu := &fakeAuth{platform: live.Douyu, state: live.AuthState{Platform: live.Douyu, LoggedIn: true, Name: "斗鱼用户"}}
	bili := &fakeAuth{platform: live.Bilibili, state: live.AuthState{Platform: live.Bilibili, LoggedIn: true, Name: "B站用户"}}
	prev := authFor
	authFor = func(p string) live.Authenticator {
		switch p {
		case "douyu":
			return douyu
		case "bilibili":
			return bili
		}
		return nil
	}
	t.Cleanup(func() { authFor = prev })

	a := newApp()
	a.setPlatform("douyu")
	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()

	if err := tt.Click("账号"); err != nil {
		t.Fatalf("点账号入口：%v", err)
	}
	switchTabThroughUI(t, tt, "B站")
	if err := tt.Click("账号"); err != nil {
		t.Fatalf("切平台后点账号入口：%v", err)
	}
	if err := tt.Click("退出登录"); err != nil {
		t.Fatalf("点退出登录：%v", err)
	}
	if bili.logout != 1 || douyu.logout != 0 {
		t.Fatalf("退出应落在 B站，实际 bili=%d douyu=%d", bili.logout, douyu.logout)
	}
}

// switchTabThroughUI 点顶栏 tab 并推进到切平台真正落地：mock 下目标平台
// 没有首屏缓存，要等满 platformSwitchTries 次才切。
func switchTabThroughUI(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("切到 %s tab：%v", label, err)
	}
	for range 16 {
		tt.Advance(60 * time.Millisecond)
		tt.Frame()
	}
}
