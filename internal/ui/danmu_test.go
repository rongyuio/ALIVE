package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"alive/internal/live"
	"alive/internal/theme"
)

// testDanmuApp 是只带字号和滚动时长的测试 App（原先用结构体字面量写这两项，
// 现在它们是信号，经写口落进去）。
func testDanmuApp(font float32, dur time.Duration) *App {
	a := &App{}
	a.setDanmuFont(font)
	a.setDanmuDur(dur)
	return a
}

// TestDanmuKeepsRollingRegardlessOfVideoState 钉住「飘屏的时间轴就是墙钟」。
//
// 弹幕是聊天流的投影，只跟聊天连接的生死走。视频在播、用户暂停、缓冲、
// 下播都只是视频那一路的状态，跟聊天无关；不管哪一档，一条弹幕走满 Dur
// 就该离场。以前时钟读 focusPlaying()，下播把 playing 放下后整片弹幕冻在
// 画面上永不离场。
func TestDanmuKeepsRollingRegardlessOfVideoState(t *testing.T) {
	base := time.Unix(1000, 0)
	offline := func() *roomSession {
		s := &roomSession{key: "bilibili|1"}
		// markSessionOffline 落下的那一档。
		s.offline, s.err, s.playing = true, "主播暂时没有开播", false
		return s
	}
	states := []struct {
		name  string
		focus *roomSession
	}{
		{name: "在播", focus: &roomSession{key: "bilibili|1", playing: true}},
		{name: "用户暂停", focus: &roomSession{key: "bilibili|1", playing: false}},
		{name: "已下播", focus: offline()},
		{name: "无焦点", focus: nil},
	}
	for _, st := range states {
		t.Run(st.name, func(t *testing.T) {
			now := base
			a := testDanmuApp(danmuFontSize, danmuDuration)
			a.clock = func() time.Time { return now }
			a.focus = st.focus
			a.Danmu = []danmuLine{{Text: "还在飞", Born: now, Dur: danmuDuration}}
			now = base.Add(danmuDuration)
			a.tickDanmu()
			if len(a.Danmu) != 0 {
				t.Fatalf("%s：走满 Dur 的弹幕还留在画面上，飘屏被冻住了", st.name)
			}
		})
	}
}

// TestDanmuEntersFlightRegardlessOfVideoState 钉住上屏闸门不读视频状态。
//
// 聊天连接还在，新消息就该进飞行层；下播/暂停时新弹幕不进飞行层，右侧
// 面板却在滚，两块数据就对不上。
func TestDanmuEntersFlightRegardlessOfVideoState(t *testing.T) {
	now := time.Unix(1000, 0)
	cases := []struct {
		name    string
		playing bool
		offline bool
	}{
		{name: "在播", playing: true},
		{name: "用户暂停", playing: false},
		{name: "已下播", playing: false, offline: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := newApp()
			a.clock = func() time.Time { return now }
			a.focus = &roomSession{
				key:     "bilibili|1",
				room:    Streamer{Platform: "bilibili", RoomID: "1"},
				playing: c.playing,
				offline: c.offline,
			}
			a.applyDanmu(a.media.danmuSeq, live.Danmu{Content: "还在聊"})
			if len(a.Danmu) != 1 {
				t.Fatalf("%s：新弹幕没进飞行层", c.name)
			}
			if len(a.DanmuLog) != 1 {
				t.Fatalf("%s：历史也没记上", c.name)
			}
		})
	}
}

