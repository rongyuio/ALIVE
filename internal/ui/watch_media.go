package ui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/rs/zerolog"

	"alive/internal/diag"
	"alive/internal/live"
	"alive/internal/playback"
	"alive/internal/watch"
)

// 直播间的会话层。
//
// 墙上每一格都是一间「无弹幕的单直播间缩小版」：全档取流、真实 AO、默认静音、
// 按格子物理像素呈现。只有焦点那一间出声；其余只静音，不重开。
//
// 会话只有一个家：a.watch.sessions，一间房一个 roomSession。播放页、墙格、
// 后台收听画的是同一个对象，谁在前台只是查表拿到它——没有任何搬移。焦点是
// 一个指针（App.focus），墙上的 active、后台收听、呈现尺寸都从它推导。
//
// 音量和播放态也住在这里。a.Volume / a.Playing 时代「音量既是全局又是每格」、
// 「播放态既是 App 又是播放器」的两份真相互相追，是切台后声音不对、暂停态
// 串台的来源。现在：焦点音量就是焦点会话的音量，App 上只留新房间的默认值。
//
// roomSession 是一个直播间的全部运行态：引擎、流、看门狗、音量、首帧预算。
//
// 墙格和播放页画的是**同一个对象**。以前这两边各有一份状态（roomSession 和
// playerMedia），靠 watchAdoptActive / watchReleaseActive 搬移引擎；每搬一次
// 都要重算呈现尺寸、重对焦点、重对音量，而「进播放页变成另一个直播间」、
// 「回到墙闪封面」、「清 WatchActive 变黑」这些 BUG 全是搬移的副作用。
//
// 现在没有搬移：一间房一个 roomSession，谁画它只是查表拿到它。
//
// 呈现尺寸不在这里——那是视图属性，由 presentSizeFor 求。
type roomSession struct {
	key  string
	room Streamer
	prov live.Provider

	// player 是这一路的播放器；nil 表示还没有引擎（取流中 / 失败 / 未开播）。
	player *ui.VideoPlayer
	track  videoTrack

	stream live.Stream
	up     live.Variant

	ctx    context.Context
	cancel context.CancelFunc
	seq    int

	loading  bool
	err      string
	offline  bool
	checking bool
	// probing 表示正在静默探测这一格开没开播：只查 RoomInfo，不动画面、
	// 不动 loading/err。墙上不能因为一次探测就闪出加载态或刷新提示。
	probing bool

	// log 是这一格的诊断 logger：room 固定，session 随每次重开（watch#N）变化。
	// restarts 单调递增，只在用户手动 reload 时清零——它是「这一格到底重开了
	// 几次」的唯一可信计数，failures 会被首帧清零，不能拿来数循环。
	log          *zerolog.Logger
	restarts     int
	firstFrameAt time.Time
	createdAt    time.Time
	probeResult  string
	// 非焦点墙格的 mpv 错误转发游标。焦点那一路走 playerMedia 的完整转发。
	mpvFor   *ui.VideoPlayer
	mpvSeq   uint64
	mpvCount int

	// openedAt 是这一路当前阶段的起点：取流阶段是开始取流，引擎开出之后
	// 重置为引擎打开的时刻——首帧预算从后者算，取流慢不该吃掉出图的预算。
	openedAt time.Time
	retryAt  time.Time
	failures int
	// refreshAt 是热切换失败后的重试时刻，零值表示没有在等的重试。
	//
	// 它**不是**地址寿命的到期时刻：不按 Expires 提前换。平台给的 Expires 是给
	// 「下次建连」用的，不是给「这条连接还能活多久」用的——HTTP-FLV 是长连接，
	// query 里的时间戳只在建连时校验一次，连上之后 CDN 不管。
	//
	// 一手证据是应用层实测，不是引擎探针：虎牙寿命 4m59s，在应用里跨过两次 token
	// 过期没有断，也没有任何 swap；斗鱼 5m00s，连播 15 分钟零 swap；抖音 7 天；B 站
	// 没有 Expires。按 Expires 提前一分钟换的代价很实在：新流从直播源当前点起播、
	// 和旧流的时间点对不上，画面跳一下（虎牙准点 4 分 59 秒一轮），换来的是零收益。
	//
	// 别再开引擎读 Position 判这件事：Silent（ao=null）加从不消费帧，mpv 解码走到
	// 尽头停在原地，position 卡住看着像断线。真断了有兜底：playerEnded →
	// confirmEnded → scheduleSwap。
	refreshAt  time.Time
	firstFrame bool
	lastPos    time.Duration
	stillSince time.Time
	// stalled 表示画面停住了但还没到判死阈值：这一格在缓冲。
	stalled bool
	// reconnecting 表示这一格正在重连（首帧超时 / 用户点了重新
	// 加载）。和 err 分开：err 是给用户看的失败文案，reconnecting 是"还
	// 在努力"这个状态本身。内部原因只进日志。
	reconnecting bool

	// present 是这一路该呈现多大。视图属性，由 applyPresent 从
	// presentSizeForSession 求出来再推给引擎；值没变就不推。
	present presentSize

	// volume 是这一间自己的音量（0–1），playing 是这一间的播放意图。
	//
	// 它们住在这里，不住在 App 上：以前 a.Volume / a.Playing 只表示焦点
	// 那一路，墙上每格又在 wall.volumes / player.Playing() 各记一份，
	// 两份真相互相追——切台后声音不对、暂停态串台都是这么来的。
	// 会话不在时，墙上的音量由 wall.volumes 冷存（见 roomVolume）。
	volume  float32
	playing bool
}

// dead 报告这一间是不是一条死路：没有引擎、没在取流，而且已经落了终态
// （未开播 / 取流失败）。
//
// 这是「还有没有 Live Activity」的唯一判据，岛和墙上的绿点都从它推出来。
// 判据只看状态本身，不看 stream 这类可选字段——很多路径根本不填 stream，
// 拿它的有无当条件，结果是「没有引擎、没在取流、也没在加载」的焦点留在
// 岛上，岛显示一条不存在的路。
func (s *roomSession) dead() bool {
	if s == nil {
		return true
	}
	if s.player != nil {
		return false
	}
	// offline 是「平台已确认没开播」的稳定事实，优先于本轮 loading：
	// 重试离线房间时 loading 会被置起，但岛和墙格都不该在这段时间装扮成
	// 开播形态。等真的接上引擎，acceptWallEngine / startStream 再清掉它。
	return s.offline || (!s.loading && s.err != "")
}

type wallMedia struct {
	sessions map[string]*roomSession
	// rects 是上一帧墙上的布局，presentSizeForSession 用它给格子设呈现尺寸。
	rects map[string]watch.Rect
	// volumes 是会话不在时每格的音量冷存（0–1），按 platform|roomID 记。
	// 建会话时移交给 roomSession.volume，关会话时（还在墙上的）写回来；
	// 同一时刻只有一个家。
	volumes map[string]float32
	// resume 是关掉引擎时留下的签名地址与档位表，按 platform|roomID 记。
	// 直播重连里最贵的一段不是网络，是重新问平台要地址；地址还在有效期
	// 内就直接 loadfile。只留元数据，不留引擎、不留连接。
	resume map[string]wallResume

	// lastProbe 是上一次离线探测的时刻。一排离线格同时到点时错开，别让
	// 一次 tick 把整个平台问一遍。
	lastProbe time.Time
	// hiddenSince 是墙变成不可见的时刻；零值表示墙可见。只用来判断
	// 「刚回到墙上」：清掉离线格的退避、补一条隐藏/显示的日志。
	// 它不驱动任何回收——停不停由导航决定（见 watchPark）。
	hiddenSince time.Time
	// parked 表示墙上的预览已经停掉：用户真的离开了观测墙（去首页、别的
	// 分区），不是「点进某一间看」——从墙上点进播放页，背后还是这面墙，
	// 其余格子继续播。停掉的会话关引擎、留签名地址，回墙时 watchShow 重建。
	parked bool
	// pausedBehind 是墙躲到播放页背后时被暂停的格子（watchHide），回墙时
	// watchShow 恢复它们。
	pausedBehind map[string]bool
}

// wallResume 是一格关掉引擎之后留下的"重启凭据"。
//
// 只有地址和档位表，没有引擎、没有连接、没有解码器。几 KB 的元数据，
// 换来的是回来时省掉一次平台往返（要签名地址 → 拿档位表）。
type wallResume struct {
	stream live.Stream
	up     live.Variant
	until  time.Time
}

// watchResumeGuess 是平台没声明地址寿命时，保留凭据的保守窗口。
//
// 猜短了只是多一次完整取流，猜长了会先失败一次再退回完整取流——两条路都
// 不会让用户看到错误，所以这里不需要精确。
const watchResumeGuess = 45 * time.Second

func (m *wallMedia) init() {
	if m.sessions == nil {
		m.sessions = make(map[string]*roomSession)
	}
	if m.rects == nil {
		m.rects = make(map[string]watch.Rect)
	}
	if m.volumes == nil {
		m.volumes = make(map[string]float32)
	}
	if m.resume == nil {
		m.resume = make(map[string]wallResume)
	}
}

// dropEngine 是这一间引擎的唯一关闭入口：关掉并从会话上摘下来。
//
// 只关会话自己持有的那一枚。后台还没交付的引擎由创建它的人关
// （adoptPlayback 拒收、runHotSwap 的失败回调），它们从来没挂到会话上。
func (s *roomSession) dropEngine() {
	if s == nil || s.player == nil {
		return
	}
	s.player.Close()
	s.player = nil
	s.track = nil
}

