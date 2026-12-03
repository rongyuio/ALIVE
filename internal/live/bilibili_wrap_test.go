package live

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"testing"
	"time"

	biblib "github.com/rongyuio/bilibili"
)

// newWrapTestProvider 只搭 wrap 用得到的那两样：limiter 和平台名。
// 不调 newBilibili：它要真的建客户端、读登录态，判据一条都不需要。
func newWrapTestProvider() *bilibiliProvider {
	return &bilibiliProvider{lim: newLimiter("bilibili", 1, 0)}
}

// 库的传输错误是 *url.Error，文本里带着完整 URL。房间号 6154037 里含
// "403"、22894174 里含 "412"，按文案认风控会把一次普通超时判成风控并让
// 整个 B 站静默一分钟——这就是墙上「取流失败」与关注圆环不动的根因。
func TestBiliWrapDoesNotBlockOnRoomIDDigits(t *testing.T) {
	p := newWrapTestProvider()
	for _, room := range []string{"6154037", "22894174"} {
		err := &url.Error{
			Op:  "Get",
			URL: "https://api.live.bilibili.com/room/v1/Room/get_status_info_by_uids?room_id=" + room,
			Err: context.DeadlineExceeded,
		}
		got := p.wrap("房间详情", err)
		if IsBlocked(got) {
			t.Fatalf("房间 %s 的超时被判成风控: %v", room, got)
		}
		if !p.lim.cool.IsZero() {
			t.Fatalf("房间 %s 的超时让平台冷却到 %v", room, p.lim.cool)
		}
	}
}

// 账号被上游点名的两个结构化来源都要认出来，并且连续两次让平台冷却。
// 只有这一档值得冻结：验证页和 -352 再打只会加重。
func TestBiliWrapBlocksOnAccountLevelRejections(t *testing.T) {
	cases := map[string]error{
		"HTTP 403": fmt.Errorf("GET https://api.live.bilibili.com/room/v1/Room/get_status_info_by_uids: %w",
			&biblib.HTTPError{Method: "GET", Endpoint: "https://api.live.bilibili.com/room/v1/Room/get_status_info_by_uids", StatusCode: 403}),
		"业务码 -352": fmt.Errorf("GET https://api.live.bilibili.com/x: %w", biblib.Error{Code: -352, Message: "风控校验失败"}),
		"验证页 412": fmt.Errorf("GET https://api.live.bilibili.com/x: %w",
			&biblib.HTTPError{Method: "GET", Endpoint: "https://api.live.bilibili.com/x", StatusCode: 412,
				Body: []byte(`<!DOCTYPE html><html><title>验证中心</title></html>`)}),
	}
	for name, err := range cases {
		p := newWrapTestProvider()
		got := p.wrap("房间详情", err)
		if !IsBlocked(got) {
			t.Fatalf("%s 没有被认成风控: %v", name, got)
		}
		// 单次拒绝只是抖动，不冷整个平台（见 limit.go 的 block）。
		if !p.lim.cool.IsZero() {
			t.Fatalf("%s 一次拒绝就冷却了整个平台: %v", name, p.lim.cool)
		}
		// 连续第二次才冷。
		_ = p.wrap("房间详情", err)
		if !p.lim.cool.After(time.Now()) {
			t.Fatalf("%s 连续两次拒绝没有冷却限流器", name)
		}
	}
}

// 接口限速不是账号风控。
//
// 实测：48 个 uid 用 6 并发齐发，47 个吃 `-412 request was banned`；同一
// 瞬间同一账号在 Edge 里进直播间秒开，我们自己的 master/url 和
// getRoomPlayInfo 也是 200。按风控冻结平台会把用户的主动操作一起堵死——
// 那才是「进直播间被解读为风控」的来路。
func TestBiliWrapThrottlesInsteadOfBlockingOn412(t *testing.T) {
	cases := map[string]error{
		"限流信封 412": fmt.Errorf("GET https://api.live.bilibili.com/room/v1/Room/get_status_info_by_uids: %w",
			&biblib.HTTPError{Method: "GET", Endpoint: "https://api.live.bilibili.com/room/v1/Room/get_status_info_by_uids", StatusCode: 412,
				Body: []byte(`{"code":-412,"message":"request was banned","ttl":1}`)}),
		"无响应体 412": fmt.Errorf("GET https://api.live.bilibili.com/room/v1/Room/get_status_info_by_uids: %w",
			&biblib.HTTPError{Method: "GET", Endpoint: "https://api.live.bilibili.com/room/v1/Room/get_status_info_by_uids", StatusCode: 412}),
		"业务码 -412": fmt.Errorf("GET https://api.live.bilibili.com/x: %w", biblib.Error{Code: -412, Message: "request was banned"}),
	}
	for name, err := range cases {
		p := newWrapTestProvider()
		// 连打三次都不许冻结：限速是时间性的，冻结只会连坐别处的请求。
		for range 3 {
			got := p.wrap("房间详情", err)
			if !IsBlocked(got) {
				t.Fatalf("%s 没有被认成限速: %v", name, got)
			}
			if !p.lim.cool.IsZero() {
				t.Fatalf("%s 让平台冷却到 %v", name, p.lim.cool)
			}
		}
		if !p.lim.slow.After(time.Now()) {
			t.Fatalf("%s 没有让限流器降速", name)
		}
	}
}

// 412 分两档，判据只能是响应体：库在 v0.15.0 之前把它丢了，调用方只能按
// 状态码猜，而猜成限速的代价是真风控时继续往枪口上撞。
func TestBiliVerdictSplits412ByBody(t *testing.T) {
	throttled := `{"code":-412,"message":"request was banned","ttl":1}`
	cases := []struct {
		name string
		body string
		want biliVerdict
	}{
		{"限流信封", throttled, biliVerdictThrottled},
		{"验证页", `<!DOCTYPE html><html><title>验证中心</title></html>`, biliVerdictBlocked},
		{"空响应体", "", biliVerdictThrottled},
	}
	for _, c := range cases {
		err := &biblib.HTTPError{Method: "GET", Endpoint: "https://api.live.bilibili.com/x", StatusCode: 412, Body: []byte(c.body)}
		if got := biliVerdictOf(err); got != c.want {
			t.Errorf("%s: verdict = %v, want %v", c.name, got, c.want)
		}
	}
}

// 上游业务错误既不是风控，也不能被压成裸 sentinel：界面要靠 op 与原文说话。
func TestBiliWrapKeepsUpstreamErrors(t *testing.T) {
	p := newWrapTestProvider()
	err := fmt.Errorf("POST https://api.live.bilibili.com/x: %w", &biblib.DecodeError{
		Method: "POST", Endpoint: "https://api.live.bilibili.com/x",
		RootType: "map[string]Item", JSONPath: "$.data", Actual: "array",
	})
	got := p.wrap("房间详情", err)
	if IsBlocked(got) {
		t.Fatalf("解析失败被认成风控: %v", got)
	}
	var upstream *UpstreamError
	if !errors.As(got, &upstream) {
		t.Fatalf("应为 UpstreamError，实际 %T: %v", got, got)
	}
	if upstream.Op != "房间详情" {
		t.Fatalf("丢了操作名: %q", upstream.Op)
	}
	if !p.lim.cool.IsZero() {
		t.Fatal("解析失败不该让平台冷却")
	}
}
