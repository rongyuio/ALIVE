package ui

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// redDecoder 每一帧都是纯红：格子里画的是视频还是封面占位，量中心像素就分得开。
type redDecoder struct{}

func (redDecoder) Next() (ui.VideoFrame, error) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 9))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+3] = 255, 255
	}
	return ui.VideoFrame{Image: img, Duration: 100 * time.Millisecond}, nil
}

func (redDecoder) Rewind() error { return nil }

// 从观测墙进直播间（未开播）再回来，墙上其它格子的画面必须还在画。
//
// 画面层（DynamicOn）只跟着会话状态代次换代，而画面归谁画（videoOwnerOf）
// 是路由/焦点/全尺寸推出来的普通函数：进播放页一带起状态变化，格子算出的
// 键成了「不归格子」，回墙时没人换代，全墙就停在离开前算好的那一份——没有
// ui.Video，只剩封面，看着像全冻住。同时 watchShow 以前挂在 0.x 每帧重建的
// 墙视图里，1.0 视图只建一次，回墙时 hiddenSince 没人清，离线格不再重探。
func TestWallKeepsDrawingTilesAfterReturningFromPlayer(t *testing.T) {
	live := Streamer{Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true}
	dead := Streamer{Platform: "bilibili", RoomID: "43", Name: "乙", Title: "标题2"}

	a := newApp()
	a.setPlatform(live.Platform)
	a.setFollowsSection(followsSectionWatch)
	a.Router = ui.NewRouter(routeFollows)
	a.setWatchRooms([]Streamer{live, dead})

	p, err := ui.NewVideoPlayer(&redDecoder{})
	if err != nil {
		t.Fatalf("造播放器失败：%v", err)
	}
	t.Cleanup(p.Close)
	s := a.sessionFor(watchKey(live), live)
	s.attachPlayer(p)
	s.playing, s.firstFrame = true, true
	sd := a.sessionFor(watchKey(dead), dead)

	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()

	red := func() bool {
		r, ok := tt.Find("观测:B站 甲 42")
		if !ok {
			t.Fatal("找不到墙格")
		}
		rr, gg, bb := pixelAt(tt.Image(), int(r.X+r.W/2), int(r.Y+r.H/2))
		return rr > 200 && gg < 60 && bb < 60
	}
	if !red() {
		t.Fatal("前提：进播放页之前墙格没在画视频")
	}

	a.openRoom(dead)
	sd.loading = true
	for range 3 {
		tt.Frame()
	}
	// 真实取流失败落到未开播：这会让墙的会话状态代次换代，格子趁墙隐藏时
	// 把画面层重建成「画面不归格子」的那一份。
	sd.loading, sd.offline = false, true
	for range 3 {
		tt.Frame()
	}
	if a.Router.Path() != routePlayer {
		t.Fatalf("前提：应当进了播放页，在 %s", a.Router.Path())
	}
	a.collapsePlayer()
	for range 3 {
		tt.Frame()
	}
	if a.Router.Path() != routeFollows || !a.onWatchWall() {
		t.Fatalf("前提：应当回到观测墙，在 %s", a.Router.Path())
	}
	if !a.wallOnScreen() {
		t.Fatal("回墙后墙仍被当成隐藏：离线格不会重探、墙的每帧同步没恢复")
	}
	if !red() {
		t.Fatal("回墙后墙格没在画视频：画面层停在离开播放页前算好的键上")
	}
}