// attachPlayer 把新引擎的播放器挂到会话上，并把记录音量对齐到引擎的起点。
//
// 所有引擎都按 playback.Options.StartSilent 起播：mpv 的真实音量是 0。
// 但 ui.NewEngineVideoPlayer 把播放器记录的音量初始化成 1。音量写者
// applySessionVolume 用记录值判断「要不要推」——用户把音量拉到 100% 时，
// 目标 1 和记录 1 相等，第一次推送被跳过，引擎永远停在 0。分区卡片进
// 播放页没有声音就是这么来的（813702e）。
//
// 所以挂上播放器的第一件事是把记录值归零；真正的音量由写者随后推。
// 这也是测试夹具 fakeSession 一直在守的初值（「音量必须从 0 起」）。
func (s *roomSession) attachPlayer(p *ui.VideoPlayer) {
	if s == nil || p == nil {
		return
	}
	s.player = p
	p.SetVolume(0)
}

// watchVolume 读这一间自己的音量。
//
// 会话存在时以会话为准；会话还没建（重启后还没上墙）时读冷存；都没有就
// 继承新房间的默认音量。冷存只在"会话不在"时存在，建会话时移交过去，
// 关会话时（还在墙上的）写回来——同一时刻只有一个家。
func (a *App) watchVolume(key string) float32 {
	if s := a.watch.sessions[key]; s != nil {
		return s.volume
	}
	a.watch.init()
	if v, ok := a.watch.volumes[key]; ok {
		return v
	}
	return a.getDefaultVolume()
}

// setVolume 改焦点这一间的音量。
func (a *App) setVolume(v float32) {
	v = min(1, max(0, v))
	if a.focus == nil {
		a.setDefaultVolume(v)
		a.markDirty()
		return
	}
	a.focus.volume = v
	// 调焦点音量同时成为新房间的默认音量：和以前 a.Volume 的行为一致。
	a.setDefaultVolume(v)
	a.applyFocusAudio()
	a.markDirty()
}

// setTileVolume 改**某一间自己**记住的音量，不碰焦点。
//
// 墙上每一格都记着自己的音量，但只有焦点那一路在出声。非焦点格的滑条
// 以前会先 watchActivate 再改值，于是"调一个预览格的音量"实际把整个声音
// 焦点切走了——控件做了它看起来不该做的事。
func (a *App) setTileVolume(room Streamer, v float32) {
	key := watchKey(room)
	v = min(1, max(0, v))
	if s := a.watch.sessions[key]; s != nil {
		s.volume = v
	} else {
		a.watch.init()
		a.watch.volumes[key] = v
	}
	// 这格正好是焦点时才同步到真正在出声的那一路。
	if key == a.focusKey() {
		a.setDefaultVolume(v)
		a.applyFocusAudio()
	}
	a.markDirty()
}

func watchKey(s Streamer) string { return s.Platform + "|" + s.RoomID }

// watchRecord 是观测墙落盘的一条。只存身份和展示用的元数据、以及这一格自己的
// 音量，不存签名地址、会话状态或播放进度——重启后重新取流，墙顺序和置顶关系保留。
type watchRecord struct {
	Platform string  `json:"platform"`
	RoomID   string  `json:"roomId"`
	Name     string  `json:"name"`
	Title    string  `json:"title,omitempty"`
	Category string  `json:"category,omitempty"`
	Viewers  int     `json:"viewers,omitempty"`
	Live     bool    `json:"live,omitempty"`
	Hue      float32 `json:"hue,omitempty"`
	CoverURL string  `json:"cover,omitempty"`
	// BackdropURL 是主播设的房间背景图，播放页的黑边底用它。
	//
	// 必须落盘：观测墙是进入播放页的入口之一，从墙上点开的同一间房，黑边底
	// 应当和从首页卡片点开时一模一样。之前只存了封面，于是从墙上进去的房间
	// 永远退回用封面糊——重启之后更是每一格都这样。
	BackdropURL string `json:"backdrop,omitempty"`
	AvatarURL   string `json:"avatar,omitempty"`
	// Volume 是这一格自己的音量（0–1）。nil 表示从没调过，下次上墙继承当时的
	// 全局音量；指针是为了把 0（静音）和「没存过」区分开。
	Volume *float32 `json:"volume,omitempty"`
}

func (a *App) watchRecordOf(s Streamer) watchRecord {
	r := watchRecord{
		Platform:    s.Platform,
		RoomID:      s.RoomID,
		Name:        s.Name,
		Title:       s.Title,
		Category:    s.Category,
		Viewers:     s.Viewers,
		Live:        s.Live,
		Hue:         s.Hue,
		CoverURL:    s.CoverURL,
		BackdropURL: s.BackdropURL,
		AvatarURL:   s.AvatarURL,
	}
	// 会话在时音量住在会话里；冷存只在没有会话时才有值。
	if sess := a.watch.sessions[watchKey(s)]; sess != nil {
		v := sess.volume
		r.Volume = &v
	} else if v, ok := a.watch.volumes[watchKey(s)]; ok {
		r.Volume = &v
	}
	return r
}

func (r watchRecord) streamer() Streamer {
	return Streamer{
		Platform:    r.Platform,
		RoomID:      r.RoomID,
		Name:        r.Name,
		Title:       r.Title,
		Category:    r.Category,
		Viewers:     r.Viewers,
		Live:        r.Live,
		Hue:         r.Hue,
		CoverURL:    r.CoverURL,
		BackdropURL: r.BackdropURL,
		AvatarURL:   r.AvatarURL,
	}
}

// normalizeWatchRooms 去重、丢掉没有房间身份的记录，并把上限钳到 watch.MaxRooms。
func normalizeWatchRooms(in []Streamer) []Streamer {
	seen := make(map[string]bool, len(in))
	out := make([]Streamer, 0, min(len(in), watch.MaxRooms))
	for _, s := range in {
		if s.Platform == "" || s.RoomID == "" {
			continue
		}
		key := watchKey(s)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, s)
		if len(out) >= watch.MaxRooms {
			break
		}
	}
	return out
}

// videoTrack 取这一间的呈现开关。墙格路径建引擎时直接记了 track（那是
// acceptWallEngine 拿到的 *playback.Engine）；媒体层起的引擎没有，就从
// player 取一次。两处指向同一个引擎。
func (s *roomSession) videoTrack() videoTrack {
	if s == nil {
		return nil
	}
	// 只有一个来源：从播放器取。acceptWallEngine 记下的 s.track 和这个
	// 指的是同一个 *playback.Engine，存两份只会让「换引擎时漏更新一份」
	// 这类 BUG 有地方藏。
	return engineOf(s.player)
}

// sessionFor 返回这一间的运行态，没有就建一个空的。
//
// 播放页从列表直接进来时，墙上没有这一格；这里建的对象和墙格用的是同一个
// 类型、同一张表，所以「上墙」不需要任何搬迁——它从一开始就是同一间房。
func (a *App) sessionFor(key string, room Streamer) *roomSession {
	a.watch.init()
	if s := a.watch.sessions[key]; s != nil {
		// 已经有会话：把这一份记录补进去，只补空字段。
		//
		// 一间房的身份是 platform|roomID，但它的**元数据**（封面、背景图、
		// 标题、头像）会从不同的入口进来，完整程度不一样：首页卡片带着全部
		// 字段，关注行和 state.json 里的观测墙只有一部分，搜索框按房间号打开
		// 时连昵称都是占位。谁先建会话，那份记录就冻结成了这一间的身份——
		// 从墙上点开的播放页因此永远拿不到主播背景图，黑边底一直退回封面。
		//
		// 只补空字段，不覆盖已有值：这条路上拿到的记录未必更新（占位记录会
		// 把标题写成「直播间 12345」），真正的刷新由 applyRoomInfo 负责。
		s.room = foldRoom(s.room, room, roomFillEmpty)
		return s
	}
	s := &roomSession{
		key:       key,
		room:      room,
		volume:    a.watchVolume(key),
		playing:   true,
		createdAt: time.Now(),
		log:       wallLog(key, ""),
	}
	// 冷存的音量移交给会话：之后同一时刻只有一个家。
	delete(a.watch.volumes, key)
	a.watch.sessions[key] = s
	return s
}

// roomFold 说明一次房间元数据合并该怎么对待已有值。
type roomFold int

const (
	// roomFillEmpty 只补空字段。会话已经建好、拿到这一份记录只是因为某个
	// 入口顺手把手里那份塞进来了——它未必比会话里的更新（搜索框按房间号
	// 打开时连昵称都是占位），所以不许覆盖。
	roomFillEmpty roomFold = iota
	// roomOverwrite 用新值覆盖。只有平台自己回的、确认是这一轮真相的那一份
	// （RoomInfo）才配走这一档。
	roomOverwrite
)

// foldRoom 按 mode 把 incoming 合进 current。
//
// 一间房的身份是 platform|roomID，但它的元数据（封面、背景图、标题、昵称、
// 头像）来自几个完整程度不同的入口：首页卡片带全部字段，关注行和 state.json
// 里的观测墙只有一部分，搜索框按房间号打开时连昵称都是占位；而平台自己回的
// RoomInfo 是最全的，主播换背景图也只有它会说。
//
// 合并必须按字段来：任何一方整份胜出都会抹掉另一方的东西。
func foldRoom(current, incoming Streamer, mode roomFold) Streamer {
	put := func(dst *string, src string) {
		if src == "" {
			return
		}
		if mode == roomFillEmpty && *dst != "" {
			return
		}
		*dst = src
	}
	put(&current.Name, incoming.Name)
	put(&current.Title, incoming.Title)
	put(&current.Category, incoming.Category)
	put(&current.CoverURL, incoming.CoverURL)
	put(&current.BackdropURL, incoming.BackdropURL)
	put(&current.AvatarURL, incoming.AvatarURL)
	// 人气是「有多少」而不是「是什么」：补空的任何时候都对，覆盖只允许
	// 平台那一份来。0 在这里既可能是「没人看」也可能是「这次没给」，
	// 所以覆盖时也不写 0。
	switch {
	case mode == roomOverwrite && incoming.Viewers > 0:
		current.Viewers = incoming.Viewers
	case current.Viewers == 0:
		current.Viewers = incoming.Viewers
	}
	if mode == roomOverwrite {
		current.Live = incoming.Live
	}
	return current
}