// TestDanmuFlightStaysSmoothWhenChatFloods 钉住「弹幕量大时画面一阵一阵」这条。
//
// 飞行上限 40 条、寿命 10s，长期能过的只有 4 条/秒。只看「在飞数到没到
// 40」的闸门会让入场成团：一瞬间灌满 40 条，之后整整 10s 一条都进不来，
// 直到最早那批一起到期才又放开、又一瞬间灌满。屏幕上一队 40 条挤着扫过去，
// 然后空等十秒——用户看到的就是阵发。这里按 100 条/秒灌 30 秒，断言稳态
// 后每秒入场数贴着 4，而不是 40 与 0 交替。
func TestDanmuFlightStaysSmoothWhenChatFloods(t *testing.T) {
	const (
		perSec  = 100
		seconds = 30
	)
	base := time.Unix(1000, 0)
	now := base
	a := newApp()
	a.clock = func() time.Time { return now }
	a.focus = &roomSession{
		key:  "bilibili|1",
		room: Streamer{Platform: "bilibili", RoomID: "1"},
	}

	// 每 10ms 来一条（100 条/秒），每 3 条（约 33ms）清一次已经飞完的，
	// 和真实的 33ms ticker 同拍。
	var admitted [seconds]int
	for i := range seconds * perSec {
		now = base.Add(time.Duration(i) * time.Second / perSec)
		before := len(a.Danmu)
		a.applyDanmu(a.media.danmuSeq, live.Danmu{Content: "冲"})
		if len(a.Danmu) > before {
			admitted[i/perSec]++
		}
		if i%3 == 2 {
			a.tickDanmu()
		}
	}
	for s := 15; s < seconds; s++ {
		if admitted[s] < 3 || admitted[s] > 5 {
			t.Fatalf("第 %d 秒进了 %d 条，稳态应是每秒约 4 条（40 条 / 10s）而不是成团；每秒入场数=%v",
				s, admitted[s], admitted)
		}
	}
	live := 0
	for _, d := range a.Danmu {
		if !d.Born.After(now) {
			live++
		}
	}
	if live < 28 || live > danmuFlyMax {
		t.Fatalf("稳态在飞 %d 条，应当贴着上限 %d", live, danmuFlyMax)
	}
}

// TestDanmuSparseChatNeverDropped 钉住「没超量时一条都不许丢」。
//
// 入场摊平只该在大流量时削峰，不该给普通房间的聊天上闸：1 条/秒一直
// 低于上限撑得住的速度，每一条都得进飞屏层。
func TestDanmuSparseChatNeverDropped(t *testing.T) {
	base := time.Unix(1000, 0)
	now := base
	a := newApp()
	a.clock = func() time.Time { return now }
	a.focus = &roomSession{
		key:  "bilibili|1",
		room: Streamer{Platform: "bilibili", RoomID: "1"},
	}
	var admitted int
	var total int
	for s := range 20 {
		now = base.Add(time.Duration(s) * time.Second)
		before := len(a.Danmu)
		a.applyDanmu(a.media.danmuSeq, live.Danmu{Content: "聊"})
		if len(a.Danmu) > before {
			admitted++
		}
		total++
		a.tickDanmu()
	}
	if admitted != total {
		t.Fatalf("每秒 1 条也被丢了 %d 条（进了 %d / 共 %d）", total-admitted, admitted, total)
	}
}

// TestDanmuImageSpansTracks 钉住「图片弹幕和文字弹幕不重叠」这条。
//
// 缺陷的成因是几何的：轨道高度曾经是常量 30px（按默认字号 20 算死），而纯图
// 弹幕的高度是字号 × danmuStickerScale = 20 × 2.8 = 56px。一张 56px 的图排在
// 30px 的轨道里，上下各溢出 13px，正好压住相邻轨道上那行字。
//
// 所以断言不看「分到了第几轨」，而是看**纵向区间不相交**：这才是用户看到的
// 那件事。图片占几条轨道由 danmuLaneSpan 算，分配器必须把连续几条一起占掉。
func TestDanmuImageSpansTracks(t *testing.T) {
	const font = danmuFontSize // 20
	lane := danmuLaneH(font)
	img := danmuLine{Emotes: []live.Emote{{URL: "u", Width: 1, Height: 1}}}
	text := danmuLine{Text: "这是一条文字弹幕"}

	imgSpan := danmuLaneSpan(img, font)
	textSpan := danmuLaneSpan(text, font)
	if textSpan != 1 {
		t.Errorf("文字弹幕 span = %d，应当只占 1 条轨道", textSpan)
	}
	// 图片高 56、轨道 30，至少要占 2 条才装得下。
	if imgSpan < 2 {
		t.Fatalf("纯图弹幕 span = %d，56px 的图排在 %vpx 的轨道里会压到相邻轨道", imgSpan, lane)
	}
	if got := imgSpan * int(lane); float32(got) < danmuHeightEstimate(img, font) {
		t.Errorf("图片占 %d 条轨道 = %dpx，装不下 %vpx", imgSpan, got, danmuHeightEstimate(img, font))
	}

	// 轨道高度必须跟着字号走，否则调大字号之后文字自己也会溢出。
	for _, f := range []float32{danmuFontSize, 32, 48} {
		if h := danmuLaneH(f); h < f {
			t.Errorf("字号 %v 的轨道高度 %v 比一行字还矮", f, h)
		}
	}
}

