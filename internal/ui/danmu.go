package ui

import (
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/images"
	"alive/internal/live"
	"alive/internal/theme"
)

// 弹幕默认参数：
// 字号 20px、滚动穿过屏幕 10s、显示区域为画面上方 50%、不透明 1。
const (
	danmuFontSize float32 = 20
	danmuDuration         = 10 * time.Second
	danmuAreaFrac float32 = 0.5
	// danmuFlyMax 是画面上同时最多飞多少条；danmuLogMax 是右侧面板留多少历史。
	// 本来就是两个数：Overlay 只处理当帧，面板吃的是 messages
	//（MAX_MESSAGES = 300，渲染最后 200 条）。
	danmuFlyMax = 40
	danmuLogMax = 300
	danmuTick   = 33 * time.Millisecond
)

// danmuKind 是能上屏的两类弹幕。
//
// 进场提醒、礼物、系统公告都不在这里——那些不是用户想看的东西，
// 数据层就不会产出（见 live.DanmuKind）。
type danmuKind int

const (
	danmuChat danmuKind = iota
	// danmuSuperChat 是付费置顶留言：面板里单独占一块，且不上飞屏
	// （真实直播间的 SC 是钉在画面顶部的，跟着滚反而更怪）。
	danmuSuperChat
)

// danmuLine 是一条收到的弹幕。
//
// Track 在生成时定死，这样别的弹幕消失时它不会跳轨道；
// 面板只用 Text / Nick / Level / Kind，不关心 Track。
type danmuLine struct {
	// Seq 是收到顺序的序号，从 1 递增。它是这条弹幕的身份：列表拿它当行的
	// Key，日志被截断、前面的行被挤掉时，剩下每行的身份不会跟着位置漂。
	Seq   uint64
	Text  string
	Nick  string
	Level int
	// Medal 是粉丝牌；Name 为空表示没有。
	Medal live.Medal
	// Platform 决定正文里的 [表情名] 查哪张表情表。
	Platform live.Platform
	Kind     danmuKind
	// Emotes 是这条弹幕携带的表情图。Text 为空且 Emotes 非空时，
	// 整条弹幕就是一张图（B 站的纯表情弹幕）。
	Emotes []live.Emote
	// spans 是正文按表情切开后的 span（含内联对象），spansFor 是切它时的字号。
	// 入队时算一次，飞屏层每帧只读：那一层每秒重建三十次，字段不变却重切一遍
	// 就是白扔上万次分配。字号中途改过时飞屏层按当前字号现切。
	spans    danmuSpans
	spansFor float32
	// Color 是平台下发的原生字色（#RRGGBB），空串表示平台没给。
	// B 站、斗鱼、虎牙都会给：B 站和虎牙是 RGB 整数（白是 0xFFFFFF），
	// 斗鱼是 1–7 的调色板索引。抖音的聊天消息没有这个字段，永远是空。
	Color string
	// Price 是醒目留言的金额（元），0 表示普通弹幕。
	Price int
	// Background 是醒目留言的平台头部色（#RRGGBB），空串表示用强调色。
	Background string
	// BackgroundPrice 是金额胶囊的底色（#RRGGBB），空串表示用 Background。
	BackgroundPrice string
	// BackgroundBottom 是正文那条色块（#RRGGBB），空串表示用 Background。
	BackgroundBottom string
	Track            int
	Born             time.Time
	Dur              time.Duration
}

// imageOnly 报告这条弹幕是不是「整条就是一张图」。
func (d danmuLine) imageOnly() bool {
	return strings.TrimSpace(d.Text) == "" && len(d.Emotes) > 0
}

// emoteSize 按目标高度算出表情图的显示宽高，保持原比例。
//
// 平台给的宽高偶尔是 0（老表情），这种按 1:1 处理，不会除以零。
func emoteSize(e live.Emote, height float32) (float32, float32) {
	w, h := float32(e.Width), float32(e.Height)
	if w <= 0 || h <= 0 {
		w, h = 1, 1
	}
	return height * w / h, height
}

