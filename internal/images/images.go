// Package images 是应用里网络图片的唯一入口。
//
// 下载、解码、内存缓存、磁盘缓存、新鲜度、上限全部交给 MyGo 官方的
// ui/netimage（third_party/mygo/ui/netimage）。这一层只做三件它不管的事：
//
//   - 把显示宽度（DIP）换成解码尺寸（像素），并把宽度收敛成有限的档位；
//   - 给图床请求补桌面 UA 与按 host 的 Referer（防盗链）；
//   - 给单测留一个不联网的开关。
//
// 不自己做纹理缓存、不做 GC、不做淘汰：bitmap 的生命周期由框架决定
// （元素不再引用就释放），缓存条目由 netimage 按 128MiB/256MiB 管。
//
// MyGo 1.0 起 netimage.Load 返回一个 ui.Reader：它在视图体里调用一次，
// 图到了它自己变，调用方把 Shown 交给 ui.Show、把图源交给 ui.Image。
// 这一层因此也返回 Reader——旧的「调一次拿到 ImageSource 或 nil」在
// retained 引擎里只会在第一帧判一次，图永远换不上来。
//
// 动图（GIF / 动画 WebP）只取首帧：netimage 按静态图解码。B 站的动图
// 表情因此停在第一帧；原来那套逐帧时钟没有跟着搬过来。
package images

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	// 抖音封面是 WebP。netimage 走 image.Decode，格式靠 blank import 注册；
	// 漏了它只有抖音图挂，其它平台都是 JPEG。
	_ "golang.org/x/image/webp"
)

const (
	// avatarDip 是头像统一的显示档位。界面上 22/26/28/32/34/36/40 DIP 的
	// 直径都以这一档解码，同一张头像因此只有一个缓存键、一次解码。
	avatarDip = 48

	// bucketStep 把显示宽度收敛成 64 像素一档：拖动窗口时每差几像素
	// 不会各自变成一个缓存条目。
	bucketStep = 64

	// scaleCheckInterval 是重新询问显示器缩放的最小间隔。
	scaleCheckInterval = 500 * time.Millisecond

	// desktopUA 与 internal/live 的桌面 UA 同一个值：两个包不互相依赖，
	// 但发出去的东西必须一样。
	desktopUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
)

var (
	// scale 是设备像素 / DIP。只在主线程读写：Frame 写，Image/Avatar 读。
	scale        float64 = 1
	scaleChecked time.Time

	// offline 让单测里的取图直接返回 nil，不发任何请求。
	offline atomic.Bool

	// load 是取图函数的测试接缝；nil 时走 netimage。
	load func(url string, maxSide int) ui.ImageSource
)

// Init 配置 netimage 的 HTTP 出口：桌面 UA，以及按图床 host 补的 Referer。
// 必须在 App.Run 之前调用一次。
func Init() {
	netimage.SetClient(&http.Client{
		Timeout:   20 * time.Second,
		Transport: &headerTransport{base: http.DefaultTransport},
	})
}

// Frame 刷新解码密度：读一次窗口所在显示器，500ms 内不重复问。
// 必须在主线程调用（Shell 构建路径）。
func Frame(win *mygo.Window) {
	if win == nil {
		return
	}
	now := time.Now()
	if !scaleChecked.IsZero() && now.Sub(scaleChecked) < scaleCheckInterval {
		return
	}
	b := win.Bounds()
	d := mygo.Screen.DisplayNearestPoint(mygo.Point{
		X: b.X + b.Width/2,
		Y: b.Y + b.Height/2,
	})
	scaleChecked = now
	if d.ScaleFactor > 0 {
		scale = d.ScaleFactor
	}
}

// Image 返回 url 在约 dipW DIP 宽下的图源。在视图体里调用一次，图到了
// 它自己变；nil 表示这个地址现在不该取图（空、宽度不明、离线）。
func Image(url string, dipW float32) ui.Reader[ui.ImageSource] {
	if url == "" || dipW <= 0 || offline.Load() {
		return nil
	}
	side := bucket(dipW)
	return reader(normalizeURL(url, side), side)
}

// Avatar 返回头像图源，全应用共用一个尺寸档，同一张头像只解一次。
func Avatar(url string) ui.Reader[ui.ImageSource] {
	if url == "" || offline.Load() {
		return nil
	}
	side := bucket(avatarDip)
	return reader(normalizeURL(url, side), side)
}

// reader 是取图的那一步：测试接了缝就用缝，否则交给 netimage 跟着状态走。
func reader(u string, side int) ui.Reader[ui.ImageSource] {
	if fn := load; fn != nil {
		return staticSource{src: fn(u, side)}
	}
	return netimage.Load(u, netimage.Options{MaxSide: side})
}