// TestDanmuImageTakesConsecutiveTracks 钉住「占多条轨道时整段一起占」：
// 图片占了 track 和 track+1，下一条弹幕就不能再被分到 track+1。
func TestDanmuImageTakesConsecutiveTracks(t *testing.T) {
	const font = danmuFontSize
	a := testDanmuApp(font, danmuDuration)
	a.danmuTracks = 8
	a.danmuStageW = 1200

	img := danmuLine{Emotes: []live.Emote{{URL: "u", Width: 100, Height: 100}}}
	text := danmuLine{Text: "字"}
	span := danmuLaneSpan(img, font)
	now := time.Now()

	first := a.takeDanmuTrack(now, danmuWidthEstimate(img, font), span)
	// 同一瞬间再来一条文字弹幕：它不能落在 first 占用的任何一条轨道上。
	second := a.takeDanmuTrack(now, danmuWidthEstimate(text, font), 1)
	if second >= first && second < first+span {
		t.Errorf("图片占了轨道 %d..%d，文字却被分到其中的 %d——图会压住它",
			first, first+span-1, second)
	}
}

// TestDanmuImageDoesNotCoverText 是「图片弹幕和文字弹幕重叠」的回归判据。
//
// 判据必须是二维的：**x 与 y 同时相交才算视觉重叠**。同一条轨道上前后两条
// 弹幕纵向本来就相交，靠 x 错开——那正是追尾模型在做的事；只比纵向会把
// 正常情形全部误报成缺陷（我第一版测试就是这么错的）。
//
// 真正的缺陷是几何的：纯图弹幕高 字号×2.8 = 56px，而轨道只有 30px。它排在
// 一条轨道里，上下各溢出 13px 压进相邻轨道，而相邻轨道上的文字跟它 x 是
// 错开的也躲不掉——因为图片**纵向**盖过来了。
//
// 修法是让图片按高度占多条轨道（danmuLaneSpan）。这条测试按真实时序推进，
// 逐对检查飞行中的弹幕矩形是否二维相交。
func TestDanmuImageDoesNotCoverText(t *testing.T) {
	const font = danmuFontSize
	const S = 1425.0
	const viewH = 893.0
	lane := danmuLaneH(font)
	D := danmuDuration.Seconds()

	img := danmuLine{Emotes: []live.Emote{{URL: "u", Width: 64, Height: 64}}}
	txt := danmuLine{Text: "一条文字弹幕在这里"}

	// 纯图弹幕必须按高度占多条轨道，否则它就会纵向溢出。
	if span := danmuLaneSpan(img, font); span < 2 {
		t.Fatalf("纯图弹幕 span = %d，高 %vpx 排在 %vpx 的轨道里会溢出到相邻轨道",
			span, danmuHeightEstimate(img, font), lane)
	}

	type flying struct {
		born time.Time
		y, h float64
		w    float64
	}

	for _, every := range []int{1, 3, 0} { // 全是图 / 每三条一图 / 全是字
		a := testDanmuApp(font, danmuDuration)
		a.danmuStageW = S
		a.danmuTracks = int(viewH * danmuAreaFrac / lane)

		var up []flying
		base := time.Now()
		const interval = 200 * time.Millisecond
		total := int(20 * time.Second / interval)

		for i := range total {
			now := base.Add(time.Duration(i) * interval)
			keep := up[:0]
			for _, b := range up {
				if now.Sub(b.born) < danmuDuration {
					keep = append(keep, b)
				}
			}
			up = keep
			if len(up) >= danmuFlyMax {
				continue
			}

			d := txt
			if every > 0 && i%every == 0 {
				d = img
			}
			w := float64(danmuWidthEstimate(d, font))
			tr := a.takeDanmuTrack(now, float32(w), danmuLaneSpan(d, font))
			h := float64(danmuHeightEstimate(d, font))
			y := float64(tr)*float64(lane) + 16

			for _, b := range up {
				if !(y < b.y+b.h && b.y < y+h) {
					continue // 纵向不相交，不可能重叠
				}
				dtA := now.Sub(b.born).Seconds()
				xa := S - (dtA/D)*(S+b.w)
				xb := S
				if xa < xb+w && xb < xa+b.w {
					t.Fatalf("every=%d 第 %d 条：纵向 y[%.0f,%.0f] 与 y[%.0f,%.0f] 相交，横向也相交——图压住了字",
						every, i, y, y+h, b.y, b.y+b.h)
				}
			}
			up = append(up, flying{now, y, h, w})
		}
	}
}