// danmuLaneH 是一条轨道的高度：字号 × 1.5。
//
// 原来这是个常量 30（按默认字号 20 算死）。字号可调，30 就只在默认值下成立；
// 更要紧的是它只够放一行字——纯图弹幕的高度是字号 × danmuStickerScale（2.8），
// 默认字号下 56px，压在 30px 的轨道里上下各溢出 13px，正好盖住上下相邻轨道
// 的文字弹幕。轨道高度跟着字号走、图片按高度占多条轨道（见 danmuLaneSpan），
// 两件事一起才不会叠。
func danmuLaneH(font float32) float32 {
	if font <= 0 {
		font = danmuFontSize
	}
	return font * 1.5
}

// danmuLaneSpan 是一条弹幕要占几条轨道。
//
// 文字弹幕一行高，永远 1 条；纯图弹幕比一行字高得多，向上取整占多条。
// 分配器按这个数把连续几条轨道一起占掉，相邻轨道就不会被压上。
func danmuLaneSpan(d danmuLine, font float32) int {
	h := danmuHeightEstimate(d, font)
	lane := danmuLaneH(font)
	if h <= lane {
		return 1
	}
	span := int(math.Ceil(float64(h / lane)))
	if span < 1 {
		return 1
	}
	return span
}

// danmuHeightEstimate 是一条弹幕滚动时占的视觉高度。
//
// 和 danmuWidthEstimate 一样，入队时没有排版上下文，只能按字号推：
// 文字一行按字号 × 1.5（和轨道高度同源），纯图按贴纸高度。
func danmuHeightEstimate(d danmuLine, font float32) float32 {
	if font <= 0 {
		font = danmuFontSize
	}
	if d.imageOnly() {
		_, h := emoteSize(d.Emotes[0], font*danmuStickerScale)
		return h
	}
	// 混排里的内联表情比正文小（按字号画），不会把这一行撑得比文字高。
	return font * 1.5
}

// danmuColor 是一条弹幕正文该用的颜色。
//
// 平台给了原生字色且「彩色弹幕」开着时用平台色（B 站大会员彩色弹幕、
// 斗鱼调色板、虎牙自定义色）；其余情况用 fallback。
//
// 平台的白（#ffffff / #FFFFFF）是「没选颜色」的默认值，不能直接铺上去：
// 飞屏还行，面板在浅色主题下会变成白字压白底。所以白一律换算成 fallback——
// 飞屏传设置里的字色，面板传主题正文色。
func danmuColor(d danmuLine, colorful bool, fallback s.Color) s.Color {
	if !colorful || d.Color == "" || strings.EqualFold(d.Color, "#ffffff") {
		return fallback
	}
	// s.Hex 遇到坏值会 panic，而 d.Color 是平台下发的原始字符串。现在四个
	// 平台都把它规整成 #RRGGBB，所以打不崩；但那是"上游替你校验"的运气，
	// 不是这一层的不变量。任何新平台/新字段一透传原始字符串就是必崩。
	// 同一个仓里 SC 背景色早就先过 validHexRGB 了（danmu_panel.go）。
	if !validHexRGB(d.Color) {
		return fallback
	}
	return theme.HexColor(d.Color)
}

// danmuStickerScale 是纯图弹幕（房间表情、收藏集表情贴纸）相对字号的倍率。
//
// 这类弹幕整条就是一张图，网页端画得比一行字高得多（约 3 倍字号），
// 和正文里混排的小表情不是一回事。按 1.3 倍画出来太小，远看像缩略图。
const danmuStickerScale float32 = 2.8

// danmuState 是推动器的并发标志：active 由主线程写，循环读；
// loop 保证同时只有一个 goroutine 在跑。
type danmuState struct {
	active  atomic.Bool
	running bool
	// startMu 保护 active/running 的迁移（ensureDanmuLoop / stopDanmuLoop / 循环退出）。
	startMu sync.Mutex
	// seq 是 danmuLine.Seq 的发号器，只在主线程里读写。
	seq uint64
}