// applyRoomMeta 把平台刚回的这份房间元数据交给**所有**还在手上的那一间。
//
// 一间房的元数据在三个地方各存了一份，读者各不相同，而它们必须说的是同一
// 件事：
//
//   - roomSession.room：播放页的黑边底（backdropFor）、日志从这读；
//   - 观测墙记录：墙格重建时会话就是拿它建的，重启后还在；
//   - 关注记录：下次冷启动、关注页那一行从这读。
//
// 以前只有起播那条路会顺手点亮关注记录的 Live，元数据一个字段都不写；而
// 黑边底的背景图只可能来自房间信息与取流。于是平台把背景图给了我们，
// 它却谁也到不了——从墙上点开的房间，黑边底永远退回封面。
func (a *App) applyRoomMeta(room Streamer) {
	if room.Platform == "" || room.RoomID == "" {
		return
	}
	key := watchKey(room)
	// 会话在：平台这一份是这一轮的真相，覆盖它。
	if s := a.watch.sessions[key]; s != nil {
		s.room = foldRoom(s.room, room, roomOverwrite)
	}
	// 墙上的记录：同一份真相。
	for i := range a.ensureWatchRooms().Peek() {
		if watchKey(a.ensureWatchRooms().Peek()[i]) != key {
			continue
		}
		merged := foldRoom(a.ensureWatchRooms().Peek()[i], room, roomOverwrite)
		if merged != a.ensureWatchRooms().Peek()[i] {
			// 新分配：这条可能正被 watchWall 遍历。
			out := make([]Streamer, len(a.ensureWatchRooms().Peek()))
			copy(out, a.ensureWatchRooms().Peek())
			out[i] = merged
			a.setWatchRooms(out)
			a.markDirty()
			a.invalidateWindows()
		}
		break
	}
	// 关注记录：同一份真相。这里用 patch 而不是整份赋回，是为了不碰
	// FollowedAt 和 Live——前者是用户自己的时间，后者是「这一轮查到的
	// 状态」，各有各的写者。
	a.writeFollowStatus(room.Platform, room.RoomID, func(f *FollowRecord) {
		patchFollowFrom(f, room)
	})
}

// streamerFromRoomInfo 把平台回的房间信息摊成 Streamer。
//
// 平台这几个接口回的字段完整程度不同（B 站 RoomInfo 给 background，
// 取流那条路不给），所以这里只做字段搬运，判断留给 foldRoom。
func streamerFromRoomInfo(r live.Room) Streamer {
	return Streamer{
		Platform:    string(r.Platform),
		RoomID:      r.RoomID,
		Name:        r.Nickname,
		Title:       r.Title,
		Category:    r.Area,
		Viewers:     int(r.Viewers),
		Live:        r.Live,
		CoverURL:    r.Cover,
		AvatarURL:   r.Avatar,
		BackdropURL: r.Background,
	}
}

// streamerFromStream 把取流结果里那份房间信息摊成 Streamer。
//
// live.Stream 是取流路径手上的那一份：目录和搜索接口都不下发背景图，
// 只有起播这一次会顺手拿到它（见 live.Stream.Background）。key 是这一间的
// platform|roomID——起播路径上的 Stream 不一定带着 Platform。
func streamerFromStream(key string, s live.Stream) Streamer {
	platform := string(s.Platform)
	if platform == "" {
		platform, _, _ = strings.Cut(key, "|")
	}
	return Streamer{
		Platform:    platform,
		RoomID:      s.RoomID,
		Name:        s.Nickname,
		Title:       s.Title,
		AvatarURL:   s.Avatar,
		Live:        s.Live,
		BackdropURL: s.Background,
	}
}

func (a *App) watchHas(key string) bool {
	for _, s := range a.ensureWatchRooms().Peek() {
		if watchKey(s) == key {
			return true
		}
	}
	return false
}

// 画布尺寸从「高是 18 的倍数」的格子里取：高 18k、宽 32k，比例正好
// 16:9，宽高都是偶数。mpv 按这个尺寸开画布，比例和格子差一点点，多出来
// 的部分就会被它补成黑边、再被上屏那一层放大到格子上。
const (
	watchStep = 18
	watchMinK = 10 // 320×180
	watchMaxK = 40 // 1280×720
)

// watchSize 把格子 DIP 换成渲染像素：2 倍留 DPI 余量，上限 1280×720。
// 源流不降档；这只是呈现尺寸。
//
// 画布必须和格子一样是精确的 16:9。旧实现按格子的浮点宽高各乘 2 再取整，
// 得到 1008×566 这种比例，mpv 会把 16:9 的流补出黑边；上屏再 Contain 回
// 16:9 的格子，黑边就落在格子四边上——日间模式里每格一圈 1 物理像素的黑
// 线，非常显眼。撞到 1280 上限时更糟：旧实现先把 w 夹到 1280 再做除法，
// h 根本没缩，宽格子会拿到 1.71 甚至 1.49 的画布，黑边宽到几十像素。
// 所以高度落到最近的 18 的倍数上，比例就精确了。墙上的格子统一 16:9
// （见 watchAspect），只用高度推宽高两项。
func watchSize(r watch.Rect) (int, int) {
	k := int(math.Round(float64(r.H) * 2 / watchStep))
	k = min(max(k, watchMinK), watchMaxK)
	return 32 * k, watchStep * k
}

// watchPlayer 返回这一间此刻的播放器。墙格和播放页画的是同一个对象，
// 所以只需查会话表——媒体层不再单独持有另一份。
func (a *App) watchPlayer(key string) *ui.VideoPlayer {
	if key == "" {
		return nil
	}
	if s := a.watch.sessions[key]; s != nil {
		return s.player
	}
	return nil
}

// watchShow 是墙可见时的每帧同步：补齐会话、更新渲染尺寸、关掉已经不在墙上的。
func (a *App) watchShow(rects map[string]watch.Rect) {
	a.watch.init()
	wasHidden := !a.watch.hiddenSince.IsZero()
	opened, closed := 0, 0
	a.watch.rects = rects
	// 墙又可见了：保留窗口从头计，停掉的预览在这里重建（缺会话的格子
	// 走 watchOpenSession，签名地址还在有效期就跳过平台往返）。
	a.watch.hiddenSince = time.Time{}
	a.watch.parked = false
	// 墙背后的格子被 watchHide 暂停过：回墙就恢复。
	for key := range a.watch.pausedBehind {
		if s := a.watch.sessions[key]; s != nil && s.player != nil {
			s.player.Play()
		}
		delete(a.watch.pausedBehind, key)
	}
	seen := make(map[string]bool, len(a.ensureWatchRooms().Peek()))
	for _, room := range a.ensureWatchRooms().Peek() {
		key := watchKey(room)
		seen[key] = true
		// 上墙这一刻先把这格自己的音量定下来：没调过的格继承当时的全局
		// 音量，之后各格独立。会话已经在了就以会话为准。
		if a.watch.sessions[key] == nil {
			if _, ok := a.watch.volumes[key]; !ok {
				a.watch.volumes[key] = a.getDefaultVolume()
			}
		}
		if _, ok := rects[key]; !ok {
			continue
		}
		// 已有的会话：推一次呈现尺寸。值没变时 applyPresentTo 自己会跳过。
		// 焦点那一路也在这张表里，墙格和播放页画的是同一个播放器。
		if s := a.watch.sessions[key]; s != nil {
			a.applyPresentTo(s)
			continue
		}
		if a.Win == nil {
			// 视图测试没有窗口：不取流、不起引擎，格子停在封面上。
			continue
		}
		s := a.sessionFor(key, room)
		a.watchOpenSession(s)
		opened++
	}
	for key, s := range a.watch.sessions {
		if !seen[key] {
			// 焦点那一间可能不在墙上（从列表打开的、收在岛里的）：
			// 它不在墙上不等于不要了，墙只画墙上的格子。
			if a.focus == s {
				continue
			}
			a.closeSession(s, "off-wall")
			closed++
			continue
		}
		if wasHidden && s != a.focus {
			// 墙刚回到屏上：隐藏期间墙层看门狗停摆（见 watchTick），
			// 离开前攒下的退避和隐藏的那段时长都不能带回来。离线格
			// 立刻探一次、失败格立刻重开；首帧预算与缓冲计时从这一刻
			// 重新起算，不把隐藏的那段算进去。
			s.retryAt = time.Time{}
			s.lastPos = 0
			s.stillSince = time.Time{}
			if s.player == nil || !s.player.Ready() {
				s.openedAt = time.Now()
			}
		}
	}
	if wasHidden || opened > 0 || closed > 0 {
		diag.Ref{Sub: "wall"}.Logger().Info().
			Str(diag.Event, diag.EvWallShow).Int(diag.Rooms, len(rects)).
			Int("opened", opened).Int("closed", closed).Msg("墙显示")
	}
}

// watchHide 在墙不可见时调用：只记一个时刻。
//
// 不在这里关会话，也没有「看不见多久就回收」的窗口：离开墙由 watchPark
// 单独判断（播放页不算离开）。连接、签名地址、解码器都留着。
func (a *App) watchHide() {
	a.watch.init()
	if a.watch.hiddenSince.IsZero() {
		a.watch.hiddenSince = time.Now()
		a.pauseWallBehind()
		diag.Ref{Sub: "wall"}.Logger().Info().
			Str(diag.Event, diag.EvWallHide).Msg("墙隐藏")
	}
}

