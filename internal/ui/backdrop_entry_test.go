package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"alive/internal/live"
)

// 黑边模糊底：从哪进播放页，铺的都必须是同一张图。
//
// 报障是「从观测墙点进直播间，模糊背景好像永远不会变」。根因不在渲染，
// 在两个入口喂进来的房间记录不一样：首页卡片带着主播背景图，关注行和
// state.json 里的观测墙只有封面，而会话是**先建先冻结**的——墙上那一格
// 一建，这一间的元数据就定死，之后点进播放页还是那份贫瘠的记录。
//
// 这组判据量的是像素：底图换成纯红（主播背景图）/ 纯绿（封面），
// 量黑边区的颜色就知道用的是哪一张。
//
// 夹具为什么开 ReduceMotion：判据只读一帧的最终像素，不验过渡；而播放页每帧
// 都要重算整窗那层 Blur(35) 的底，Tester 每次 settle 最多画二十帧——-race 下
// 这三条因此占掉整个包 83% 的时间（156s）。开 ReduceMotion 后视图不再每帧
// 请求重画，settle 一两帧就停：同样 1280×800、同样的红/绿结论，-race 6s。

// backdropImages 把底图取用换成本地两张纯色图，并记下问过哪些 URL。
type backdropImages struct {
	red, green ui.ImageSource
	asked      []string
}

func installBackdropImages(t *testing.T, bgURL, coverURL string) *backdropImages {
	t.Helper()
	solid := func(c color.RGBA) ui.ImageSource {
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
		}
		return ui.NewBitmap(img)
	}
	bi := &backdropImages{
		red:   solid(color.RGBA{R: 255, A: 255}),
		green: solid(color.RGBA{G: 255, A: 255}),
	}
	old := backdropSource
	backdropSource = func(url string, _ float32) ui.Reader[ui.ImageSource] {
		bi.asked = append(bi.asked, url)
		switch url {
		case bgURL:
			return fixedSource{src: bi.red}
		case coverURL:
			return fixedSource{src: bi.green}
		}
		return nil
	}
	t.Cleanup(func() { backdropSource = old })
	return bi
}

// probeLetterbox 返回上黑边中心那一点的颜色。舞台不是 16:9，视频是 16:9，
// 所以上下一定有黑边；y=72 落在里面（1280×800 实测底图从 y=39 起铺满舞台）。
func probeLetterbox(t *testing.T, tt *ui.Tester) (uint8, uint8, uint8) {
	t.Helper()
	src := tt.Image()
	w := src.Bounds().Dx()
	return pixelAt(src, w/2, 72)
}

// playingSessionApp 造一屏「正在播的播放页」，焦点房间由调用方给。
//
// 不换配色：判据是纯色底图的红/绿谁大，中间只隔一层固定的
// MediaBackdropScrim（常量 rgba(0,0,0,.5)），跟调色板无关。原先这里
// theme.Apply("tech-day") 又把 tech-day 当 cleanup 按了一遍，等于把全局配色
// 留在 tech-day（默认是 inkwhite-night）——mygo AGENTS 的「what one leaves
// behind fails it, not the tests after it」。
func playingSessionApp(t *testing.T, room Streamer) *App {
	t.Helper()
	a := newApp()
	a.setPlatform(room.Platform)
	p, err := ui.NewVideoPlayer(&endlessDecoder{})
	if err != nil {
		t.Fatalf("造播放器失败：%v", err)
	}
	t.Cleanup(p.Close)
	s := a.sessionFor(watchKey(room), room)
	s.attachPlayer(p)
	s.playing, s.firstFrame = true, true
	a.focus = s
	a.playerReturnRoute, a.playerReturnSection = routeHome, 0
	a.Router.Push(routePlayer)
	return a
}

const (
	probeBG    = "https://example.invalid/bg.jpg"
	probeCover = "https://example.invalid/cover.jpg"
)