// ensureDanmuLoop 保证弹幕推动器在跑。
//
// 只有播放页需要连续帧：33ms 一次让主线程按时间重算位置。它的生命周期绑在播放页
// 那个元素上（OnUnmount → stopDanmuLoop），离开页面或关窗时由框架收掉，不再靠
// 轮询路由自己发现。
//
// 弹幕关着时不需要这个 ticker：tickDanmu 只维护画面上正在飞的那批
// （见 tickDanmu），而右侧面板读的是 DanmuLog、由每帧的视图重建直接算出来，
// 新弹幕到达本身就会经 runOnMain 触发一次重建——面板不要推动器。
func (a *App) ensureDanmuLoop() {
	if a.Win == nil {
		return
	}
	// 状态迁移全在这把锁里做：active / running 只在持锁时改。
	//
	// 原来是「active=true 然后 CAS(loop false→true)」，循环体每拍只看 active、
	// 退出时把 loop 放回 false。stop→start 若发生在旧 goroutine「已读到
	// active=false、还没跑到 defer」的那三十几毫秒里，CAS 失败直接 return，
	// 随后旧循环退出并置 loop=false——**没有任何 goroutine 在跑而 active 为
	// true**。恢复全靠下一次构建再调一次；播放页停止重建（窗口被遮挡、暂停）
	// 时弹幕就冻住。
	a.danmu.startMu.Lock()
	defer a.danmu.startMu.Unlock()
	if !a.DanmuOn {
		a.danmu.active.Store(false)
		return
	}
	a.danmu.active.Store(true)
	if a.danmu.running {
		return // 已经有循环在跑，它会继续看到 active=true
	}
	a.danmu.running = true
	win := a.Win
	go func() {
		ticker := time.NewTicker(danmuTick)
		defer ticker.Stop()
		for range ticker.C {
			if a.danmu.active.Load() {
				win.Update(func() { a.tickDanmu() })
				continue
			}
			// 要退出：必须在锁里再确认一次 active。否则 start 可能刚刚在锁外
			// 把它设回 true，而这一拍已经决定退出——又是一个没人跑的推动器。
			a.danmu.startMu.Lock()
			if a.danmu.active.Load() {
				a.danmu.startMu.Unlock()
				continue
			}
			a.danmu.running = false
			a.danmu.startMu.Unlock()
			return
		}
	}()
}

// stopDanmuLoop 停下推动器：把 active 放下，正在跑的循环下一拍退出。
// 由播放页元素的 OnUnmount 调用——谁起的活谁收。
func (a *App) stopDanmuLoop() {
	a.danmu.startMu.Lock()
	a.danmu.active.Store(false)
	a.danmu.startMu.Unlock()
}

// danmuTime 是弹幕当前用的时间，第一次用到时用注入的时钟落一个初值。
func (a *App) danmuTime() time.Time {
	if a.danmuNow.IsZero() {
		a.danmuNow = a.clock()
	}
	return a.danmuNow
}

// danmuAdvance 决定这一拍弹幕时钟该走多少。
//
// 判据只有一条：用户是不是在看着。在播就按墙钟 dt 走，按了暂停就停。画面有没有
// 真的前进**不参与**判断——直播缓冲、主播推流一抖时视频帧会停住，但弹幕是另一条
// 实时流（WebSocket），聊天该照常从静止的画面上滚过去。以前这里还看 time-pos
// 有没有动、停超过一个宽限就冻住，结果画面一缓冲弹幕就跟着一起冻，观众那边就是
// 「画面卡了弹幕也卡了」；而弹幕本来跟视频帧没有任何关系。
//
// 步长取墙钟而不是位置增量：time-pos 只按视频帧率更新（实测 30fps 流上约 30 次/秒、
// 间隔 20–40ms 不等），拿它做步长会一帧走一帧停。暂停时整拍丢掉、不补时长，恢复
// 后弹幕从停下的地方接着走，不会瞬移。
func danmuAdvance(dt time.Duration, playing bool) time.Duration {
	if dt <= 0 || !playing {
		return 0
	}
	return dt
}

// advanceDanmuClock 把弹幕时钟往前推。
//
// 在播按墙钟推进、暂停就停；不读播放位置（理由见 danmuAdvance）。
func (a *App) advanceDanmuClock() {
	now := a.clock()
	if a.danmuLast.IsZero() {
		a.danmuLast = now
		return
	}
	dt := now.Sub(a.danmuLast)
	a.danmuLast = now
	a.danmuNow = a.danmuNow.Add(danmuAdvance(dt, a.focusPlaying()))
}

// danmuLane 是一条轨道上最后一条弹幕的参数。
//
// 轨道分配要判断的是「后一条会不会追上前一条」，所以必须记住前一条的出生
// 时刻和宽度：宽度决定速度（v = (屏宽+宽度)/时长），也决定入场要走多久。
//
// dur 记的是它**入队时**的滚动时长。改速度设置不追溯已经在飞的那批，所以
// 判它什么时候离场、入场走完没有，只能按它自己的时长算，不能拿当前设置。
type danmuLane struct {
	at  time.Time
	w   float32
	dur time.Duration
}