// pauseWallBehind 暂停墙背后还在播的格子（进了播放页）。
//
// 「其余格子继续播」的代价不是留着解码器那么轻：每一路每秒几十次 mpv
// 事件都会把 tick 投回主线程，还有解码和音频输出，播放页的帧节奏被它们
// 拖得忽长忽短——实测 6 格时约每 200ms 掉一拍（33–45ms 的空档夹着 9–14ms
// 的短间隔），弹幕看着一顿一顿；把这几格暂停，播放页立刻回到 16.6ms 的
// 稳帧。暂停不关会话：流、解码器、连接都还在，回墙时 watchShow 恢复。
// 焦点那一间就是播放页自己在放，不动；用户自己暂停过的格子不记，回来不替他播。
func (a *App) pauseWallBehind() {
	if a.routePath() != routePlayer {
		return
	}
	if a.watch.pausedBehind == nil {
		a.watch.pausedBehind = map[string]bool{}
	}
	for key, s := range a.watch.sessions {
		if key == a.focusKey() || s.player == nil || !s.player.Playing() {
			continue
		}
		s.player.Pause()
		a.watch.pausedBehind[key] = true
	}
}

// WatchHidden 是"窗口整体看不见"的入口：最小化、或者主窗口被小窗换下去。
//
// 和 watchHide 的区别只在调用者：Shell 每帧按路由判断"墙在不在屏上"，
// 而最小化时 Shell 根本不重建，所以那条路走不到它。没有这个入口，
// hiddenSince 会停在最小化之前，回来时「刚回到墙上」的收尾就落错地方。
//
// 它同时是 App.windowHidden 的唯一写者之一（另一个是 WatchShown）：
// 窗口可见性是一个事实，写入口只有这两个函数。
func (a *App) WatchHidden() {
	a.windowHidden = true
	a.watchHide()
}

// WatchShown 是它的反向：窗口回来了，标记清掉。
// hiddenSince 不在这里清：最小化/小窗换下去也是墙看不见，墙回到屏上时
// 由 watchShow 按 wasHidden 收尾（重置退避与计时）再清掉。
func (a *App) WatchShown() {
	a.windowHidden = false
	a.watch.init()
}

// watchPark 在真正离开观测墙时停掉墙上的预览。
//
// 「真正离开」是去首页 / 关注主播 / 订阅分区这些地方。进播放页不算：
// 从墙上点进某一间，背后还是这面墙，退出就回来了，其余格子继续播——
// 那一段保留解码的代价是用户认下的。
//
// 停掉的是非焦点会话：焦点那一间离开墙之后就是后台收听，声音不能断。
// 会话关掉时签名地址留在 wall.resume，回墙时 watchShow 重建，没过期就
// 跳过平台往返。
func (a *App) watchPark() {
	a.watch.init()
	if a.watch.parked {
		return
	}
	a.watch.parked = true
	focus := a.focusKey()
	for _, s := range a.watch.sessions {
		if s.key == focus {
			continue
		}
		a.closeSession(s, "wall-left")
	}
}

// takeResume 取走这一格保留的签名地址（一次性），过期了就丢掉。
func (a *App) takeResume(key string) (wallResume, bool) {
	a.watch.init()
	r, ok := a.watch.resume[key]
	if !ok {
		return wallResume{}, false
	}
	delete(a.watch.resume, key)
	if !time.Now().Before(r.until) {
		return wallResume{}, false
	}
	return r, true
}

// rememberResume 在关掉引擎时留下签名地址，供下次重连直接用。
func (a *App) rememberResume(s *roomSession) {
	if s == nil || s.up.URL == "" {
		return
	}
	until := s.up.Expires
	if until.IsZero() {
		until = time.Now().Add(watchResumeGuess)
	}
	if !time.Now().Before(until) {
		return
	}
	a.watch.init()
	a.watch.resume[s.key] = wallResume{stream: s.stream, up: s.up, until: until}
}

