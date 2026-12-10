// Package diag 定义诊断事件的语言：字段名、事件名、关联标识、错误保真与脱敏。
//
// 它不是日志库。日志库回答「怎么把一行写出去」，diag 回答「为了让下一个人
// 在五分钟内定位问题，这一行必须包含什么」。
//
// 三条硬约定，所有调用点共用：
//
//  1. 每个事件都有稳定的英文 event 名和固定的字段名。msg 是给人看的中文，
//     event 是给 alive-diag 和测试用的键；改文案不改 event。
//  2. 关联标识只有一套：run（进程）→ room（platform|roomID）→ session
//     （一轮起播/一路墙格）→ engine（一个播放引擎实例）。任何一层都不许
//     另造第二套 id。
//  3. 错误永远走 Err：class 之外保留可安全记录的 op/status/host/首行原文；
//     原文先过 Sanitize。只留一个词等于没记。
package diag

import (
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/rs/zerolog"
)

// Level 是 diag 自己的级别语言。
//
// 它是 zerolog.Level 的别名，但调用点只认这里的名字：日志库换了，改这一处，
// 几十个调用点不用跟着动。
type Level = zerolog.Level

const (
	LevelDebug = zerolog.DebugLevel
	LevelInfo  = zerolog.InfoLevel
	LevelWarn  = zerolog.WarnLevel
	LevelError = zerolog.ErrorLevel
)

// base 是进程级 logger，由 applog.Setup 注入。
//
// 放在 diag 而不是让调用点去拿 applog：live / playback 这些包只需要认识
// diag 这一种日志语言，不该为了写一行日志去依赖日志的落盘方式。
var base atomic.Pointer[zerolog.Logger]

// SetLogger 由 applog 在 Setup 时调用。传 nil 恢复成丢弃一切的空 logger。
func SetLogger(l *zerolog.Logger) {
	base.Store(l)
}

// bootstrap 是 applog 就绪之前的兜底：写 stderr，一行一个 JSON。
//
// 必须是真的写出去，不能是 Nop。有些日志发生在 main() 之前——ui 包的 init
// 里注册字体，失败时要留一条；那时日志文件还没打开，丢了就永远查不到「为什么
// 字体没生效」。用 sync.OnceValue 只建一次，且不碰任何全局状态。
var bootstrap = sync.OnceValue(func() *zerolog.Logger {
	l := zerolog.New(os.Stderr).With().Timestamp().Logger()
	return &l
})

// L 返回进程级 logger。applog 就绪前走 stderr 兜底，不会静默吞掉。
func L() *zerolog.Logger {
	if l := base.Load(); l != nil {
		return l
	}
	return bootstrap()
}

