package ui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"alive/internal/appdir"
)

// 成功拍出快照之后 dirty 必须清掉，没有新改动就不许再拍第二份。
//
// 名字里曾经写的是「序列化失败也要留住 dirty」——那个分支从测试里**到不了**：
// persisted 全是基本类型，造不出不可序列化的状态。它能验的只有成功这一半，
// 失败那一半（先 marshal 再清 dirty）靠读代码看，不假装有测试守着。
func TestStateSnapshotClearsDirtyOnSuccess(t *testing.T) {
	a := newApp()
	a.markDirty()
	data, _, ok := a.stateSnapshot()
	if !ok || len(data) == 0 {
		t.Fatal("正常快照应该成功")
	}
	if a.stateDirty {
		t.Error("成功写出之后 dirty 还立着：会无限重写")
	}
	// 再来一次：没有新改动就不该有快照
	if _, _, ok := a.stateSnapshot(); ok {
		t.Error("没有改动却拍出了快照")
	}
}

// 快照里塞的必须是拷贝，不是活 map / 活切片。
//
// 以前直接把 a.roomChoices / a.PlatformOrder 放进去，靠「同一函数里同步
// marshal」才没炸——谁把 marshal 挪进 goroutine 就是数据竞争。
func TestStateSnapshotCopiesLiveCollections(t *testing.T) {
	a := newApp()
	a.setPlatformOrder([]string{"bilibili", "douyu"})
	a.roomChoices = map[string]roomChoice{"bilibili|1": {}}

	a.markDirty()
	data, _, ok := a.stateSnapshot()
	if !ok {
		t.Fatal("拍不出快照")
	}

	// 拍完之后改活值：快照里必须是拍那一刻的内容。
	a.getPlatformOrder()[0] = "huya"
	a.roomChoices["bilibili|2"] = roomChoice{}

	var got struct {
		PlatformOrder []string              `json:"platformOrder"`
		RoomChoices   map[string]roomChoice `json:"roomChoices"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("快照解不开：%v", err)
	}
	if len(got.PlatformOrder) != 2 || got.PlatformOrder[0] != "bilibili" {
		t.Errorf("PlatformOrder 是活切片：快照里变成了 %v", got.PlatformOrder)
	}
	if _, extra := got.RoomChoices["bilibili|2"]; extra {
		t.Error("RoomChoices 是活 map：拍完之后加进去的键出现在了快照里")
	}
}

// 写盘只往新写：后拍的快照先落盘之后，先拍的那份必须被丢掉。
//
// 两次快照各起一个 goroutine 抢同一把锁。先拍的那份被调度得晚就会后写盘，
// state.json 回退到旧状态——用户看到的是「刚改的设置重启后没了」。
func TestWriteStateNeverGoesBackwards(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := appdir.Init(); err != nil {
		t.Skipf("拿不到配置目录：%v", err)
	}
	a := newApp()

	newer := []byte(`{"v":"new"}`)
	older := []byte(`{"v":"old"}`)

	// 先写新的（seq 2），再写旧的（seq 1）：旧的必须被丢。
	a.writeState(2, newer)
	a.writeState(1, older)

	got, err := os.ReadFile(statePath())
	if err != nil {
		t.Fatalf("读回 state.json 失败：%v", err)
	}
	if string(got) != string(newer) {
		t.Fatalf("盘上是 %s，应为 %s：旧快照把新快照覆盖了", got, newer)
	}
}

// markDirty 排上的定时器必须留句柄，快照时取消。
//
// 不取消的话 FlushState 之后它到点还会异步写一次——进程随时先退出，那次写盘
// 悬空，state.json 可能被写出一份「关窗之后」的半新状态。
func TestStateSnapshotCancelsPendingTimer(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	// 必须自己 Init：appdir 的根目录是包级变量，不清一次就继承上一个用例留下的
	// 临时目录（那个目录这时已经被删了）。t.Setenv 单独用在这里不成立。
	if err := appdir.Init(); err != nil {
		t.Skipf("拿不到配置目录：%v", err)
	}

	a := newApp()
	a.Win = new(mygo.Window)
	a.markDirty()
	if a.stateTimer == nil {
		t.Fatal("前提不成立：markDirty 没排定时器")
	}
	if _, _, ok := a.stateSnapshot(); !ok {
		t.Fatal("前提不成立：dirty 状态下拍不出快照")
	}
	if a.stateTimer != nil {
		t.Error("快照之后定时器还立着：到点会再异步写一次盘")
	}
}

// 解不开的 state.json 必须挪到一边，不许被下一批默认值就地覆盖。
//
// 用户报「设置全没了」时，唯一能捞回关注、订阅、观测墙的就是原文件。以前
// 它只是解析失败、留在原地，等第一次保存写下去就永远没了。
func TestCorruptStateIsQuarantinedBesideDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := appdir.Init(); err != nil {
		t.Skipf("拿不到配置目录：%v", err)
	}
	path := statePath()
	if path == "" {
		t.Skip("拿不到状态文件路径")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Skipf("建不了目录：%v", err)
	}
	broken := []byte(`{"subscriptions":[{"platformID":"bilibili"`)
	if err := os.WriteFile(path, broken, 0o644); err != nil {
		t.Skipf("写不了 state.json：%v", err)
	}

	a := newApp()
	a.restore() // 坏文件：这一轮用默认值

	got, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("坏掉的 state.json 没留备份：%v", err)
	}
	if !bytes.Equal(got, broken) {
		t.Fatalf("备份内容不是原来那份：%q", got)
	}

	// 之后默认值落盘，写的是新文件，不是把用户那份截断。
	//
	// 写盘水位是包级的，同一进程里别的用例把它抬过；这里要验的是「先拍一份
	// 再写下去」，不带这层跨用例的先后关系，所以先把水位放回 0。
	stateMu.Lock()
	stateWriteSeq = 0
	stateMu.Unlock()
	a.setDefaultVolume(0.25)
	a.markDirty()
	a.FlushState()
	fresh, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("新状态没写出来：%v", err)
	}
	if !strings.Contains(string(fresh), `"volume": 0.25`) {
		t.Errorf("新写出的状态不是这一轮的默认值：%s", fresh)
	}
}

// 音量读回来在入口钳一次：手改过的文件写多少，都只认 [0,1]。
func TestRestoreClampsVolume(t *testing.T) {
	a := seedState(t, `{"volume":7.5,"watchRooms":[{"platform":"bilibili","roomId":"1","volume":-3}]}`)
	if a.getDefaultVolume() != 1 {
		t.Errorf("DefaultVolume 是 %v，应钳到 1", a.getDefaultVolume())
	}
	if v := a.watch.volumes["bilibili|1"]; v != 0 {
		t.Errorf("墙格音量是 %v，应钳到 0", v)
	}
}