// closeSession 是会话唯一的销毁入口：留下重连凭据，把音量交回冷存（还在
// 墙上时），关引擎、删表项。焦点指向它时一并清掉——焦点不能指向已删的会话。
// closeSession 是会话唯一的销毁入口。cause 只用于日志：” 表示调用方没有
// 特别原因（测试、兜底路径），其余调用点应给出 reap / off-wall / removed /
// focus-ended / media-close 之一。
func (a *App) closeSession(s *roomSession, cause ...string) {
	if s == nil {
		return
	}
	why := ""
	if len(cause) > 0 {
		why = cause[0]
	}
	aliveMS := int64(0)
	if !s.createdAt.IsZero() {
		aliveMS = time.Since(s.createdAt).Milliseconds()
	}
	s.event().Str(diag.Event, diag.EvWallClose).Str(diag.Cause, why).
		Int64(diag.AgeMS, aliveMS).Int("restarts", s.restarts).
		Bool("first_frame", s.firstFrame).Msg("墙格关闭")
	// 关引擎之前把签名地址留下来：下次重连能省掉一次平台往返。
	a.rememberResume(s)
	if a.watchHas(s.key) {
		a.watch.init()
		a.watch.volumes[s.key] = s.volume
	} else {
		delete(a.watch.volumes, s.key)
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.dropEngine()
	delete(a.watch.sessions, s.key)
	if a.focus == s {
		// 焦点这一间被销毁：媒体层那一轮也必须一起作废。
		//
		// 只清 a.focus 是不够的——m.ctx 还活着，后台取流的 goroutine 不会被
		// 取消；它回来时 applyMedia 的代次检查（`sess.expired() || seq 不等`）
		// 也认为「这仍是当前一轮」，于是一份属于已删房间的结果照常写进
		// a.media 的字段。cancelSession 推进 seq、清 ctx，两件事一起成立。
		a.media.cancelSession()
		a.focus = nil
		a.closeDanmaku()
		a.resetDanmuHistory()
	}
}

// watchOpenSession 取流并起这一格的引擎。所有结果都回到主线程再接纳。
func (a *App) watchOpenSession(s *roomSession) {
	if s == nil || s.loading || s.player != nil {
		return
	}
	// 离线格也允许重开：蹲开播靠的就是它。调用方负责退避。
	// offline 留到真的接上引擎再清，重试期间岛和墙格保持未开播形态。
	if a.Win == nil {
		// 视图测试没有窗口；真实窗口在 NewApp 之后就有了。
		return
	}
	prov, ok := providerFor(live.Platform(s.room.Platform))
	if !ok {
		// 走失败那一档，不自己写一句 err 就返回：loading / retryAt / offline
		// 全留在零值，watchTick 会把这一格当成「可以开」，于是每一帧都再进来
		// 一次——一格一秒六十行同样的告警，而且永远不退避。取流失败的落点是
		// 「记一笔、定一个退避时刻」，这里要的是同一个落点。
		a.watchFail(s, "provider", "该平台还不支持取流", nil)
		return
	}
	// 记下来给 watchEnded 用：判死后要先问平台是不是真下播，没填的话
	// nil 接口断言恒为 false，会被当成「还在播」白白重开一轮。
	s.prov = prov
	if s.cancel != nil {
		s.cancel()
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.seq++
	// 新的一轮作废在途的探测与确认：它们回来时按 seq 被丢掉，不会再自己清掉
	// 「在查」这两个标记。不在这里清，这一格就再也探不了、也确认不了。
	s.probing = false
	s.checking = false
	s.log = wallLog(s.key, fmt.Sprintf("watch#%d", s.seq))
	s.loading = true
	s.err = ""
	s.reconnecting = false
	s.openedAt = time.Now()

	ctx, seq, win := s.ctx, s.seq, a.Win
	// 每一格用自己的房间记录：墙上同时挂着几个平台，档位名互不相通。
	quality := a.qualityFor(s.key)
	line := a.lineIDFor(s.key, s.stream)
	room := s.room
	// 保留的凭据必须在主线程取走：那张表只属于主线程。
	resume, fromResume := a.takeResume(s.key)
	s.log.Info().Str(diag.Event, diag.EvWallOpen).
		Int("attempt", s.restarts).Bool("resume", fromResume).
		Str(diag.Quality, quality).Str(diag.Line, line).Msg("墙格开始取流")
	go func() {
		// 先试保留的签名地址：重连最贵的一段不是网络，是重新问平台要地址。
		// 打不开（过期 / 房间没了）就退回完整取流，不额外退避。
		if fromResume {
			if e, err := openNative(context.Background(), resume.up.URL, wallPlaybackOptions(resume.up, s.key, fmt.Sprintf("watch#%d", seq))); err == nil {
				a.acceptWallEngine(s, ctx, seq, win, e, resume.stream, resume.up)
				return
			}
		}
		fctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		info, v, err := fetchStream(fctx, prov, room.RoomID, line, quality)
		if err != nil {
			if ctx.Err() == nil {
				a.scheduleOnMain(win, func() {
					if a.watch.sessions[s.key] == s && s.seq == seq {
						a.watchFail(s, "fetch", "取流失败", err)
					}
				})
			}
			return
		}
		if !info.Live {
			a.scheduleOnMain(win, func() {
				if a.watch.sessions[s.key] == s && s.seq == seq {
					a.watchOffline(s)
				}
			})
			return
		}
		if v.URL == "" {
			a.scheduleOnMain(win, func() {
				if a.watch.sessions[s.key] == s && s.seq == seq {
					a.watchFail(s, "variant", "没有拿到可播放的地址", nil)
				}
			})
			return
		}
		// 引擎不挂取流 ctx：同一路可能被交接给播放页 / 墙上的另一格。
		e, err := openNative(context.Background(), v.URL, wallPlaybackOptions(v, s.key, fmt.Sprintf("watch#%d", seq)))
		if err != nil {
			// 后端起不来（libmpv 缺 / 载不进）和「这条流不行」分开说：
			// 前者的重试与换线路都不会好，文案要指到真正缺的东西上。
			msg := "播放组件打不开这个流"
			if errors.Is(err, playback.ErrBackend) {
				msg = "播放组件缺失或损坏（libmpv 加载失败）"
			}
			if ctx.Err() == nil {
				a.scheduleOnMain(win, func() {
					if a.watch.sessions[s.key] == s && s.seq == seq {
						a.watchFail(s, "native", msg, err)
					}
				})
			}
			return
		}
		a.acceptWallEngine(s, ctx, seq, win, e, info, v)
	}()
}

// wallPlaybackOptions 是墙上每一格起播时的选项。
//
// 和播放页一样：NoBackBuffer 关掉用不上的回退缓存，CacheBytes 把前向缓存
// 钉在小值。直播不能回退、也读不了那么深。
func wallPlaybackOptions(v live.Variant, key, session string) playback.Options {
	return playback.Options{
		Headers:       v.Headers,
		Width:         v.Width,
		Height:        v.Height,
		FrameRate:     v.FrameRate,
		StartSilent:   true,
		SkipAudioGate: true,
		NoBackBuffer:  true,
		CacheBytes:    liveDemuxerCacheBytes,
		GPU:           true,
		Key:           key,
		Session:       session,
		Role:          "wall",
		MPVLog:        mpvLogLevel(),
	}
}

// acceptWallEngine 把开好的引擎接到这一格上。必须在主线程调用（内部走 runOnMain）。
//
// closeEngine 是「就地关掉这枚没人接的引擎」的接缝：真引擎要 libmpv，测试里造
// 不出来，换成计数壳才能断言「窗口没了，引擎真的被关、只关一次」。两条放弃的
// 路径都走它——回调跑不起来（窗口没了），以及回调跑起来但这一格已经不作数。
var closeEngine = func(e *playback.Engine) { _ = e.Close() }

func (a *App) acceptWallEngine(s *roomSession, ctx context.Context, seq int, win *mygo.Window, e *playback.Engine, info live.Stream, v live.Variant) {
	// 接住返回值。runOnMain 在 win 为 nil 或已销毁时返回 false，回调**永远
	// 不会跑**——而 e.Close() 写在回调里，这一枚刚开出来的引擎就此无人管：
	// 一条流、一个解码器、一块显存。窗口销毁/重建的间隙每走过一次就漏一个。
	if !a.scheduleOnMain(win, func() {
		if ctx.Err() != nil || a.watch.sessions[s.key] != s || s.seq != seq {
			closeEngine(e)
			return
		}
		p := ui.NewEngineVideoPlayer(e)
		// 呈现尺寸不在这里推：applyPresent 每帧从 presentSizeFor 求一次，
		// 值变了才推给引擎。这一格上墙时就是格子物理像素。
		openMS := int64(0)
		if !s.openedAt.IsZero() {
			openMS = time.Since(s.openedAt).Milliseconds()
		}
		s.attachPlayer(p)
		s.track = e
		// 新引擎上的呈现尺寸还是它自己的默认值，而 s.present 记的是上一枚
		// 引擎推过的意图——`want == s.present` 会短路，于是这一格永远按视频
		// 原始尺寸（1080p）渲染。新引擎一律强推一次，不只焦点格要。
		a.presentNewEngine(s)
		// 音量按「是不是焦点」求：非焦点预览一律 0，焦点落它自己的值。
		// 不能用 SetMuted：MyGo 把静音视频当「一张画」调度，系统要求
		// 减少动效、窗口被遮住或元素不再显示时会把它按住不播，时间轴
		// 随之停住——墙的看门狗就会把一路好好的流当断流重连。
		a.applySessionVolume(s)
		// 引擎已经开出来了：首帧预算从这里重新计时，播放器迟迟不出图
		// 时由 watchTick 接手，不能让取流阶段的耗时提前吃掉这段预算。
		line := a.lineIDFor(s.key, info)
		s.openedAt = time.Now()
		s.event().Str(diag.Event, diag.EvWallReady).Int64(diag.OpenMS, openMS).
			Str(diag.Quality, v.Label).Str(diag.Line, line).
			Str(diag.URLHost, diag.Host(v.URL)).Bool(diag.GPU, e.GPU()).
			Msg("墙格引擎就绪")
		s.stream, s.up = info, v
		// 平台这一轮回了房间元数据（含主播背景图）：交给会话和观测墙。
		// 墙格起播同样要 —— 从墙上点进播放页的黑边底用的就是这一份。
		a.applyRoomMeta(streamerFromStream(s.key, info))
		// 平台确认的档位写回这一格自己的记录：激活 / 进播放页时读的就是它。
		a.learnRoomChoice(s.key, info, v)
		s.loading = false
		s.offline = false
		s.err = ""
		s.reconnecting = false
		s.firstFrame = false
		s.stillSince = time.Now()
		s.lastPos = 0
		if s == a.focus {
			// 焦点这一间后开出来的引擎：把这一间自己的播放意图推上去。
			// 呈现尺寸上面已经推过（新引擎必须走一次），这里只管声音。
			a.applyFocusAudio()
		}
		a.invalidateWindows()
	}) {
		// 回调没跑：这个引擎是本 goroutine 刚开出来的，还没交给任何人，
		// 就地关掉。已经在窗口销毁之后了，没有别的线程会碰它。
		closeEngine(e)
	}
}

// focusFailed 处理「焦点这一间没有声音了」。
//
// 在播放页上保留焦点：错误层和岛上的退出键都还要用，用户能看见发生了什么。
// 在别处（墙上、后台收听）收掉焦点——没有声音就不该继续占着岛。
func (a *App) focusFailed(s *roomSession) {
	if s == nil || a.focus != s {
		return
	}
	if a.Router != nil && a.Router.Path() == routePlayer {
		return
	}
	a.closeFocus()
}

func (a *App) watchFail(s *roomSession, stage, msg string, err error) {
	if s == nil {
		return
	}
	s.dropEngine()
	s.loading = false
	s.err = msg
	s.firstFrame = false
	// 这一轮到此为止：在途的取流必须停。
	//
	// 首帧预算 20 秒比取流预算 25 秒短，所以慢取流一定是先判首帧超时、
	// 五秒后取流自己超时回来。不取消的话，那个 goroutine 回来时仍然通过
	// watchOpenSession 里回调的 key/seq 守卫，同一轮被再记一次失败——一次
	// 超时记两笔，退避从 2 秒直接跳到 8 秒。取消之后 ctx.Err() 非空，
	// 取流回调里 `if ctx.Err() == nil` 那一层会拦掉它。
	if s.cancel != nil {
		s.cancel()
	}
	s.failures++
	s.retryAt = time.Now().Add(watchBackoff(s.failures))
	// 这一条以前完全不存在：用户在格子上看到「取流失败」，日志里零痕迹。
	// stage 说明败在哪一步，err 保留可安全记录的原因。
	s.eventWarn().Str(diag.Event, diag.EvWallFail).Str(diag.Stage, stage).
		Str(diag.Cause, msg).Dict(diag.ErrField, diag.Err(err)).
		Int("failures", s.failures).Int("restarts", s.restarts).
		Int64(diag.RetryMS, time.Until(s.retryAt).Milliseconds()).
		Msg("墙格失败")
	// 焦点是「谁在出声」。引擎已经关了还留着绿点，岛却按「没有引擎」
	// 回时钟，两个地方各说各话。收掉焦点：绿点消失、岛回时钟。
	a.focusFailed(s)
	a.invalidateWindows()
}

// markSessionOffline 把一间会话落到「平台确认未开播」的终态。
//
// 判据是 dead()：没有引擎、没在 loading、且 offline/err 已落。播放页重试
// 走 startStream 而不是墙的 watchOffline，以前只清 loading 不写 offline，
// 于是会话既不算死也不算活：岛停在 Live Activity 形态、墙格不再显示
// 「主播暂时没有开播」。终态只写这一处，两条路径共用。
func (a *App) markSessionOffline(s *roomSession) {
	if s == nil {
		return
	}
	s.dropEngine()
	s.loading = false
	s.offline = true
	s.err = "主播暂时没有开播"
	s.firstFrame = false
	s.up = live.Variant{}
	s.playing = false
}

func (a *App) watchOffline(s *roomSession) {
	if s == nil {
		return
	}
	a.markSessionOffline(s)
	// 这一轮到此为止：在途的取流必须停，代次也要推进。
	//
	// 只落 offline 是不够的——取流回来时守卫看的是「同一个会话 + 同一个
	// seq」，两样都没变，一份「还没下播」的旧结论就会把解码器挂到一格已经
	// 写着未开播的画面上。watchFail 早就这么做，两条终态必须一样。
	if s.cancel != nil {
		s.cancel()
	}
	s.seq++
	a.watch.init()
	delete(a.watch.resume, s.key)
	// 蹲开播：按离线节奏探测，上限 5 分钟。failures 不清零——一个长期
	// 没开播的房间不该每 30 秒问一次平台。
	s.failures++
	s.retryAt = time.Now().Add(offlineProbeBackoff(s.failures, s.key))
	s.event().Str(diag.Event, diag.EvWallOffline).Str(diag.Cause, "offline").
		Int("failures", s.failures).Int("restarts", s.restarts).
		Int64(diag.RetryMS, time.Until(s.retryAt).Milliseconds()).
		Msg("墙格未开播")
	// 下播就是没有声音：焦点跟着收掉，绿点和岛一起消失。
	a.focusFailed(s)
	a.invalidateWindows()
}

func watchBackoff(n int) time.Duration {
	switch {
	case n <= 1:
		return 2 * time.Second
	case n == 2:
		return 8 * time.Second
	case n == 3:
		return 30 * time.Second
	default:
		return 2 * time.Minute
	}
}

// offlineProbeBackoff 是离线格探测开播的间隔：30s、1m、2m、4m，再加按房间
// 摊开的抖动（最多 59 秒）。
//
// 上限 4m59s 来自产品要求：主播开播之后，墙上最多 5 分钟跟上。不要求实时。
// 抖动按房间号算而不是随机，测试里可复现，也保证一排离线格不同时到点。
func offlineProbeBackoff(failures int, key string) time.Duration {
	base := 30 * time.Second
	for i := 1; i < failures && base < 4*time.Minute; i++ {
		base *= 2
	}
	if base > 4*time.Minute {
		base = 4 * time.Minute
	}
	var h uint32 = 2166136261 // FNV-1a
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return base + time.Duration(h%60)*time.Second
}

// wallOnScreen 报告墙此刻是不是真的在屏上：路由在观测墙，且没有被最小化
// 或小窗换下去。离线探测只在它为真时发生——看不见的格子开没开播没有意义。
func (a *App) wallOnScreen() bool {
	return a.onWatchWall() && a.watch.hiddenSince.IsZero()
}

// watchProbe 静默问一次平台这一格开没开播。
//
// 无感是硬要求：探测期间不动 loading、err、offline，格子上还是
// 「主播暂时没有开播」，没有 spinner、没有「正在刷新」。只有平台说开播了，
// 才走正常起播——那时才允许出现加载态。
func (a *App) watchProbe(s *roomSession, now time.Time) {
	if s == nil || s.probing || s.loading || s.player != nil || s.checking {
		return
	}
	a.watch.init()
	// 一排离线格同时到点时错开：一次 tick 最多起一个探测。
	if !a.watch.lastProbe.IsZero() && now.Sub(a.watch.lastProbe) < 500*time.Millisecond {
		return
	}
	prov, ok := providerFor(live.Platform(s.room.Platform))
	if !ok {
		// 失败要**记上**再算退避。原来用 failures+1 算、却不写回：每一次都拿到
		// 同一个延迟，退避永远升不了级，一个接不进来的平台会被按固定节拍一直问。
		s.failures++
		s.retryAt = now.Add(offlineProbeBackoff(s.failures, s.key))
		return
	}
	ri, ok := prov.(live.RoomInfoer)
	if !ok {
		// 平台没有单点查询：只能退回完整取流，退避照算。同上，先记失败。
		s.failures++
		s.retryAt = now.Add(offlineProbeBackoff(s.failures, s.key))
		a.watchOpenSession(s)
		return
	}
	win := a.Win
	if win == nil {
		return
	}
	s.probing = true
	a.watch.lastProbe = now
	s.failures++
	s.retryAt = now.Add(offlineProbeBackoff(s.failures, s.key))
	key, roomID, seq := s.key, s.room.RoomID, s.seq
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		room, err := ri.RoomInfo(ctx, roomID)
		a.scheduleOnMain(win, func() {
			// 结论只属于发起它的那一轮。探测最久十五秒，用户在这中间点了
			// 「重新加载」时这一格已经是另一轮了：一份陈旧的「开播了」会把
			// 刚起的引擎换掉，一份陈旧的「还是没开播」会把新的那一路按住。
			if a.watch.sessions[key] != s || s.seq != seq {
				return
			}
			s.probing = false
			// 元数据先落地，再判开播：背景图、封面、标题跟着这一次返回一起
			// 更新，和「开没开播」是同一件事的两面。
			if err == nil {
				a.applyRoomMeta(streamerFromRoomInfo(room))
			}
			result := "offline"
			if err != nil {
				result = "error"
			} else if room.Live {
				result = "live"
			}
			if result != s.probeResult || result == "error" {
				s.event().Str(diag.Event, diag.EvWallProbe).
					Str(diag.Stage, "offline-probe").Str(diag.Result, result).
					Int("probes", s.failures).Dict(diag.ErrField, diag.Err(err)).
					Msg("平台探测")
				s.probeResult = result
			}
			if err != nil || !room.Live {
				// 还是没开播：什么都不变，格子不闪。
				return
			}
			s.offline = false
			s.err = ""
			s.failures = 0
			s.retryAt = time.Time{}
			s.up = live.Variant{}
			a.watchOpenSession(s)
		})
	}()
}

// watchFirstFrame 记这一格真的出了第一帧。退避只在这里清零。
//
// 引擎开出来不算数：一条平台说在播、实际不出帧的流，如果按"开出来了"清零
// failures，就会 20 秒超时 → 2 秒重开 → 又清零，永远循环下去。
func (a *App) watchFirstFrame(s *roomSession) {
	if s == nil || s.firstFrame {
		return
	}
	openMS := int64(0)
	if !s.openedAt.IsZero() {
		openMS = time.Since(s.openedAt).Milliseconds()
	}
	failures := s.failures
	s.firstFrame = true
	s.firstFrameAt = time.Now()
	s.failures = 0
	s.retryAt = time.Time{}
	// 成功线以前完全没有。没有它，日志只能证明「坏过」，不能证明「好过」；
	// 重连循环和正常刷新在日志上长得一模一样。
	s.event().Str(diag.Event, diag.EvWallFirstFrame).
		Int64(diag.OpenMS, openMS).Int("failures_before", failures).
		Int("restarts", s.restarts).Msg("墙格首帧可用")
}

// watchFirstFrameLost 处理"引擎开着、过了首帧预算还没画面"。
//
// 先收掉引擎（这一格立刻回到可重试状态），再问一次平台：真下播就落未开播，
// 之后按离线节奏探测；还在播才按失败退避重开。不问平台的话，平台已经下播
// 的房间会被一轮轮重开，永远按"在播"处理。
func (a *App) watchFirstFrameLost(s *roomSession) {
	if s == nil || s.checking {
		return
	}
	a.watchRestart(s, "首帧超时")
	prov := s.prov
	if prov == nil {
		prov, _ = providerFor(live.Platform(s.room.Platform))
	}
	ri, ok := prov.(live.RoomInfoer)
	win := a.Win
	if !ok || win == nil {
		return
	}
	s.checking = true
	key, roomID, seq := s.key, s.room.RoomID, s.seq
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		room, err := ri.RoomInfo(ctx, roomID)
		a.scheduleOnMain(win, func() {
			// 同 watchProbe：判定绑定在发起它的那一轮上，新一轮开出来之后
			// 一份十秒前的「没开播」不许把新引擎收掉。
			if a.watch.sessions[key] != s || s.seq != seq {
				return
			}
			s.checking = false
			if err != nil {
				return
			}
			// 这一轮平台确实回了房间信息：元数据顺手更新。
			a.applyRoomMeta(streamerFromRoomInfo(room))
			if room.Live {
				return
			}
			a.watchOffline(s)
		})
	}()
}

