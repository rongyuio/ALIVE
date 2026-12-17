package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 离开播放页的两次请求都要生效，谁也不能吞掉谁。
//
// 以前 transitionMatch 那条路要把 action 推迟两趟构建（exitArm + buildSeq
// 比较），这期间第二次「离开播放页」被整条丢弃：Esc（收起）之后紧接着点
// 岛上的 X（真关），X 消失、焦点还留着、这一路继续出声。
//
// 现在没有推迟：每一次请求都在当场执行。这条测的是那个结果本身——先收起，
// 再关掉，两次都发生了。
func TestLeaveRequestsBothApply(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲"}
	s := &roomSession{key: watchKey(room), room: room}
	a.watch.init()
	a.watch.sessions[s.key] = s
	a.focus = s

	a.Router = ui.NewRouter(routeFollows)
	a.setFollowsSection(followsSectionWatch)
	a.setWatchRooms([]Streamer{room})
	a.playerReturnRoute, a.playerReturnSection = routeFollows, followsSectionWatch
	a.Router.Push(routePlayer)

	// 第一次：收起（Esc）。焦点留着，退回观测墙。
	a.collapsePlayer()
	if a.focus != s {
		t.Fatal("收起把焦点清掉了：这一路应该继续出声")
	}
	if a.Router.Path() == routePlayer {
		t.Fatal("收起没有离开播放页")
	}

	// 第二次：真关（岛上的 X）。焦点必须清掉。
	a.closeFocus()
	if a.focus != nil {
		t.Fatal("第二次请求被吞掉了：关掉之后焦点还在，这一路继续出声")
	}
}

// 「死焦点」判据不许依赖 stream 这个可选字段。
//
// 很多路径根本不填 stream，`stream.RoomID != ""` 恒假——「没有引擎、没在取流、
// 也没在加载」的焦点会留在岛上，岛显示一条不存在的路。
//
// 收尾从 backgroundEnter（全尺寸边沿）挪到了 tickActivity（每帧观察，构建
// 之前跑）：离开播放页只是它的一种情形，不是唯一入口。
func TestTickActivityDropsDeadFocusWithoutStream(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "p", RoomID: "1", Name: "房"}
	s := &roomSession{key: "p|1", room: room, offline: true} // 没有 stream，也没引擎
	a.watch.init()
	a.focus = s
	a.Router = ui.NewRouter(routeHome)

	a.tickActivity()

	if a.focus != nil {
		t.Fatal("没有引擎、没在取流、已落终态的焦点还留在岛上")
	}
}

// 在播放页上不收：那一页自己画错误层、有「重试」。
func TestTickActivityKeepsDeadFocusOnPlayerPage(t *testing.T) {
	a := newApp()
	room := Streamer{Platform: "p", RoomID: "1", Name: "房"}
	s := &roomSession{key: "p|1", room: room, offline: true}
	a.watch.init()
	a.focus = s
	a.Router = ui.NewRouter(routePlayer)

	a.tickActivity()

	if a.focus == nil {
		t.Fatal("播放页上的死焦点被收掉了：错误层和重试一起消失")
	}
}

// 从播放页换 tab 是**替换**那一页，不往历史里压一条 /player。
//
// 压栈的话，退回去会落进那条已经没有焦点的记录（Esc 在别处收掉焦点之后，
// 它就是一张空白的播放页）；播放页本来就是临时表面，离开它就该把它从历史
// 里换掉。
func TestTabSwitchFromPlayerLeavesNoPlayerEntry(t *testing.T) {
	a := newApp()
	a.Router.Push(routePlayer)

	a.pushPage(routeHome)
	if got := a.Router.Path(); got != routeHome {
		t.Fatalf("换 tab 之后路由 = %q，应为 %q", got, routeHome)
	}

	a.Router.Back()
	if got := a.Router.Path(); got == routePlayer {
		t.Fatal("退回去又进了播放页：换 tab 把 /player 留在了历史里")
	}
}
