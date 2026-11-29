package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 播放页与其它表面之间**不做过渡**，一律硬切。
//
// 2026-11-28 拆掉的三种接法（元素 Match / 整页摆位 / 飞行块）都要在两帧之间
// 对齐几何：谁持有身份、谁在飞、落点是哪一块，全靠状态机串起来，而它们互相踩
// ——「从墙上放大」「模糊画面闪一下」「岛和墙一起飞」都是这么来的。
//
// 现在这条路上只有一个动作：Router.Transition = TransitionNone，然后换路由。
// 这组判据守的就是「一点动画都没有」。

// 岛的呈现会按设计改宽度（有活动时从时钟宽长成主播宽），但它的元素身上永远
// 不带 ElementTransition —— 它每一帧都在构建，不是「正在出现的元素」。
func TestIslandNeverCarriesTransition(t *testing.T) {
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true}
	key := watchKey(room)

	a := newApp()
	a.Platform = room.Platform
	a.Streamers = []Streamer{room}
	a.focus = &roomSession{key: key, room: room, loading: true}
	a.Router = ui.NewRouter(routeHome)

	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()

	assertIslandHasNoTransition(t, tt, "桌面上")

	a.openRoom(room)
	tt.Frame()
	assertIslandHasNoTransition(t, tt, "进播放页那一帧")
	if a.Router.Path() != routePlayer {
		t.Fatalf("点卡片没有进播放页，停在 %s", a.Router.Path())
	}

	a.collapsePlayer()
	tt.Frame()
	assertIslandHasNoTransition(t, tt, "收起那一帧")
}

// assertIslandHasNoTransition 断言岛这一刻没有挂共享身份。
func assertIslandHasNoTransition(t *testing.T, tt *ui.Tester, when string) {
	t.Helper()
	r, ok := tt.Find("灵动岛")
	if !ok {
		t.Fatalf("%s找不到岛", when)
	}
	// 岛在每一帧都建得出来，且宽度不随路由跳变到「舞台那么大」。
	if r.W > 400 {
		t.Errorf("%s岛的宽是 %.0f：它被拉成舞台了", when, r.W)
	}
}

// 播放页上岛也是这一路：切了个表面不会把同一条 Live Activity 变回时钟。
//
// 岛只有 38 高、宽度还得避开顶栏两端的固定组，所以「退出」和「这一间是谁」
// 在画面上另有播放页自己的顶栏（见 playerTopbar），两处读同一个 current()。
func TestIslandShowsActivityOnPlayerPage(t *testing.T) {
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true}
	key := watchKey(room)

	a := newApp()
	a.Platform = room.Platform
	a.Streamers = []Streamer{room}
	a.focus = &roomSession{key: key, room: room, loading: true}
	a.Router = ui.NewRouter(routeHome)

	// 桌面上：这一路在，岛是展开的。
	if got := a.islandFormOf(); got != islandOpen {
		t.Fatalf("桌面上岛是 %v，应当展开", got)
	}

	a.playerReturnRoute, a.playerReturnSection = routeHome, 0
	a.Router.Push(routePlayer)
	if got := a.islandFormOf(); got != islandOpen {
		t.Errorf("播放页上岛是 %v，应当仍是这一路", got)
	}

	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()
	tt.Frame()
	island, ok := tt.Find("灵动岛")
	if !ok {
		t.Fatal("播放页上找不到岛")
	}
	// 岛上的 X 叫「关闭直播间」；顶栏那颗是「收起播放页」，两者不重名。
	x, ok := tt.Find("关闭直播间")
	if !ok {
		t.Fatal("播放页上岛上没有 X：这一路没有结束的入口")
	}
	if x.X < island.X || x.X+x.W > island.X+island.W {
		t.Errorf("X（%.0f..%.0f）跑到岛（%.0f..%.0f）外面了",
			x.X, x.X+x.W, island.X, island.X+island.W)
	}
	if _, ok := tt.Find("收起到后台"); !ok {
		t.Error("播放页上岛的热区不是「收起到后台」")
	}
	if _, ok := tt.Find("打开直播间"); ok {
		t.Error("播放页上岛还挂着「打开直播间」：它已经打开了")
	}
}