// takeDanmuTrack 给一条新弹幕分轨道，返回它占的第一条轨道的下标。
//
// 从上往下找**第一条放得下的轨道**，不是先找空轨：空轨当然放得下，已经飞了
// 一段、能安全接力的同轨也放得下。跳过能用的轨道硬往下排，屏幕上就会排成
// 一条固定斜线。
//
// 「放得下」有两条判据，缺一不可：
//  1. 入场不重叠：前一条的尾巴已经完全进入画面；
//  2. 不追尾：后一条不会在前一条离场前追上它。
//
// 第 2 条只在后一条更快（更宽）时才会失败。照着速度模型 v = (S+w)/D 化简后
// 就是 w2*(D-dt) <= S*dt，不用逐步模拟；D 是**前一条**入队时的时长（见
// danmuLane.dur），不是当前设置。
//
// span 是这条弹幕要占几条轨道（纯图弹幕比一行字高，见 danmuLaneSpan）。
// 占多条时必须整段都放得下才用，否则图片会压到相邻轨道上——那正是
// 「图片弹幕和文字弹幕重叠」这个缺陷。轨道数不够 span 时按轨道数占满。
//
// 所有轨道都放不下时才叠，挑最早能空出来的那条：宁叠不丢。
func (a *App) takeDanmuTrack(now time.Time, w2 float32, span int) int {
	n := a.danmuTracks
	if n < 1 {
		n = 14
	}
	if len(a.danmuLanes) < n {
		a.danmuLanes = append(a.danmuLanes, make([]danmuLane, n-len(a.danmuLanes))...)
	}
	if span < 1 {
		span = 1
	}
	if span > n {
		// 轨道比这条弹幕要的还少（窗口小，或者弹幕区调小了）：整片占上。
		// 不钳住的话下面两轮分配一条都跑不到——`i+span <= n` 从头就是假，
		// best 停在 0，occupy 会往一个只有 n 个元素的切片里写到 span-1。
		// 那是越界，帧循环里没有 recover，窗口跟着一起死。
		span = n
	}
	S := float64(a.danmuStageW)
	if S <= 0 {
		S = 1200
	}
	D := a.DanmuDur.Seconds()
	if D <= 0 {
		D = 10
	}
	dur := time.Duration(D * float64(time.Second))

	// fits 报告第 i 条轨道此刻能不能接一条宽 w2 的弹幕。
	fits := func(i int) bool {
		l := a.danmuLanes[i]
		if l.at.IsZero() || !now.Before(l.at.Add(l.dur)) { // 空轨或上一条已完全离开
			return true
		}
		// 前一条走的是它入队时的时长：调快之后，用当前（更短的）时长去算
		// 会以为它早走了，新弹幕排上去就压在它身上——它还要飞满自己那一段。
		d1 := l.dur.Seconds()
		dt := now.Sub(l.at).Seconds()
		if dt <= 0 {
			return false
		}
		v1 := (S + float64(l.w)) / d1
		if dt < float64(l.w)/v1 { // 前一条还没完全进入
			return false
		}
		return float64(w2)*(d1-dt) <= S*dt // 不会追尾
	}
	// spanFits 要求连续 span 条轨道都放得下。占一条的弹幕走同一条路径，
	// 只是 span=1，不另写一份。
	spanFits := func(i int) bool {
		if i+span > n {
			return false
		}
		for k := i; k < i+span; k++ {
			if !fits(k) {
				return false
			}
		}
		return true
	}
	// occupy 把 i..i+span-1 占掉：跨轨道弹幕占的那几条一起记上，后来者
	// 按同一条追尾判据判断能不能接力——贴纸比一行字高，它跨占的那几条
	// 在图上是一整块，x 错不开。
	occupy := func(i int) {
		for k := i; k < i+span; k++ {
			a.danmuLanes[k] = danmuLane{at: now, w: w2, dur: dur}
		}
	}

	for i := 0; i+span <= n; i++ {
		if spanFits(i) {
			occupy(i)
			return i
		}
	}

	// 所有轨道都排不下：叠在最早能接力的那条上。多占的那几条一起占掉，
	// 不然下一次分配会以为它们是空的、又把东西排进去。
	best := 0
	for i := 1; i+span <= n; i++ {
		if a.danmuLanes[i].at.Before(a.danmuLanes[best].at) {
			best = i
		}
	}
	occupy(best)
	return best
}