// 字段名。全部小写、下划线分隔；带单位的字段以单位结尾。
const (
	Event   = "event"
	Sub     = "sub"
	Time    = "time"
	Msg     = "msg"
	Run     = "run"
	Room    = "room"
	Session = "session"
	Engine  = "engine"
	Role    = "role"

	Stage    = "stage"
	Cause    = "cause"
	Attempt  = "attempt"
	Failures = "failures"
	Restarts = "restarts"

	RetryMS      = "retry_ms"
	RetryAt      = "retry_at"
	SinceFrameMS = "since_frame_ms"
	AgeMS        = "age_ms"
	OpenMS       = "open_ms"
	MS           = "ms"
	UptimeMS     = "uptime_ms"
	StalledMS    = "stalled_ms"
	RecoverMS    = "recover_ms"
	// LivedMS 是这一次连接活了多久。弹幕断开分诊的第一刀：连上几秒就断
	// 是鉴权或风控，挂了两小时才断是链路抖动，两者处置完全不同。
	LivedMS = "lived_ms"
	// Status 是 HTTP 状态码。和 err.status 分开：那条属于错误分组，这条属于
	// 一次往返本身——成功回 200 也要记。
	Status = "status"
	// DNS 三件套只在真的发生解析时才写（池里的连接没有这一段）。
	// 一次 15 秒才失败的往返，靠这三个值才分得清是名字查不出来还是对端不回。
	DNSMS    = "dns_ms"
	DNSAddrs = "dns_addrs"
	DNSErr   = "dns_err"

	Live        = "live"
	Quality     = "quality"
	Requested   = "requested"
	Applied     = "applied"
	Line        = "line"
	Transport   = "transport"
	GPU         = "gpu"
	GPUFrames   = "gpu_frames"
	Renders     = "renders"
	HWDec       = "hwdec"
	DeclaredW   = "declared_width"
	DeclaredH   = "declared_height"
	DecodedW    = "decoded_width"
	DecodedH    = "decoded_height"
	PositionMS  = "pos_ms"
	AudioMS     = "audio_ms"
	CacheMS     = "cache_ms"
	CachePct    = "cache_pct"
	AVSyncS     = "avsync_s"
	Buffering   = "buffering"
	AudioOK     = "audio_ok"
	Module      = "module"
	Text        = "text"
	Variants    = "variants"
	Lines       = "lines"
	NewFrames   = "new_frames"
	RenderCalls = "render_calls"
	URLHost     = "url_host"
	DisplayFPS  = "display_fps"
	VFPS        = "vfps"
	Dropped     = "dropped"
	Rooms       = "rooms"
	Path        = "path"
	File        = "file"
	SizeBytes   = "size_bytes"
	// LevelKey 是 "level" 这个字段名。它不能叫 Level：Level 是下面的级别类型，
	// 调用点写 diag.LevelInfo 比 diag.LogLevelInfo 顺手得多。
	LevelKey = "level"
	Reason   = "reason"
	Result   = "result"
	From     = "from"
	To       = "to"

	// 错误以 slog group 落盘，logfmt 里是 err.class / err.text 这种键。
	// 读侧和写侧共用这些常量，重命名不会让查询静默变空。
	ErrField         = "err"
	ErrClassField    = "class"
	ErrTypeField     = "type"
	ErrPlatformField = "platform"
	ErrOpField       = "op"
	ErrStatusField   = "status"
	ErrTextField     = "text"
	ErrHostField     = "host"
	ErrTimeoutField  = "timeout"
	ErrClassKey      = "err.class"
	ErrTextKey       = "err.text"
	ErrOpKey         = "err.op"
	ErrStatusKey     = "err.status"
	ErrHostKey       = "err.host"
	ErrPlatformKey   = "err.platform"
	ErrTypeKey       = "err.type"
)

