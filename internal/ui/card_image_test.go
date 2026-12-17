package ui

import (
	"image"
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"alive/internal/images"
	"alive/internal/theme"
)

// 封面取到图之后必须真的画在卡片上：注入一张纯红图，量封面区的像素。
// 这条守的是「加载层换掉之后，调用点还接着线」——接线断了会退回占位，
// 三个取样点都是卡片底色。
func TestCardDrawsLoadedCover(t *testing.T) {
	applyPalette(t, "tech-day")

	red := image.NewRGBA(image.Rect(0, 0, 16, 9))
	for y := 0; y < 9; y++ {
		for x := 0; x < 16; x++ {
			red.SetRGBA(x, y, color.RGBA{R: 220, G: 20, B: 20, A: 255})
		}
	}
	images.SetLoaderForTest(func(string, ...netimage.Options) (ui.ImageSource, error) {
		return ui.NewBitmap(red), nil
	})
	t.Cleanup(func() {
		images.SetLoaderForTest(nil)
		images.DisableNetworkForTest()
	})

	room := Streamer{
		Platform: "bilibili", RoomID: "42", Name: "甲", Title: "标题",
		CoverURL: "https://example.invalid/cover.jpg", Live: true,
	}
	tt := ui.NewTester(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.BgPrimary), s.Padding(20)).Children(func() {
			Card(room, 280, func() bool { return false }, func() {}, func() {}, func() {})
		})
	}, 400, 300)
	tt.Frame()

	for _, y := range []int{60, 100, 140} {
		r, g, b := pixelAt(tt.Image(), 160, y)
		if r < 150 || g > 90 || b > 90 {
			t.Fatalf("封面区未画出注入的图：点 (160,%d) = (%d,%d,%d)", y, r, g, b)
		}
	}
}