// danmuRuneEm 是一个字符占多少个字号宽。
//
// 判的是「这个字在这台机器上画多宽」，不是 unicode 的东亚宽度属性：U+2600
// 起的杂项符号 / 装饰符号（☀ ✅ ✨）在常见字体里都是整颗字形，按半宽估就
// 短了一截；反过来，连接符、变体选择符、肤色修饰都不占位置，按整宽估会把
// 一家四口的表情估成七颗，轨道就无谓地空着。
//
// 表只覆盖这个应用真的会画到的范围，不是一份 unicode 数据库。
func danmuRuneEm(r rune) float32 {
	switch {
	// 零宽：拼字用的连接符、变体选择符、键帽，都长在前一颗字形上。
	case r == 0x200D, r == 0xFE0E, r == 0xFE0F, r == 0x20E3,
		// 肤色修饰（👍🏽 里的那半个）。
		r >= 0x1F3FB && r <= 0x1F3FF:
		return 0
	// 一面旗是两颗区域指示符拼出来的（🇨🇳），各算半格。
	case r >= 0x1F1E6 && r <= 0x1F1FF:
		return 0.5
	// ①–⑳、几何图形、杂项符号、装饰符号、箭头符号：字体里都是整颗字形。
	case r >= 0x2460 && r <= 0x27BF,
		r >= 0x2B00 && r <= 0x2BFF:
		return 1
	// 中日韩、假名、谚文、全角标点与全角 ASCII，以及它们的表情区。
	case r >= 0x2E80:
		return 1
	}
	return 0.55
}

// danmuWidthEstimate 在入队时估一条弹幕的滚动宽度。
//
// 分配器需要它来判断入场时间与追尾；入队时没有排版上下文，只能按字符宽度
// 推。中文/全角按一个字号，ASCII 按 0.55（表情的零宽部分和连字见
// danmuRuneEm），再留 15% 余量——估窄了会放出会追尾的弹幕，估宽了只是轨道
// 用得稀一点。
func danmuWidthEstimate(d danmuLine, font float32) float32 {
	if d.imageOnly() {
		w, _ := emoteSize(d.Emotes[0], font*danmuStickerScale)
		return w
	}
	var w float32
	// ZWJ 把几个表情拼成一颗字形（👨‍👩‍👧‍👦），连接符后面的那半个不再加宽。
	joined := false
	for _, r := range d.Text {
		if r == 0x200D {
			joined = true
			continue
		}
		if joined {
			joined = false
			continue
		}
		w += font * danmuRuneEm(r)
	}
	for _, e := range d.Emotes {
		ew, _ := emoteSize(e, font)
		w += ew
	}
	return w * 1.15
}

// tickDanmu 在主线程推进弹幕：清掉过期的，按间隔补新的。
func (a *App) tickDanmu() {
	a.advanceDanmuClock()
	now := a.danmuTime()
	// 新分配，不原地压缩：danmuLayer 在构建路径里直接 range a.Danmu，
	// 两者虽然都在主线程，但一次顺序调整就会变成"边遍历边左移"。
	live := make([]danmuLine, 0, len(a.Danmu))
	for _, d := range a.Danmu {
		if now.Sub(d.Born) < d.Dur {
			live = append(live, d)
		}
	}
	a.Danmu = live
}

// danmuFlyWeight 是飞屏层正文的字重：压在画面上，比默认的 400 粗一档才立得住。
//
// 量宽和画字都读它。两处各写各的（量 400、画 700）时宽度会差一截，尾巴在
// 左边缘被切掉。
const danmuFlyWeight = 700

