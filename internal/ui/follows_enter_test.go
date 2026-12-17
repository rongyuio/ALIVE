package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 进关注页那一下要起一次自动刷新。
//
// 0.x 的 Shell 每帧重建，「进入关注页」的路由边沿写在构建体里就等于每帧跑；
// 1.0 的外壳只建一次，同一段留在构建体里只在启动那一帧跑过一次，之后从
// 首页切到关注页就再也不会自动刷新——边沿得留在帧循环里。lastRoute 是这条
// 边沿的闸门（真窗口里有 Win 时 FollowsEntered 接着起刷新）。
func TestEnteringFollowsRunsRouteEdge(t *testing.T) {
	a := newApp()
	a.setFollows([]FollowRecord{{Platform: "bilibili", RoomID: "1", Name: "甲"}})

	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()
	if a.lastRoute != routeHome {
		t.Fatalf("启动后 lastRoute = %q，应为首页", a.lastRoute)
	}

	a.Router.Push(routeFollows)
	tt.Frame()
	if a.lastRoute != routeFollows {
		t.Fatalf("切到关注页之后路由边沿没有跑：lastRoute 还是 %q", a.lastRoute)
	}

	a.Router.Back()
	tt.Frame()
	if a.lastRoute != routeHome {
		t.Fatalf("回到首页之后路由边沿没有跑：lastRoute 还是 %q", a.lastRoute)
	}
}