// 平台下发的弹幕颜色是原始字符串，ui.Hex 遇到坏值会 panic。
//
// 现在四个平台都把它规整成 #RRGGBB，所以打不崩——但那是"上游替你校验"的
// 运气，不是这一层的不变量。任何新平台/新字段一透传原始字符串就是必崩，
// 而且崩在构建路径上，整窗挂掉。
func TestDanmuColorRejectsGarbage(t *testing.T) {
	fallback := theme.TextPrimary()
	for _, bad := range []string{"#GGGGGG", "red", "1", "#12345", "#1234567", "rgb(1,2,3)"} {
		t.Run(bad, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("颜色 %q 让 danmuColor panic 了：%v", bad, r)
				}
			}()
			got := danmuColor(danmuLine{Color: bad}, true, fallback)
			if got != fallback {
				t.Errorf("坏颜色 %q 没有回落到 fallback，得到 %v", bad, got)
			}
		})
	}
	// 正常值照旧生效：别把守卫写成永远回落。
	good := danmuColor(danmuLine{Color: "#ff8800"}, true, fallback)
	if good == fallback {
		t.Error("合法的平台色被守卫吞掉了")
	}
}

// 弹幕时长为 0 时不许算出 NaN。
//
// Dur <= 0 时 0/0 是 NaN，而 `p < 0` 和 `p > 1` 对 NaN 都为假——NaN 会一路
// 塞进 Absolute().Left(x)，元素位置成了 NaN。
func TestDanmuProgressGuardsZeroDuration(t *testing.T) {
	now := time.Now()
	for _, dur := range []time.Duration{0, -time.Second} {
		p := danmuProgress(now, now.Add(-time.Second), dur)
		if p != p { // NaN 自己不等于自己
			t.Fatalf("dur=%v 算出了 NaN", dur)
		}
		if p != 1 {
			t.Errorf("dur=%v 时进度 = %v，应为 1（当作已走完）", dur, p)
		}
	}
	// 正常情形不变：走了 5 秒 / 共 10 秒 = 0.5。
	born := now.Add(-5 * time.Second)
	if p := danmuProgress(now, born, 10*time.Second); p < 0.45 || p > 0.55 {
		t.Errorf("正常进度算错了：%v", p)
	}
}