// 事件名。第一个点号前是子系统，后面是状态机里的那条边沿。
//
// 命名规则：进入用动词原形（begin/open/fetch），离开用过去式或 fail/close；
// 同一个状态机必须成对出现，只有一半的事件视为缺陷。
const (
	EvRunStart   = "run.start"
	EvRunStop    = "run.stop"
	EvMemReclaim = "mem.reclaim"

	EvSessionBegin       = "session.begin"
	EvSessionCancel      = "session.cancel"
	EvSessionPath        = "session.path"
	EvSessionOpenFail    = "session.open_fail"
	EvSessionVideoStall  = "session.video_stall"
	EvSessionFetch       = "session.fetch"
	EvSessionFetchFail   = "session.fetch_fail"
	EvSessionOpen        = "session.open"
	EvSessionFirstFrame  = "session.first_frame"
	EvSessionFail        = "session.fail"
	EvSessionRecover     = "session.recover"
	EvSessionSwapStart   = "session.swap_start"
	EvSessionSwapDone    = "session.swap_done"
	EvSessionSwapFail    = "session.swap_fail"
	EvSessionSwapSkip    = "session.swap_skip"
	EvSessionBuffer      = "session.buffer"
	EvSessionAudioStop   = "session.audio_stall"
	EvSessionRetry       = "session.retry"
	EvSessionQualityPick = "session.quality_pick"
	EvSessionLinePick    = "session.line_pick"

	EvWallShow       = "wall.show"
	EvWallHide       = "wall.hide"
	EvWallOpen       = "wall.open"
	EvWallReady      = "wall.ready"
	EvWallFirstFrame = "wall.first_frame"
	EvWallFail       = "wall.fail"
	EvWallOffline    = "wall.offline"
	EvWallRestart    = "wall.restart"
	EvWallClose      = "wall.close"
	EvWallProbe      = "wall.probe"
	EvWallReload     = "wall.reload"

	EvEngineOpen           = "engine.open"
	EvEngineOpenFail       = "engine.open_fail"
	EvEngineClose          = "engine.close"
	EvEngineDestroy        = "engine.destroy"
	EvEngineDestroyTimeout = "engine.destroy_timeout"
	EvEngineGPUFallback    = "engine.gpu_fallback"

	EvFollowsRefresh     = "follows.refresh"
	EvFollowsRefreshDone = "follows.refresh_done"

	EvFocusChange   = "focus.change"
	EvPresentChange = "present.change"
	EvRouteChange   = "route.change"

	EvDanmakuConnect = "danmaku.connect"
	EvDanmakuFail    = "danmaku.fail"
	EvDanmakuRecover = "danmaku.recover"
	// EvDanmakuDrop 是一次连接断了，不是建连失败（那一条是 danmaku.fail）。
	// 断开前活了多久、这是第几次重连、下次多久再试，都挂在这条上。
	// 以前它只是各个平台主循环里的一句 debug 日志，而默认级别是 info——
	// 「弹幕偶发断开连不上」因此在日志里零痕迹。
	EvDanmakuDrop = "danmaku.drop"

	EvStateLoadFail = "state.load_fail"
	EvStateSaveFail = "state.save_fail"

	EvMpv        = "mpv"
	EvLogDropped = "log.dropped"
	EvLogRotate  = "log.rotate"
	EvLogStart   = "log.start"
	EvLogStop    = "log.stop"
	EvHang       = "hang"
	EvTraceStart = "trace.start"
	EvTraceStop  = "trace.stop"

	// EvNetRequest 是一次 HTTP 往返的耗时。
	//
	// 存在的理由是一次真实排障：日志里关注刷新精确等于「房间数 / 6 × (15s +
	// 20s)」= 4 分 40 秒，也就是每个请求都把自己的预算耗光，而日志里没有一条
	// 请求级记录——分不清是连不上、TLS 卡住，还是请求根本没发出去（被限流
	// 闸门拦着）。现在每一次往返都有一条：慢的进 info，快的留在 debug。
	EvNetRequest = "net.request"
	// EvNetGate 是在限流闸门前等待的时间。和 EvNetRequest 分开记：等待说明
	// 请求还没出门，跟网络抖动是两回事，处置也不同。
	EvNetGate = "net.gate"
)

// Artifact 是落在日志目录里的一份运行产物的命名规则。
//
// 命名只写在这里：applog 按它清理旧文件，support 按它决定打包哪些证据。两处
// 各写一份的后果不是重复，是「清了但没打包」或者「打包了但永不清理」——前者
// 让用户交上来的包里缺最需要的那一份，后者让日志目录随运行次数无限长。
type Artifact struct {
	// Kind 是类别：保留份数与打包分组都按它算。
	Kind string
	// Name 是整名匹配；Name 为空时按 Prefix + Suffix 分段匹配。
	Name   string
	Prefix string
	Suffix string
	// RunPrefixed 为真表示 Prefix 与 Suffix 之间那一段是「run 再加一段」，
	// 比如 hang-<run>-<stamp>.log、cpu-<run>-<stamp>.pprof。分组时得把已知的
	// run 从这一段里摘出来：不摘的话每个文件自成一组，永远配不上它的主日志。
	RunPrefixed bool
	// Obsolete 为真表示当前版本已经不再产生这类文件，只等清理——它们还躺在
	// 旧版本写过的目录里，不认出来就会被永久当成「不是我们的文件」。
	Obsolete bool
	// Rotated 为真表示这个类别会轮转出 `<run>.N` 备份：那属于同一次运行，
	// 不该在保留配额里另算一格。
	Rotated bool
	// Local 为真表示这个类别只在本机有用、不进支持包。
	Local bool
}