// danmuLayer 是画面上的弹幕层：每条从右边缘匀速穿到左边缘外。
//
// 轨道与位移都在这里算：
// 区域为画面上方 50%（DanmuArea），通道高 字号×1.5（danmuLaneH）；
// 滚动时长 DanmuDur，默认 10s 穿过整屏。
// danmuLayer 把飞屏层挂到画面上：关着就整层不建，开着就跟着帧号重建。
//
// 位置每帧都在变，所以这一层必须是「每帧重建」的：帧循环（tickDanmuLayer）
// 推进弹幕时钟并把帧号加一，DynamicOn 看到新帧号就重画一遍。关掉时不建、
// 也不加帧号，一帧都不花。
func (a *App) danmuLayer() {
	if !a.DanmuOn {
		// 关掉的这一段时钟不走（推动器也停了），留着这批弹幕等于把位置冻在
		// 切换那一刻；重新打开时它们从半路复活，和面板里已经往下滚了一大截
		// 的 DanmuLog 对不上。轨道表同样作废：它记的是弹幕时钟里的时刻。
		a.dropDanmuFlight()
		return
	}
	ui.DynamicOn(func() int { return a.pl().danmuSeq.Get() }, func(int) { a.drawDanmu() })
}

// dropDanmuFlight 把飞屏上这一批丢掉，并让绘制层重画一次（画成空的）。
func (a *App) dropDanmuFlight() {
	if a.Danmu == nil && a.danmuLanes == nil {
		return
	}
	a.Danmu = nil
	a.danmuLanes = nil
	if a.pstate.danmuSeq != nil {
		a.pstate.danmuSeq.Update(func(v int) int { return v + 1 })
	}
}

// tickDanmuLayer 是飞屏层的推动器，由播放页的帧循环每帧调一次。
//
// 33ms 的 ticker 只负责补充与清理；如果时钟也只在 tick 里推进，弹幕就是
// 30Hz，配 60fps 的画面看起来像掉帧。所以时钟在帧循环里走。
func (a *App) tickDanmuLayer() {
	if !a.DanmuOn {
		// 弹幕是中途关掉的：飞屏这一批和轨道表一起作废，别把位置冻住。
		a.dropDanmuFlight()
		return
	}
	a.advanceDanmuClock()
	a.pl().danmuSeq.Update(func(v int) int { return v + 1 })
}