// watchReload 是格子控制台上的「重新加载」，作用于当前 hover 的那一格。
//
// 同一间房只有一个会话：播放页上看的就是它时走媒体的整路重取（保留弹幕），
// 墙上预览走墙的重开。两条路都先清掉终态与退避——用户点的这一次不该再等
// 上一轮攒出来的 2 分钟。
// watchReloadBelongsToMedia 报告这一间的「重新加载」该归谁执行。
//
// 焦点那一间**一律**归媒体层，**不看 fullSize()**。原来的条件是
// `s == a.focus && a.fullSize()`：焦点收进岛（后台收听）时 fullSize() 为假，
// 于是落到墙路径 —— watchOpenSession 会再开一枚引擎，而 acceptWallEngine 里
// attachPlayer 只是 `s.player = p`，旧引擎不关。同一间房两个引擎，媒体层的
// m.ctx 还描述着上一轮，看门狗和声音从此各说各话。
func (a *App) watchReloadBelongsToMedia(s *roomSession) bool {
	return s != nil && s == a.focus
}

func (a *App) watchReload(room Streamer) {
	key := watchKey(room)
	s := a.watch.sessions[key]
	if s == nil {
		return
	}
	// 焦点这一间**一律**交给媒体层，不再按 fullSize 分流。
	//
	// 原来条件是 `s == a.focus && a.fullSize()`：焦点收进岛（后台收听）时
	// fullSize() 为假，于是落到下面的墙路径 —— watchOpenSession 会**再开一枚
	// 引擎**，而 acceptWallEngine 里 attachPlayer 只是 `s.player = p`，旧引擎
	// 不关。同一间房两个引擎，媒体层的 m.ctx 还描述着上一轮。看门狗和声音
	// 从此各说各话。媒体层才是焦点这一间的所有者，不管它在不在全尺寸视图里。
	if a.watchReloadBelongsToMedia(s) {
		s.err = ""
		s.failures = 0
		s.retryAt = time.Time{}
		a.retryStream()
		return
	}
	s.event().Str(diag.Event, diag.EvWallReload).Msg("用户重新加载")
	s.restarts = 0
	a.watchRestart(s, "user-reload")
	s.err = ""
	s.failures = 0
	s.retryAt = time.Time{}
	a.watchOpenSession(s)
}

