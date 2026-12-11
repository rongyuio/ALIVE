package playback

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/plugins/video"
)

// fakePlayer 只够 Open 的失败分支走到：找库、建播放器、loadfile 前两步全由
// 注入点替掉，不需要 libmpv。
type fakePlayer struct {
	done    chan struct{}
	loadErr error
	closed  bool
}

func (p *fakePlayer) SetInvalidate(func())          {}
func (p *fakePlayer) Frame() (*video.Frame, uint64) { return nil, 0 }
func (p *fakePlayer) Size() (int, int)              { return 0, 0 }
func (p *fakePlayer) State() video.State            { return video.State{} }
func (p *fakePlayer) Play() error                   { return nil }
func (p *fakePlayer) Pause() error                  { return nil }
func (p *fakePlayer) Load(string) error             { return p.loadErr }
func (p *fakePlayer) SetRate(float64) error         { return nil }
func (p *fakePlayer) SetOption(string, string) error {
	return nil
}
func (p *fakePlayer) SetVolume(float64) error { return nil }
func (p *fakePlayer) SetMuted(bool) error     { return nil }
func (p *fakePlayer) SetPresentSize(int, int) {}
func (p *fakePlayer) Close() {
	p.closed = true
	close(p.done)
}
func (p *fakePlayer) Done() <-chan struct{} { return p.done }

// Open 失败的那一路也必须把「空闲」通知出去。
//
// 它是 memtrim 唯一的触发点：失败分支在 inflight 还挂着 1 的时候就 release，
// 旧版在这里判定归零，于是那一次通知永远不发——一次失败的起播之后整个进程
// 再也不回收内存。
func TestOpenFailureNotifiesIdle(t *testing.T) {
	savedLive, savedIn := liveEngine.Load(), inflight.Load()
	savedFind, savedOpen := findLibrary, openPlayer
	destroyMu.Lock()
	savedDestroy := destroyCh
	destroyCh = map[uint64]<-chan struct{}{}
	destroyMu.Unlock()
	defer func() {
		liveEngine.Store(savedLive)
		inflight.Store(savedIn)
		findLibrary, openPlayer = savedFind, savedOpen
		destroyMu.Lock()
		destroyCh = savedDestroy
		destroyMu.Unlock()
		SetIdleHook(nil)
	}()
	liveEngine.Store(0)
	inflight.Store(0)

	calls := 0
	SetIdleHook(func() { calls++ })

	findLibrary = func() (string, error) { return "libmpv-2.dll", nil }
	openPlayer = func(video.Options) (player, error) {
		return &fakePlayer{done: make(chan struct{}), loadErr: errors.New("拒绝")}, nil
	}

	_, err := Open(context.Background(), "https://example.com/live.m3u8", Options{})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("loadfile 失败应报 ErrUnsupported，得到 %v", err)
	}
	if calls != 1 {
		t.Fatalf("失败的 Open 归零后应通知空闲一次，得到 %d", calls)
	}
	if !Idle() {
		t.Fatalf("失败的 Open 之后计数没有归零：live=%d inflight=%d", liveEngine.Load(), inflight.Load())
	}
}