// 弹幕推动器的状态迁移必须在锁里做，且退出前要在锁里再确认一次 active。
//
// 原来是「active=true 再 CAS(loop false→true)」，退出时把 loop 放回 false。
// stop→start 撞在旧 goroutine「已读到 active=false、还没跑到 defer」的窗口里，
// CAS 失败就 return，随后旧循环退出并置 loop=false——没有任何 goroutine 在跑
// 而 active 为 true，弹幕冻住，只能等下一次构建再拉起。
//
// 这条是**结构判据**，不是行为判据，而且我认这个例外：要复现它得在窗口里
// 反复 stop/start 撞调度，测试要么靠概率、要么靠 sleep（仓库不许）。并发不变式
// 在这里只能这样守——但别把它当行为测试看，行为那一半（弹幕真的还在推进）在
// 没有任何 goroutine 跑的时候也「通过」。
func TestDanmuLoopStateMigratesUnderLock(t *testing.T) {
	body := funcBody(t, "danmu.go", "func (a *App) ensureDanmuLoop()")
	if strings.Contains(body, "CompareAndSwap") {
		t.Error("还在用 CAS 抢闸门：stop→start 的窗口里会留下没人跑的推动器")
	}
	if !strings.Contains(body, "a.danmu.startMu.Lock()") {
		t.Error("状态迁移没有持锁")
	}
	// 退出路径必须在锁里再确认 active。
	before, _, ok := strings.Cut(body, "a.danmu.running = false")
	if !ok {
		t.Fatal("找不到退出路径")
	}
	if !strings.Contains(before, "if a.danmu.active.Load() {") {
		t.Error("退出前没有在锁里再确认 active")
	}

	stop := funcBody(t, "danmu.go", "func (a *App) stopDanmuLoop()")
	if !strings.Contains(stop, "a.danmu.startMu.Lock()") {
		t.Error("stopDanmuLoop 没持锁")
	}
}

// TestDanmuTrackFitsNarrowStage 钉住「轨道比 span 还少时不许越界」。
//
// 纯图弹幕要高占两条轨道（span = ceil(56/30) = 2）。只剩一条轨道时（小窗口，
// 或者弹幕区被调小），分配的两轮循环都是 `i+span <= n`，n = 1 时一条都跑不到，
// best 停在 0，occupy(0) 往一个只有 1 个元素的切片里写 0..span-1——越界。
// 帧循环里没有 recover，窗口直接崩。
func TestDanmuTrackFitsNarrowStage(t *testing.T) {
	const font = danmuFontSize
	img := danmuLine{Emotes: []live.Emote{{URL: "u", Width: 1, Height: 1}}}
	if span := danmuLaneSpan(img, font); span < 2 {
		t.Fatalf("纯图弹幕 span = %d，这条用例要的是 >= 2", span)
	}
	now := time.Now()
	for tracks := 1; tracks <= 3; tracks++ {
		for span := 1; span <= 4; span++ {
			a := testDanmuApp(font, danmuDuration)
			a.danmuTracks = tracks
			a.danmuStageW = 1200
			got := a.takeDanmuTrack(now, 100, span) // 越界会在这里 panic
			if got < 0 || got >= tracks {
				t.Fatalf("tracks=%d span=%d：分到第 %d 轨，不在 0..%d 里", tracks, span, got, tracks-1)
			}
			if len(a.danmuLanes) != tracks {
				t.Fatalf("tracks=%d span=%d：轨道表长 %d", tracks, span, len(a.danmuLanes))
			}
		}
	}
}

// TestDanmuTrackKeepsQueuedLifespan 钉住「在飞的那批按入队时的时长算」。
//
// 用户把速度调快（时长 15s → 5s）不追溯已经在飞的那批，它们还得飞满 15 秒。
// 拿当前设置去算前一条的入场和离场，就会以为它早走了，把新弹幕排到同一条轨道
// 上压过去。
func TestDanmuTrackKeepsQueuedLifespan(t *testing.T) {
	const font = danmuFontSize
	const w float32 = 150
	a := testDanmuApp(font, 15*time.Second)
	a.danmuTracks = 3
	a.danmuStageW = 1200
	base := time.Now()

	// 15 秒那一档下占满前两条轨道。
	if got := a.takeDanmuTrack(base, w, 1); got != 0 {
		t.Fatalf("第一条排到第 %d 轨", got)
	}
	if got := a.takeDanmuTrack(base, w, 1); got != 1 {
		t.Fatalf("第二条排到第 %d 轨", got)
	}

	// 调快到 5 秒。1 秒时前两条连身子都没进完——它们的入场要
	// 150*15/(1200+150) ≈ 1.7 秒；按 5 秒算却只要 0.56 秒。所以第三条该排到空着的
	// 第 2 轨，而不是压回第 0 轨。
	a.setDanmuDur(5 * time.Second)
	if got := a.takeDanmuTrack(base.Add(time.Second), w, 1); got != 2 {
		t.Fatalf("下一条排到第 %d 轨：按调快后的 5 秒算，会以为前两条已经进完了", got)
	}
}