// watchDeadReason 报告这一格是不是已经不能继续播了，空串表示还活着。
//
// 直播没有「播完」：播放器自己结束、报错，或者时间轴停住，才说明这颗地址
// 不能用了。三条误判单独处理：
//
//   - 时间轴用「有没有变化」而不是「有没有变大」。HLS 刷新播放列表时位置
//     会重排，甚至往回跳；只认递增会把一路好好的流当成断流。
//   - 还没出图时不判死：慢启动由首帧预算管，不该在 6 秒时先被这里砍掉。
//   - 缓冲给更宽的窗口：6 秒就判死等于把一条正要恢复的流掐掉。20 秒
//     （streamBufferStallTimeout）给了短抖动自己接上的机会。
//
// 不再看音频时钟。eefee76 当年是拿它救 HLS 的「画面冻住、音频照走」，
// 但 FLV 单连接断供时 mpv 连音频一起暂停：2026-11-22 实测四种断法（完全
// 停发 / 慢节点 / 只发音频 / 视频内容损坏），音频都在 250ms 内跟着停，
// 自然播放 420 秒里「画面停、音频走」出现 0 次。音频时钟不再提供任何
// 「还活着」的信息，反而会让一张冻住的画面永远不重连。
//
// 观测点由 observeWallStall 推进——watchTick 每拍都会先跑它，墙格与焦点格
// 都一样。这里只判不写：两个函数都写 lastPos / stillSince 时，后者的「位置
// 变了」分支永远进不去，判死的基准实际由前者的实现决定。
func watchDeadReason(ready, playing, buffering, ended bool, stillSince, now time.Time) string {
	if ended {
		return "播放器报告结束"
	}
	if !ready || !playing {
		return ""
	}
	limit := streamStallTimeout
	if buffering {
		limit = streamBufferStallTimeout
	}
	if !stillSince.IsZero() && now.Sub(stillSince) > limit {
		return fmt.Sprintf("画面停住 %d 秒", int(limit/time.Second))
	}
	return ""
}

// wallStalled 报告这一格是不是在缓冲：有画面、在播，但时间轴停住了。
//
// 判据和播放页的 bufferingPill 同源：不信 VideoPlayer.Buffering()（直播 HLS
// 上它会永久停在 true），看时间轴有没有动。
func wallStalled(ready, playing bool, since, now time.Time) bool {
	return ready && playing && !since.IsZero() && now.Sub(since) > stalledThreshold
}

// watchTick 驱动墙上所有非 media 持有的会话：首帧预算、断流、重试。
//
// active 若由 a.media 持有，不在这里驱动——playerMedia 自己的心跳管它。
func (a *App) watchTick(now time.Time) {
	if len(a.watch.sessions) == 0 {
		return
	}
	for _, s := range a.watch.sessions {
		// stalled 是每帧观测量，焦点格也要算：它被用来画墙格的「缓冲中…」。
		//
		// 观测量必须跟着一起更新。以前只算不更新：stillSince 由
		// watchDeadReason 推进，而它只跑在非焦点路径上，于是焦点格出图
		// 1.5 秒之后 s.stalled 永久为真——那一格永远挂着「缓冲中…」，
		// 即使画面在正常走。
		//
		// 这里只做观测，不做判定动作（重连/重开仍然只由下面那条非焦点路径
		// 负责），所以不构成第二套看门狗。
		if s.player != nil {
			observeWallStall(s.player, &s.lastPos, &s.stillSince, now)
			s.stalled = wallStalled(s.player.Ready(), s.player.Playing(), s.stillSince, now)
		}
		// 焦点由媒体层驱动（播放页的首帧/断流/换地址在 trackFirstFrame，
		// 后台收听的音频时钟在 trackBackground）。这里再管一遍就是第二套
		// 看门狗：同一条断流会被两边各重连一次。
		//
		// **但媒体层只在「有一轮取流在跑」时才算数**：mediaTick 在
		// eng()==nil 时直接返回，trackFirstFrame 也一样。于是「焦点会话
		// 还没有引擎、loading 为真、媒体层又没有活轮次（media.ctx 为 nil）」
		// 这一段两边都不管：墙因为它是焦点跳过，媒体层因为没有引擎跳过。
		//
		// 这是可达的：墙上某一格正在取流（openNative 用 context.Background，
		// 没有超时），用户点它进播放页——ensureFocusMedia 见 s.loading 就
		// 早早返回，不接这一路。那一下挂住，播放页就永久停在「正在拉取直播
		// 流…」，而那个 spinner 没有重试按钮，用户没有出路。
		//
		// 所以焦点会话在**没有活轮次**时交给墙层看门狗，有轮次时仍然让媒体层。
		if s == a.focus && a.media.ctx != nil {
			continue
		}
		// 墙看不见（在播放页上 / 最小化）时，墙格的 Video 不在屏上、没人
		// 请求帧：新开的引擎等不到 Ready，停住的流也不会自己恢复。隐藏
		// 期间不判首帧超时和断流，也不重开；回到墙上时 watchShow 重新
		// 起算计时与退避。
		if !a.watch.hiddenSince.IsZero() && s != a.focus {
			continue
		}
		a.forwardWallMpv(s)
		if s.player == nil {
			if s.loading {
				if !s.openedAt.IsZero() && now.Sub(s.openedAt) > firstFrameBudget {
					a.watchFail(s, "first-frame", "首帧超时", nil)
				}
				continue
			}
			if s.offline {
				// 蹲开播：只问平台「开没开播」，不取流、不碰画面。
				//
				// 不在墙上就完全不探测——看不见的格子开没开播没有意义，
				// 用户回到墙上时 watchShow 会把退避清零，立刻探一次。
				if !a.wallOnScreen() {
					continue
				}
				if !s.retryAt.IsZero() && now.Before(s.retryAt) {
					continue
				}
				a.watchProbe(s, now)
				continue
			}
			if !s.retryAt.IsZero() && now.Before(s.retryAt) {
				continue
			}
			a.watchOpenSession(s)
			continue
		}
		if s.player.Ready() {
			a.watchFirstFrame(s)
		}
		if err := s.player.Err(); err != nil {
			a.watchEnded(s, "播放器报错："+err.Error())
			continue
		}
		if why := watchDeadReason(
			s.player.Ready(), s.player.Playing(), s.player.Buffering(), s.player.Ended(),
			s.stillSince, now,
		); why != "" {
			a.watchEnded(s, why)
			continue
		}
		// 引擎构建成功不等于出图：libmpv 收到 loadfile 就返回，一条死地址
		// 可以一直停在 Loading、不报错也不结束。watchDeadReason 对 !Ready
		// 是刻意放过的（慢启动不判死），所以这里必须有首帧预算兜底，和
		// 播放页的 needFirstFrameTimeout 对齐。暂停中的格子不算——用户
		// 主动停着，恢复播放那一拍再继续计时。
		if !s.player.Ready() && s.player.Playing() &&
			!s.openedAt.IsZero() && now.Sub(s.openedAt) >= firstFrameBudget {
			a.watchFirstFrameLost(s)
		}
	}
}

// forwardWallMpv 把非焦点墙格的 mpv error/fatal 转进日志。
//
// 焦点那一路由 playerMedia.trackContinuity 完整转发；墙上其余十几路以前
// 一条都不进——「这一格花屏/黑」最需要的第一手信息恰好全丢了。
// 只转 error/fatal，且每条引擎最多 50 条，避免一次故障把日志刷满。
func (a *App) forwardWallMpv(s *roomSession) {
	if s == nil || s.player == nil {
		return
	}
	e := playbackEngineOf(s.player)
	if e == nil {
		return
	}
	if s.mpvFor != s.player {
		s.mpvFor = s.player
		s.mpvSeq = 0
		s.mpvCount = 0
	}
	d := e.Debug()
	if n := len(d.Log); n == 0 || d.Log[n-1].Seq <= s.mpvSeq {
		return
	}
	for _, l := range d.Log {
		if l.Seq <= s.mpvSeq {
			continue
		}
		s.mpvSeq = l.Seq
		if l.Level != "error" && l.Level != "fatal" {
			continue
		}
		if s.mpvCount >= 50 {
			continue
		}
		s.mpvCount++
		s.eventError().Str(diag.Event, diag.EvMpv).Str(diag.Module, l.Prefix).
			Str("mpv_level", l.Level).Str(diag.Text, l.Text).
			Str("mpv_at", l.At.Format(time.RFC3339Nano)).
			Msg("墙格 mpv 日志")
	}
}

// watchEnded 是墙的「这一路自己停了」：先问平台，还在播就整路重建。
//
// why 是这一路的实际死因（时间轴停住 / 播放器结束 / 报错），只用于日志和
// 重连原因——平台确认还在播时，用户看到的仍是「正在重连」，而不是故障。
func (a *App) watchEnded(s *roomSession, why string) {
	a.confirmEnded(s, why, a.watchRestart)
}