// drawDanmu 画这一帧的飞屏弹幕。位置全由弹幕时钟算，所以每帧都要重来。
func (a *App) drawDanmu() {
	// 尺寸读 Peek：这是每帧重建的绘制路径，订阅它没有意义（而且会让
	// DynamicOn 把「窗口大小」当成重建条件）。
	sz := ui.Current().Size().Peek()
	w, h := sz.Width, sz.Height
	// 画面矩形 = 窗口 − 顶栏（全屏时没有顶栏）− 左右 padding（全屏时没有）
	// − 右侧弹幕面板。面板在系统全屏下不画（见 PlayerPage），宽度也就不能扣。
	stageW, stageH := w, h
	if !a.playerFullscreen() {
		stageW -= 2 * a.bodyPadX()
		stageH -= theme.NavbarHeight
	}
	if a.DanmuPanelOn && !a.sysFullscreen() {
		stageW -= a.panelWidth()
	}
	if stageW <= 0 || stageH <= 0 {
		return
	}
	tracks := int(stageH * a.DanmuArea / danmuLaneH(a.DanmuFont))
	if tracks < 1 {
		tracks = 1
	}
	// 记下这一帧的真实轨道数和 stage 宽度：新弹幕入队时按它们分配轨道。
	// 视图每帧重建，这两个值只是给入队路径用的观测缓存。
	a.danmuTracks = tracks
	a.danmuStageW = stageW

	// 没有在飞的弹幕也要先把轨道数记下来：第一条弹幕入队时就按真实窗口
	// 分配，不然会先按默认的 14 条排一轮，小窗口里立刻重叠。
	if len(a.Danmu) == 0 {
		return
	}

	now := a.danmuTime()
	// 用四边绝对定位铺满 stage：Fill() 在 Box 里不会撑开高度，
	// 那样弹幕会以塌缩后的容器中心定位，整层掉到画面中部。
	layer := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Overflow(s.Clip))
	layer.Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, d := range a.Danmu {
			p := danmuProgress(now, d.Born, d.Dur)
			if p < 0 {
				continue
			}
			if p > 1 {
				p = 1
			}
			// 纯图弹幕按图宽算滚动距离，文字弹幕按文字宽：
			// 两者都要「从右边缘完全进来到完全出去」。
			var tw, imgW, imgH float32
			var rs danmuSpans
			if d.imageOnly() {
				imgW, imgH = emoteSize(d.Emotes[0], a.DanmuFont*danmuStickerScale)
				tw = imgW
			} else {
				// 切好的 span 在入队时算过一次（见 applyDanmu）。这一层每秒重建
				// 三十次，原来每条弹幕每帧重建一遍 span、只为读一个 hasEmote，
				// 是播放页上最贵的一笔分配。
				rs = d.spans
				if d.spansFor != a.DanmuFont {
					// 中途改过字号：这几十条按当前字号现切，下次入队就对齐了。
					rs = buildDanmuSpans(d.Platform, d.Text, d.Emotes, a.DanmuFont)
				}
				// spans 是入队时切的，字重还是零值（绘制时跟着元素走）。量宽
				// 读的却是 span 自己的字重，不钉成画上去的那个，量出来就偏窄，
				// 弹幕走到左边缘时尾巴还在画面里、整条先被丢掉。
				rs.setWeight(danmuFlyWeight)
				if rs.hasEmote {
					tw = ui.ShapeRichText(rs.spans, s.Of(s.FontSize(a.DanmuFont)), 0).Width
				} else {
					tw = textWidth(d.Text, a.DanmuFont, danmuFlyWeight)
				}
			}
			// 正文颜色：开着「彩色弹幕」且平台给了非白色时用平台色，
			// 否则用设置里的字色。
			fg := danmuColor(d, a.DanmuColorful, a.DanmuColor)
			x := stageW - p*(stageW+tw)
			// Track 在入队时按**当时**的轨道数定死。窗口变小之后轨道数变少，
			// 原来那颗 Track 可能已经超出可见范围。
			//
			// 这里钳到最后一轨，**不能取模**：取模会把两条不同轨道的弹幕映射到
			// 同一条上（Track=7 和 Track=2 在 5 轨时都落在 2），屏幕上短暂重叠，
			// 而且正好破坏了「Track 定死之后不会跳轨道」这件事本身。钳位则是
			// 「宁叠不丢」那条既定取舍：多出来的挤在最后一轨，看得见、不乱跳。
			track := d.Track
			if track >= tracks {
				track = tracks - 1
			}
			if track < 0 {
				track = 0
			}
			y := float32(track)*danmuLaneH(a.DanmuFont) + 16

			if d.imageOnly() {
				if src := images.Image(d.Emotes[0].URL, imgW); src != nil {
					// TODO(mygo 1.0): .Size(imgW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Opacity(a.DanmuOpacity) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Image(images.At(src)).Style(s.Width(imgW), s.Height(imgH), s.Opacity(a.DanmuOpacity), s.Position(s.Absolute), s.Left(x), s.Top(y))
				}
				continue
			}

			if rs.hasEmote {
				// 表情和文字在同一行里混排：走 RichText，表情画在内联对象上。
				// 描边和纯文本时一样保留，飘在画面上要压得住背景。
				// TODO(mygo 1.0): .TextStroke(a.DanmuStroke) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.TextStroke(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Opacity(a.DanmuOpacity) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				rs.richText(a.DanmuFont, fg).Style(s.FontWeight(s.Weight(danmuFlyWeight)), ui.TextStroke(1, a.DanmuStroke), s.SingleLine(true), s.Opacity(a.DanmuOpacity), s.Position(s.Absolute), s.Left(x), s.Top(y))
				continue
			}

			// TODO(mygo 1.0): .FontSize(a.DanmuFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextStroke(a.DanmuStroke) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.TextStroke(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(a.DanmuOpacity) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(d.Text).Style(s.FontSize(a.DanmuFont), s.FontWeight(s.Weight(danmuFlyWeight)), s.TextColor(fg), ui.TextStroke(1, a.DanmuStroke), s.SingleLine(true), s.Opacity(a.DanmuOpacity), s.Position(s.Absolute), s.Left(x), s.Top(y))
		}
	})
}

// danmuProgress 是这条弹幕走到哪了：0 刚进场，1 完全离场。
//
// Dur <= 0 时返回 1（当作已经走完），**不能直接相除**：0/0 是 NaN，而
// `p < 0` 和 `p > 1` 对 NaN 都为假，NaN 会一路塞进 Absolute().Left(x)，
// 元素位置成了 NaN。Dur 取 a.DanmuDur（只在 >0 时恢复，默认 10s），
// 但导入/手改的文件能把它写成 0。
func danmuProgress(now, born time.Time, dur time.Duration) float32 {
	if dur <= 0 {
		return 1
	}
	return float32(now.Sub(born)) / float32(dur)
}
