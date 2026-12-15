package images

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

func TestBucket(t *testing.T) {
	old := scale
	t.Cleanup(func() { scale = old })

	scale = 1
	cases := []struct {
		dip  float32
		want int
	}{
		{0, 0},
		{-10, 0},
		{1, 64},
		{64, 64},
		{65, 128},
		{220, 256},
	}
	for _, c := range cases {
		if got := bucket(c.dip); got != c.want {
			t.Errorf("bucket(%v) = %d, want %d", c.dip, got, c.want)
		}
	}

	scale = 1.5
	if got := bucket(100); got != 192 { // 150 → 192
		t.Errorf("bucket at 1.5x = %d, want 192", got)
	}
}

func TestNormalizeURL(t *testing.T) {
	cases := []struct {
		in   string
		px   int
		want string
	}{
		{
			"https://i0.hdslb.com/bfs/face/abc@112w_112h.webp",
			128,
			"https://i0.hdslb.com/bfs/face/abc@128w.jpg",
		},
		{
			"https://i0.hdslb.com/bfs/face/abc@112w_112h.webp?x=1",
			128,
			"https://i0.hdslb.com/bfs/face/abc@128w.jpg?x=1",
		},
		{
			// 没有 @ 的路径不是 B 站的私有语法，原样。
			"https://i0.hdslb.com/bfs/face/abc.webp",
			128,
			"https://i0.hdslb.com/bfs/face/abc.webp",
		},
		{
			// 已经是静态图，别动。
			"https://i0.hdslb.com/bfs/face/abc@112w.jpg",
			128,
			"https://i0.hdslb.com/bfs/face/abc@112w.jpg",
		},
		{
			// 别的 CDN 不认这套语法。
			"https://example.com/a@112w.webp",
			128,
			"https://example.com/a@112w.webp",
		},
	}
	for _, c := range cases {
		if got := normalizeURL(c.in, c.px); got != c.want {
			t.Errorf("normalizeURL(%q, %d) = %q, want %q", c.in, c.px, got, c.want)
		}
	}
}

func TestRefererFor(t *testing.T) {
	cases := map[string]string{
		"i0.hdslb.com":        "https://live.bilibili.com/",
		"live.bilibili.com":   "https://live.bilibili.com/",
		"shark2.douyucdn.cn":  "https://www.douyu.com/",
		"www.douyu.com":       "https://www.douyu.com/",
		"live.huya.com":       "https://www.huya.com/",
		"p3.byteimg.com":      "https://live.douyin.com/",
		"unknown.example.com": "",
	}
	for host, want := range cases {
		if got := refererFor(host); got != want {
			t.Errorf("refererFor(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestOfflineReturnsNil(t *testing.T) {
	offline.Store(true)
	t.Cleanup(func() { offline.Store(false) })

	// TODO(mygo 1.0): Image reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := Image("https://example.invalid/a.jpg", 100); got != nil {
		t.Errorf("offline Image = %v, want nil", got)
	}
	// TODO(mygo 1.0): Avatar reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := Avatar("https://example.invalid/a.jpg"); got != nil {
		t.Errorf("offline Avatar = %v, want nil", got)
	}
}

func TestInjectedLoader(t *testing.T) {
	offline.Store(false)
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	SetLoaderForTest(func(string, ...netimage.Options) (ui.ImageSource, error) {
		return bmp, nil
	})
	t.Cleanup(func() { SetLoaderForTest(nil) })

	// TODO(mygo 1.0): Image reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := Image("https://example.invalid/a.jpg", 100); got != bmp {
		t.Errorf("Image = %v, want injected bitmap", got)
	}
	// TODO(mygo 1.0): Avatar reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := Avatar("https://example.invalid/a.jpg"); got != bmp {
		t.Errorf("Avatar = %v, want injected bitmap", got)
	}
}