// 三条入口，一张底。
func TestBackdropIsTheSameWhicheverWayYouEnter(t *testing.T) {
	card := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true,
		CoverURL:    probeCover,
		BackdropURL: probeBG,
	}

	// 关注行还原出来的记录：只有关注记录里存得下的字段。
	fromFollow := followStreamer(FollowRecord{
		Platform: card.Platform, RoomID: card.RoomID, Name: card.Name,
		Title: card.Title, CoverURL: card.CoverURL, BackdropURL: card.BackdropURL,
	})
	// 观测墙落盘再读回来。
	fromWall := (&App{}).watchRecordOf(card).streamer()

	cases := []struct {
		name string
		room Streamer
	}{
		{"首页卡片", card},
		{"关注行", fromFollow},
		{"观测墙（重启后）", fromWall},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			installBackdropImages(t, probeBG, probeCover)
			a := playingSessionApp(t, c.room)
			tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			tt.Frame()

			r, g, _ := probeLetterbox(t, tt)
			if r <= g {
				t.Errorf("%s：黑边底是封面（绿），应当和别的入口一样用主播背景图（红）——"+
					"像素 (%d,%d)", c.name, r, g)
			}
		})
	}
}

// 从墙上点开之后，起播那一轮才拿到背景图：黑边底要跟着换过去。
//
// 这是用户的真实处境——目录接口不下发背景图，第一次起播之前手里只有封面。
// 所以「从墙上进去模糊底永远是封面」不需要重启、不需要老数据，第一次点开
// 就是。
func TestBackdropSwitchesOnceStartupBringsIt(t *testing.T) {
	installBackdropImages(t, probeBG, probeCover)

	// 墙上那一格：目录给的数据，只有封面。
	wall := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true,
		CoverURL: probeCover,
	}
	a := playingSessionApp(t, wall)
	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	r, g, _ := probeLetterbox(t, tt)
	if r > g {
		t.Fatalf("前提不成立：起播前应当是封面（绿），实际像素 (%d,%d)", r, g)
	}

	// 起播那一轮回来了背景图。
	a.applyRoomMeta(streamerFromStream(a.focusKey(), live.Stream{
		RoomID:     wall.RoomID,
		Platform:   live.Bilibili,
		Title:      wall.Title,
		Nickname:   wall.Name,
		Live:       true,
		Background: probeBG,
	}))
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	r, g, _ = probeLetterbox(t, tt)
	if r <= g {
		t.Errorf("起播拿到背景图之后，黑边底还是封面（绿）：像素 (%d,%d)", r, g)
	}
}

// 会话先由一份贫瘠的记录建起来（墙上那一格），后来用户从首页卡片点开同一间：
// 底图必须补上，不许停在封面。
func TestWallSessionPicksUpBackdropWhenOpenedFromACard(t *testing.T) {
	card := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题", Live: true,
		CoverURL:    probeCover,
		BackdropURL: probeBG,
	}
	installBackdropImages(t, probeBG, probeCover)

	a := newApp()
	a.setPlatform(card.Platform)
	// 墙上那一格：restart 之后 state.json 里只有封面（老版本写下的记录）。
	wall := (&App{}).watchRecordOf(Streamer{
		Platform: card.Platform, RoomID: card.RoomID, Name: card.Name,
		Title: card.Title, CoverURL: probeCover,
	}).streamer()
	a.setWatchRooms([]Streamer{wall})
	s := a.sessionFor(watchKey(wall), wall)
	p, err := ui.NewVideoPlayer(&endlessDecoder{})
	if err != nil {
		t.Fatalf("造播放器失败：%v", err)
	}
	t.Cleanup(p.Close)
	s.attachPlayer(p)
	s.playing, s.firstFrame = true, true

	// 用户从首页卡片点开同一间。
	a.openRoom(card)

	tt := ui.NewTesterWith(a.Shell, 1280, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	r, g, _ := probeLetterbox(t, tt)
	if r <= g {
		t.Errorf("从卡片点开墙上已有的那一间，底图仍是封面（绿）：像素 (%d,%d)", r, g)
	}
}