// confirmEnded 先问平台：真下播就落未开播，还在播才交给 onLive。
//
// 墙和播放页共用这一段。判据只有一份——「判死之后先去问平台」这件事不能
// 各写一遍：墙上写了、播放页忘了，就是下播的房间在播放页里被无休止重取。
// 两边的差别只在「还在播怎么办」：墙整路重建（引擎也丢了），播放页热切换
// （换一份地址，画面不断）。
func (a *App) confirmEnded(s *roomSession, why string, onLive func(*roomSession, string)) {
	if s == nil || s.checking || s.player == nil {
		return
	}
	s.checking = true
	prov := s.prov
	if prov == nil {
		// 会话可能来自没走过 watchOpenSession 的交接路径：别让 nil 静默
		// 变成「平台说还在播」，那会把真下播的一格送进无谓的重连。
		prov, _ = providerFor(live.Platform(s.room.Platform))
	}
	roomID, win, seq := s.room.RoomID, a.Win, s.seq
	go func() {
		liveNow := true
		result := "unknown"
		var probeErr error
		var fresh live.Room
		gotRoom := false
		if ri, ok := prov.(live.RoomInfoer); ok {
			result = "live"
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			room, err := ri.RoomInfo(ctx, roomID)
			cancel()
			probeErr = err
			if err != nil {
				result = "error"
			} else {
				fresh, gotRoom = room, true
				liveNow = room.Live
				if !room.Live {
					result = "offline"
				}
			}
		}
		a.scheduleOnMain(win, func() {
			// 这个结论是替某一轮问的：那一轮已经被用户重新加载换掉时，
			// 「没开播」照着执行就是把刚起的引擎连同画面一起收掉。
			if a.watch.sessions[s.key] != s || s.seq != seq {
				return
			}
			s.checking = false
			// 元数据先落地：这一轮平台确实回了房间信息（背景图、封面都在里面），
			// 而重连之后画的就是新的一份。
			if gotRoom {
				a.applyRoomMeta(streamerFromRoomInfo(fresh))
			}
			// 平台确认是判死链的一步；以前 err 被吞掉，查询失败会被当成
			// 「还在播」，日志里却没有任何痕迹。
			s.event().Str(diag.Event, diag.EvWallProbe).
				Str(diag.Stage, "ended").Str(diag.Result, result).
				Dict(diag.ErrField, diag.Err(probeErr)).Msg("平台确认")
			if !liveNow {
				a.watchOffline(s)
				return
			}
			// 真断了就用房间记录里的线路重开，退避由 watchRestart 管。
			// 不在这里轮换线路：换线等于整路重建，一次抖动会被放大成
			// 一次完整重开——播放页同一条回路已经在 c4d6b93 删掉。
			onLive(s, why)
		})
	}()
}

func (a *App) watchRestart(s *roomSession, reason string) {
	if s == nil {
		return
	}
	s.dropEngine()
	s.loading = false
	s.firstFrame = false
	s.failures++
	s.restarts++
	s.retryAt = time.Now().Add(watchBackoff(s.failures))
	// **不要**把 reason 写进 s.err：它是排障用的内部原因（「首帧超时」
	// 「地址到期」「user-reload」），而 watchState 会把 s.err 原样画到格子
	// 上。用户看到的是"地址到期"四个字，实际那是正常续期，读起来像故障。
	// 重连期间格子上该显示的是"正在重连"，reason 只进日志。
	s.err = ""
	s.reconnecting = true
	// 首发帧时刻是可选字段：没出过首帧的那一轮不写 since_frame_ms，
	// 和原来的 args 拼接同一个条件。
	e := s.event().Str(diag.Event, diag.EvWallRestart).Str(diag.Cause, reason).
		Str("name", s.room.Name).Int("attempt", s.restarts).
		Int("failures", s.failures).
		Int64(diag.RetryMS, time.Until(s.retryAt).Milliseconds())
	if !s.firstFrameAt.IsZero() {
		e = e.Int64(diag.SinceFrameMS, time.Since(s.firstFrameAt).Milliseconds())
	}
	e.Msg("墙格重连")
	a.invalidateWindows()
}

// watchTileDead 报告这一格是不是已知没有声音：没有引擎、没在取流，而且
// 已经落了失败或未开播的终态。点它只该重试，不该抢焦点。
//
// 「抢了会先亮绿点、展开岛，等这一路再失败又一起收掉——一次没有意义的
// 闪动，还会把原来的声音焦点弄丢。」这条判据同时被 watchActivate 和
// watchOpenPlayer 用，两处各写一遍迟早会漂。
func (a *App) watchTileDead(key string) bool {
	s := a.watch.sessions[key]
	return s != nil && s.dead()
}

// watchActivate 是墙上「在墙上听」：切声音焦点，不跳路由。单击格子走的也是它。
//
// 焦点只有一个写者——setFocus。这里只负责两件本地判断：已经是焦点的
// 格点一下是重试；已知没有声音的格不抢焦点，只重试。
func (a *App) watchActivate(room Streamer) {
	key := watchKey(room)
	if key == "" {
		return
	}
	s := a.watch.sessions[key]
	if a.focusKey() == key {
		// 已经是焦点：失败/未开播的一格点一下就是重试。
		if s != nil && s.player == nil && !s.loading {
			a.watchReload(room)
		}
		return
	}
	// 已知没有声音（离线 / 取流失败，也没有引擎在跑）：只重试，不抢焦点。
	if a.watchTileDead(key) {
		a.watchReload(room)
		return
	}
	if s == nil {
		s = a.sessionFor(key, room)
	}
	a.setFocus(s, intentListen)
	if s.player == nil {
		a.watchOpenSession(s)
	}
	a.invalidateWindows()
}

// watchOpenPlayer 从墙上打开某一间：双击格子和控制条上的「放大观测」都走这里。
//
// 在播 / 在载的一格先切焦点（同一个引擎接进播放页，不重取流）；死格先
// 重试一轮，播放页自己画错误层。目标永远是这一间，不是墙上原来的 active。
func (a *App) watchOpenPlayer(room Streamer) {
	if watchKey(room) == "" {
		return
	}
	if a.watchTileDead(watchKey(room)) {
		a.watchReload(room)
	} else {
		a.watchActivate(room)
	}
	a.openRoom(room)
}

// watchAdd 收一间进观测墙；上限 watch.MaxRooms，重复不收。
func (a *App) watchAdd(room Streamer) bool {
	if room.Platform == "" || room.RoomID == "" {
		return false
	}
	if len(a.ensureWatchRooms().Peek()) >= watch.MaxRooms {
		// 这里的调用方是首页卡片右键与关注页行菜单，都不在播放页；提示
		// 必须走常驻外壳的 toast。notifyPlayback 只画在播放页的 noticePill
		// 上，用在这里等于什么都没发生。
		a.toastTone(fmt.Sprintf("观测墙最多 %d 间", watch.MaxRooms), toastInfo)
		return false
	}
	key := watchKey(room)
	for _, s := range a.ensureWatchRooms().Peek() {
		if watchKey(s) == key {
			// 重复加入不报错，但要说一声——否则右键菜单点了没反应。
			a.toastTone("该直播间已在观测墙里", toastInfo)
			return false
		}
	}
	a.setWatchRooms(append(a.ensureWatchRooms().Peek(), room))
	// 两个入口（首页卡片右键、关注页行菜单）都不在墙上，墙出现不了；
	// 不加这条提示，用户不知道到底加没加进去。
	a.toastTone(fmt.Sprintf("已加入观测墙：%s", room.Name), toastSuccess)
	a.markDirty()
	a.invalidateWindows()
	return true
}

// watchSwap 交换两格的位置：拖拽是「把这一格换到那一格」，不重排整面墙。
// active 跟房间身份走，不跟格子序号走。
func (a *App) watchSwap(dragKey, targetKey string) {
	if dragKey == targetKey {
		return
	}
	from, to := -1, -1
	for i, s := range a.ensureWatchRooms().Peek() {
		switch watchKey(s) {
		case dragKey:
			from = i
		case targetKey:
			to = i
		}
	}
	if from < 0 || to < 0 || from == to {
		return
	}
	// 必须新分配：拖拽的落点是在 watchWall 构建这一格时同步处理的，而 watchWall
	// 开头把 a.WatchRooms 的切片头拷给了 rooms，正按同一底层数组遍历。原地交换
	// 会让本轮循环剩下的格子按换过位的数组继续建——同一间房在这一帧里画两格，
	// 各自的播放器还会画到错格。watchRemove 里是同一个理由。
	out := make([]Streamer, len(a.ensureWatchRooms().Peek()))
	copy(out, a.ensureWatchRooms().Peek())
	out[from], out[to] = out[to], out[from]
	a.setWatchRooms(out)
	a.markDirty()
	a.invalidateWindows()
}

// watchRemove 移出一间；如果它是焦点，声音一起停。墙不再显示它，会话也不该留。
func (a *App) watchRemove(room Streamer) {
	key := watchKey(room)
	// 必须新分配：点「移出观测」是在 watchWall 构建这一格时同步跑的，而
	// watchWall 开头把 a.WatchRooms 的切片头拷给了 rooms。用 [:0] 原地压缩
	// 会改写它正在遍历的底层数组——余下的循环按左移过的房间继续建格，
	// 同一间房在这一帧里画两格，被删的后一位被跳过。
	out := make([]Streamer, 0, len(a.ensureWatchRooms().Peek()))
	for _, s := range a.ensureWatchRooms().Peek() {
		if watchKey(s) != key {
			out = append(out, s)
		}
	}
	a.setWatchRooms(out)
	if a.focusKey() == key {
		// 移出墙之后 endSessionFocus 会按"不在墙上"关掉它；closeFocus 同时
		// 清焦点、让岛回时钟。
		a.closeFocus()
	}
	if s := a.watch.sessions[key]; s != nil {
		a.closeSession(s, "removed")
	}
	a.markDirty()
	a.invalidateWindows()
}

// observeWallStall 推进墙格「缓冲中…」的观测点。
//
// 它是 lastPos / stillSince 唯一的写者：watchDeadReason 只读这对观测点。
// 焦点那一格的断流判定归媒体层（trackFirstFrame），这里补的只是画格子用的
// lastPos / stillSince，不算第二套看门狗。
func observeWallStall(p *ui.VideoPlayer, lastPos *time.Duration, stillSince *time.Time, now time.Time) {
	if p == nil {
		return
	}
	if !p.Ready() || !p.Playing() {
		*stillSince = now
		return
	}
	// 起点必须在第一次观测时建立：时间轴一直停在 0（图片流、刚接管的
	// 静音预览）时 pos 永远等于 lastPos，靠 pos 变化建不了起点，那一格
	// 就永远不会被判成缓冲。
	if stillSince.IsZero() {
		*lastPos, *stillSince = p.Position(), now
		return
	}
	if pos := p.Position(); pos != *lastPos {
		*lastPos, *stillSince = pos, now
	}
}
