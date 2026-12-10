package applog

import "testing"

// 只设 MYGO_FRAME_STATS、不设 ALIVE_LOG_MYGO 时，帧统计行必须落盘。
//
// 这两个变量是一件事的两半：一个让框架量，一个让落盘这一层把行留下。少了后
// 半，双击启动的进程没有 stderr，帧统计写了也没人能看见——排障时看到的是
// "开了帧统计却一条都没有"。
func TestFrameStatsAloneKeepsItsLines(t *testing.T) {
	frame := []byte(`{"event":"stdlog","level":"info","msg":"std log","text":"mygo: frame 1 took 1.0 ms"}`)

	on := &sink{logMygo: frameStatsWanted("all")}
	if on.noise(frame) {
		t.Fatal("只开 MYGO_FRAME_STATS 时帧统计行被丢掉了")
	}
	// 两个都不开时它照旧被丢掉：那是 noise 的本意，不是缺陷。
	if (&sink{}).noise(frame) != true {
		t.Fatal("没开帧统计时这一行应当被丢掉")
	}
}

func TestFrameStatsWanted(t *testing.T) {
	for _, v := range []string{"", "0", "false", "off", "no", "  "} {
		if frameStatsWanted(v) {
			t.Fatalf("%q 应当算关", v)
		}
	}
	for _, v := range []string{"1", "true", "on", "all", "12", " 1 "} {
		if !frameStatsWanted(v) {
			t.Fatalf("%q 应当算开", v)
		}
	}
}