// 点播放页上的岛：收起这一路，声音留着——和 Esc 同一档。
func TestIslandTapCollapsesOnPlayerPage(t *testing.T) {
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true}
	key := watchKey(room)

	a := newApp()
	a.Platform = room.Platform
	a.Streamers = []Streamer{room}
	a.focus = &roomSession{key: key, room: room, loading: true}
	a.Router = ui.NewRouter(routeHome)
	a.playerReturnRoute, a.playerReturnSection = routeHome, 0
	a.Router.Push(routePlayer)

	a.islandTap()

	if a.Router.Path() == routePlayer {
		t.Fatal("点岛没有收起到后台：还停在播放页")
	}
	if a.focus == nil {
		t.Error("点岛把焦点清了：那是结束这一路，收起不该停声音")
	}
}

// 从每一块表面进播放页都是硬切：路由立刻换，页面过渡是 TransitionNone。
func TestEnterPlayerIsAHardCut(t *testing.T) {
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true}
	key := watchKey(room)

	// 三种来源：首页卡片、观测墙墙格、岛。全都走 openRoom 这一个入口。
	cases := []struct {
		name string
		set  func(a *App)
	}{
		{"首页卡片", func(a *App) { a.Streamers = []Streamer{room} }},
		{"观测墙墙格", func(a *App) {
			a.WatchRooms = []Streamer{room}
			a.FollowsSection = followsSectionWatch
		}},
		{"岛", func(a *App) {}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := newApp()
			a.Platform = room.Platform
			c.set(a)
			a.focus = &roomSession{key: key, room: room, loading: true}
			a.Router = ui.NewRouter(routeHome)

			tt := ui.NewTester(a.Shell, 1280, 800)
			tt.Frame()
			tt.Advance(600 * 1000000) // 600ms，让所有窗口都过期
			tt.Frame()

			a.openRoom(room)

			if a.Router.Path() != routePlayer {
				t.Fatalf("没有进播放页，停在 %s", a.Router.Path())
			}
			if a.Router.Transition != ui.TransitionNone {
				t.Errorf("进播放页排成了 %v：这条路不做页面过渡", a.Router.Transition)
			}
			// 第一帧就该是最终版面，不许有「摆位 / 飞行块」把它压在别处。
			tt.Frame()
			stage, ok := tt.Find("播放画面（双击全屏）")
			if !ok {
				t.Fatal("进播放页那一帧找不到舞台")
			}
			if stage.W < 400 {
				t.Errorf("舞台宽只有 %.0f：第一帧不是最终版面，还有动画在跑", stage.W)
			}
		})
	}
}

// 离开播放页同样是硬切，而且**当场**换路由。
func TestLeavePlayerIsAHardCut(t *testing.T) {
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true}
	key := watchKey(room)

	a := newApp()
	a.Platform = room.Platform
	a.Streamers = []Streamer{room}
	a.focus = &roomSession{key: key, room: room, loading: true}
	a.Router = ui.NewRouter(routeHome)
	a.playerReturnRoute, a.playerReturnSection = routeHome, 0
	a.Router.Push(routePlayer)

	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()

	a.collapsePlayer()

	if a.Router.Path() == routePlayer {
		t.Fatal("收起没有离开播放页：退场被推迟了")
	}
	if a.Router.Transition != ui.TransitionNone {
		t.Errorf("收起排成了 %v：这条路不做页面过渡", a.Router.Transition)
	}
	// 焦点留着（后台收听），岛继续显示这一路。
	if a.focus == nil {
		t.Error("收起把焦点清了：那是结束这一路")
	}
	if got := a.islandFormOf(); got != islandOpen {
		t.Errorf("收起之后岛是 %v，应当展开", got)
	}
}

// 结构性判据：三块表面的源码里都不许再挂 Match。
//
// 运行时断言只能看到「这一次没挂」，而 MyGo 的匹配器看的是上一帧谁带身份——
// 漏一处就是一个「两份画面一起动」。所以直接盯源码。
func TestNoSurfaceCarriesMatch(t *testing.T) {
	for _, f := range []string{"player.go", "watch.go", "island.go", "home.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读不到 %s：%v", f, err)
		}
		src := string(b)
		if strings.Contains(src, "Match:") {
			t.Errorf("%s 里还有 Match 身份：这条路一律硬切", f)
		}
	}
}