// At 是交给 ui.Image 的那一层：1.0 的 Image 只收函数、信号或位图，
// 不收 Reader。r 为 nil 时调用方应当整块不建，所以这里假定非 nil。
func At(r ui.Reader[ui.ImageSource]) func() ui.ImageSource {
	return func() ui.ImageSource { return r.Get() }
}

// Shown 是可以直接交给 ui.Show 的条件：图在不在。r 为 nil（不取图）时为假。
func Shown(r ui.Reader[ui.ImageSource]) func() bool {
	return func() bool { return r != nil && r.Get() != nil }
}

// staticSource 是测试注入的那张图：一个不会变的 Reader，不建信号，所以在
// 视图之外读也安全。
type staticSource struct{ src ui.ImageSource }

func (s staticSource) Get() ui.ImageSource  { return s.src }
func (s staticSource) Peek() ui.ImageSource { return s.src }

// Preload 把即将显示的图下到磁盘，不占内存。
func Preload(urls ...string) {
	if offline.Load() {
		return
	}
	for _, u := range urls {
		// 空地址在列表里很常见（没头像的房间）。交给 netimage 会为它建一个
		// 缓存条目再去请求一个空 URL，白白留一条失败记录。
		if u != "" {
			netimage.Preload(u)
		}
	}
}

// bucket 把显示宽度换算成解码像素，向上取整到 bucketStep 的倍数。
func bucket(dip float32) int {
	if dip <= 0 {
		return 0
	}
	px := float64(dip) * scale
	side := int(math.Ceil(px/bucketStep)) * bucketStep
	if side < bucketStep {
		side = bucketStep
	}
	return side
}

// normalizeURL 处理 B 站图床的静态变体。
//
// B 站图床用 `@<宽>w.jpg` / `@<宽>w_<高>h.webp` 这种私有语法取处理后的图；
// 动画 WebP（VP8X + ANIM）x/image/webp 解不了，整张图会直接失败。把
// `@…webp` 换成 `@<宽>w.jpg` 拿的是首帧静态图，尺寸也跟着要的宽度走。
// 只认 hdslb.com：这套语法别的 CDN 加了只会 404。
func normalizeURL(rawURL string, px int) string {
	u, err := url.Parse(rawURL)
	if err != nil || !hasHost(strings.ToLower(u.Hostname()), "hdslb.com") {
		return rawURL
	}
	base, _, ok := strings.Cut(u.Path, "@")
	if !ok || !strings.HasSuffix(strings.ToLower(u.Path), ".webp") || px <= 0 {
		return rawURL
	}
	u.Path = fmt.Sprintf("%s@%dw.jpg", base, px)
	return u.String()
}

// headerTransport 补齐每个图片请求的 UA 与 Referer。
type headerTransport struct {
	base http.RoundTripper
}

func (t *headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", desktopUA)
	}
	if req.Header.Get("Referer") == "" {
		if r := refererFor(req.URL.Hostname()); r != "" {
			req.Header.Set("Referer", r)
		}
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

// refererFor 按图床域名给 Referer。缺它时平台 CDN 会回 403 或一张提示图。
func refererFor(host string) string {
	host = strings.ToLower(host)
	switch {
	case hasHost(host, "hdslb.com"), hasHost(host, "bilibili.com"):
		return "https://live.bilibili.com/"
	case hasHost(host, "douyucdn.cn"), hasHost(host, "douyu.com"):
		return "https://www.douyu.com/"
	case hasHost(host, "huya.com"), hasHost(host, "huyacdn.com"):
		return "https://www.huya.com/"
	case hasHost(host, "douyin.com"), hasHost(host, "amemv.com"), hasHost(host, "byteimg.com"), hasHost(host, "douyinpic.com"):
		return "https://live.douyin.com/"
	}
	return ""
}

func hasHost(host, suffix string) bool {
	return host == suffix || strings.HasSuffix(host, "."+suffix)
}

// DisableNetworkForTest 让单测里的取图直接返回 nil：不发请求，也不读写磁盘。
func DisableNetworkForTest() { offline.Store(true) }

// SetLoaderForTest 换掉取图函数，供界面测试注入一张现成的图。
// 注入期间关掉 offline：这张图由测试给，不联网。
func SetLoaderForTest(fn func(string, ...netimage.Options) (ui.ImageSource, error)) {
	if fn == nil {
		load = nil
		return
	}
	load = func(u string, _ int) ui.ImageSource {
		src, _ := fn(u)
		return src
	}
	offline.Store(false)
}