// TestDanmuWidthEstimateRuneClasses 钉住宽度估算的分类。
//
// 这份宽度只用来判入场和追尾：估窄了会放出会相撞的弹幕，所以 ☀ ✅ ✨ 这类在
// 字体里占一整颗字形的符号不能按半宽算；反过来 ZWJ 连起来的一家四口是一颗
// 字形，按码点逐个算会估成七颗，轨道就白白空着。
func TestDanmuWidthEstimateRuneClasses(t *testing.T) {
	const font = danmuFontSize
	em := font * 1.15 // 一个全角字的宽度，加上 15% 余量
	cases := []struct {
		name string
		text string
		want float32
	}{
		{"两个半角字母", "ab", font * 0.55 * 2 * 1.15},
		{"两个汉字", "弹幕", em * 2},
		{"杂项符号占整颗", "☀", em},
		{"装饰符号占整颗", "✨", em},
		{"ZWJ 家庭是一颗字形", "👨‍👩‍👧‍👦", em},
		{"肤色修饰不占宽", "👍🏽", em},
		{"一面旗是一个字宽", "🇨🇳", em},
	}
	for _, c := range cases {
		if got := danmuWidthEstimate(danmuLine{Text: c.text}, font); got-c.want > 0.01 || c.want-got > 0.01 {
			t.Errorf("%s：估出 %v，应为 %v", c.name, got, c.want)
		}
	}
}

// TestDanmuOffDropsFlight 钉住「关掉弹幕不留僵尸」。
//
// 关掉的那一刻时钟停了（danmuLayer 直接返回、推动器也停），画面上那批的位置
// 冻在切换时。重新打开时它们从半路接着飞，而 DanmuLog 已经往下滚了一大截，
// 飞屏和面板对不上。
func TestDanmuOffDropsFlight(t *testing.T) {
	a := testDanmuApp(danmuFontSize, danmuDuration)
	a.setDanmuOn(false)
	born := time.Now()
	a.Danmu = []danmuLine{{Text: "还在飞", Born: born, Dur: danmuDuration}}
	a.danmuLanes = []danmuLane{{at: born, w: 100, dur: danmuDuration}}

	tt := ui.NewTesterWith(a.danmuLayer, 800, 600,
		ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if len(a.Danmu) != 0 {
		t.Fatalf("弹幕关着，画面上还留着 %d 条：重新打开时它们会从半路复活", len(a.Danmu))
	}
	if len(a.danmuLanes) != 0 {
		t.Errorf("弹幕关着，轨道表还留着 %d 条旧的占用", len(a.danmuLanes))
	}

	// 开着的时候一条都不清：这条用例不能靠「无条件清空」通过。
	a.setDanmuOn(true)
	a.clock = time.Now
	a.Danmu = []danmuLine{{Text: "还在飞", Born: born, Dur: danmuDuration}}
	tt.Frame()
	if len(a.Danmu) != 1 {
		t.Errorf("弹幕开着，在飞的那条被清掉了")
	}
}

// TestDanmuFlyWeightMatchesMeasurement 钉住「量宽和画字同一个字重」。
//
// 缺陷是带表情的弹幕按默认字重量、按 700 画：量出来偏窄，弹幕走到左边缘时
// 尾巴还在画面里，整条先被丢掉。字重只能有一处来源，两处各写一份就会漂。
func TestDanmuFlyWeightMatchesMeasurement(t *testing.T) {
	body := funcBody(t, "danmu.go", "func (a *App) drawDanmu() {")
	if strings.Contains(body, "FontWeight(700)") || strings.Contains(body, "FontWeight(400)") {
		t.Error("drawDanmu 里又写死了字重：量宽和画字各写一份就会漂")
	}
	if !strings.Contains(body, "setWeight(danmuFlyWeight)") {
		t.Error("量宽前没把 spans 的字重钉成画上去的那个")
	}
	if !strings.Contains(body, "FontWeight(s.Weight(danmuFlyWeight))") {
		t.Error("画字没读 danmuFlyWeight")
	}
}
