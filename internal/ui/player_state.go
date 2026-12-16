package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 播放页的状态层。
//
// 1.0 的视图只建一次：视图体里读过的字段，之后变了也不会重画。播放页上
// 要跟着变的东西又特别多——播放器换了一个、首帧到了、窗口改了大小、音量
// 被键盘改了——所以这里给界面一份显式的「每帧投影」：每帧（tickShell）
// 从当前状态写一次信号，值没变就不唤醒谁（Signal 同值不广播）。
//
// 这不是缓存，也不是第二份真相：普通字段仍是唯一的真相，信号只保证
// 「界面看到的那一份」一帧之内是对的。

// stageNow 是舞台这一屏要画的东西，全部可比较：字段变一次，舞台重建一次。
//
// cover 与 backdrop 是**地址**而不是图：图要按窗口宽取一档解码尺寸，那属于
// 画的时候的事（见 stageFrame）。
type stageNow struct {
	player   *ui.VideoPlayer
	owns     bool // 这一帧画面归舞台画（见 surface.go 的 videoOwnerOf）
	ready    bool
	cover    string
	backdrop string
	winW     float32
}

type playerSignals struct {
	stage      *ui.Signal[stageNow]
	stageState *ui.Signal[stageState]
	chrome     *ui.Signal[bool]
	playing    *ui.Signal[bool]
	volume     *ui.Signal[float32]
	quality    *ui.Signal[string]
	line       *ui.Signal[string]
	qOpts      *ui.Signal[string]
	lOpts      *ui.Signal[string]
	winFull    *ui.Signal[bool]
	sysFull    *ui.Signal[bool]
	danmuOn    *ui.Signal[bool]
	danmuSeq   *ui.Signal[int]
	mini       *ui.Signal[bool]
	notice     *ui.Signal[string]
	noticeOn   *ui.Signal[bool]
	buffering  *ui.Signal[bool]
}

// pl 拿到这一屏的信号，第一次调用时建齐。
//
// 建在 App 上而不是视图里：状态信号要跨帧、跨重建活着，而且 publish 跑在
// 帧循环里（那时视图体早就不跑了）。
func (a *App) pl() *playerSignals {
	p := &a.pstate
	if p.stage != nil {
		return p
	}
	p.stage = ui.NewSignal(stageNow{})
	p.stageState = ui.NewSignal(stageLive)
	p.chrome = ui.NewSignal(false)
	p.playing = ui.NewSignal(false)
	p.volume = ui.NewSignal(float32(0))
	p.quality = ui.NewSignal("")
	p.line = ui.NewSignal("")
	p.qOpts = ui.NewSignal("")
	p.lOpts = ui.NewSignal("")
	p.winFull = ui.NewSignal(false)
	p.sysFull = ui.NewSignal(false)
	p.danmuOn = ui.NewSignal(false)
	p.danmuSeq = ui.NewSignal(0)
	p.mini = ui.NewSignal(false)
	p.notice = ui.NewSignal("")
	p.noticeOn = ui.NewSignal(false)
	p.buffering = ui.NewSignal(false)
	return p
}

// publishPlayerState 把这一帧的播放页状态写进信号。
//
// 由 tickShell 每帧调一次：那里是外壳的帧循环，播放页在不在都一样——
// 不在的时候写一遍是几十次等值比较，换来的是「进来就是对的」。
func (a *App) publishPlayerState() {
	p := a.pl()
	m := &a.media
	eng := m.eng()
	p.stage.Set(a.stageNowOf(eng))
	p.stageState.Set(a.stageStateNow())
	p.chrome.Set(a.chrome.Hidden)
	p.playing.Set(a.focusPlaying())
	p.volume.Set(a.focusVolume())
	key := a.choiceKey()
	p.quality.Set(a.qualityFor(key))
	p.line.Set(a.lineFor(key))
	p.qOpts.Set(optKey(a.qualityOptions()))
	p.lOpts.Set(optKey(a.lineOptions()))
	p.winFull.Set(a.WinFull)
	p.sysFull.Set(a.winFullscreen)
	p.danmuOn.Set(a.DanmuOn)
	p.mini.Set(a.miniOpen())
	p.buffering.Set(eng != nil && !m.isLoading() && m.bufferingNow)
	// noticeActive 会顺手清掉过期的那一条，一帧只能问一次。
	notice := m.noticeActive(a.now())
	p.noticeOn.Set(notice)
	if notice {
		p.notice.Set(m.notice)
	}
}

// stageNowOf 求这一帧舞台的状态。
//
// 宽度按**窗口**算，不按元素算：同一个地址 + 同一个宽度才是同一个缓存键，
// 换尺寸前后拿到的才是同一张图。
func (a *App) stageNowOf(eng *ui.VideoPlayer) stageNow {
	room := a.current()
	n := stageNow{
		player:   eng,
		owns:     a.videoOwnerOf(a.focusKey()) == videoStage,
		ready:    eng != nil && eng.Ready(),
		cover:    room.CoverURL,
		backdrop: room.BackdropURL,
		winW:     ui.Current().Size().Peek().Width,
	}
	if n.backdrop == "" {
		n.backdrop = n.cover
	}
	return n
}

// optKey 把一列选项压成一个可比较的字符串：信号只认可比较的键。
//
// 选项来自平台返回值，整列换掉时才变一次；"\x00" 不会出现在档位名里。
func optKey(opts []string) string { return strings.Join(opts, "\x00") }

// optList 是 optKey 的逆运算：空串就是「没有选项」。
func optList(key string) []string {
	if key == "" {
		return nil
	}
	return strings.Split(key, "\x00")
}