// Artifacts 是日志目录里可能出现的运行产物。
var Artifacts = []Artifact{
	{Kind: "run", Prefix: "alive-", Suffix: ".log", Rotated: true},
	// recent-<run>.log 是主日志尾巴 256 KiB 的复本。主日志本来就逐行直接写
	// 文件句柄，recent 每 2 秒才刷一次，比它更滞后——它救不了主日志救不了的
	// 东西，只让每次运行多落一份近全等的文件。落盘已取消，这批只等清理。
	{Kind: "recent", Prefix: "recent-", Suffix: ".log", Obsolete: true},
	// 崩溃栈现在追加进 alive-<run>.log（见 applog.sink.installCrash），这一份
	// 只剩旧版本留下的记录：有内容的是真崩过，按运行保留。
	{Kind: "crash", Prefix: "crash-", Suffix: ".log"},
	// 框架在 App 就绪前接住的那段崩溃写的是这一份（见 applog.InstallCrash）。
	{Kind: "crash", Name: "crash.log"},
	{Kind: "hang", Prefix: "hang-", Suffix: ".log", RunPrefixed: true},
	{Kind: "hang", Prefix: "hang-", Suffix: ".dmp", RunPrefixed: true},
	{Kind: "trace", Prefix: "trace-", Suffix: ".out"},
	{Kind: "profile", Prefix: "cpu-", Suffix: ".pprof", RunPrefixed: true},
	// 诊断包导在日志目录里（ui/exportDiagnostics），名字不带 run。它自己就是
	// 一份支持包，再装进支持包只是把同一个 zip 存两遍。
	{Kind: "bundle", Prefix: "bundle-", Suffix: ".zip", Local: true},
}

// ArtifactOf 报告这个名字属于哪一类产物、属于哪一次运行。认不出返回 nil。
//
// run 是 Prefix 与 Suffix 之间那一段；整名匹配的产物（crash.log）跨运行
// 存在，这个位置返回空串。产物带 RunPrefixed 时这一段不是 run 本身，
// 而是「run 再加一段」（<run>-<stamp>），要归队得先按已知的 run 摘出来。
func ArtifactOf(name string) (*Artifact, string) {
	for i := range Artifacts {
		a := &Artifacts[i]
		if a.Name != "" {
			if name == a.Name {
				return a, ""
			}
			continue
		}
		if len(name) <= len(a.Prefix)+len(a.Suffix) {
			continue
		}
		if strings.HasPrefix(name, a.Prefix) && strings.HasSuffix(name, a.Suffix) {
			run := name[len(a.Prefix) : len(name)-len(a.Suffix)]
			if a.Rotated {
				run = stripBackup(run)
			}
			return a, run
		}
	}
	return nil, ""
}

// stripBackup 剥掉轮转备份的 `.N` 后缀：alive-<run>.1.log 是 alive-<run> 那
// 一次运行轮出来的，分组时要和它算同一份。
func stripBackup(run string) string {
	i := strings.LastIndexByte(run, '.')
	if i <= 0 || i == len(run)-1 {
		return run
	}
	for _, c := range run[i+1:] {
		if c < '0' || c > '9' {
			return run
		}
	}
	return run[:i]
}

// Ref 是一行日志的关联坐标。空字段不写。
type Ref struct {
	Sub     string
	Room    string
	Session string
	Engine  string
}

// Logger 返回带关联字段的 logger。run 由 applog 统一注入，这里不重复；
// 重复就会有两个写者。
func (r Ref) Logger() *zerolog.Logger {
	l := L().With()
	if r.Sub != "" {
		l = l.Str(Sub, r.Sub)
	}
	if r.Room != "" {
		l = l.Str(Room, r.Room)
	}
	if r.Session != "" {
		l = l.Str(Session, r.Session)
	}
	if r.Engine != "" {
		l = l.Str(Engine, r.Engine)
	}
	lg := l.Logger()
	return &lg
}

// Level 是 diag 自己的级别语言，只是 zerolog.Level 的别名。
//
// 调用点写 diag.LevelWarn 而不是 zerolog.WarnLevel：日志库真换了，改这一处。

// ParseLevel 把字符串解析成级别。未知值返回 info 和 false。
func ParseLevel(s string) (Level, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return LevelDebug, true
	case "", "info":
		return LevelInfo, true
	case "warn", "warning":
		return LevelWarn, true
	case "error":
		return LevelError, true
	}
	return LevelInfo, false
}
