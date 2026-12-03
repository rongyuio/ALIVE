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

// 真风控的两个结构化来源都要认出来，并且让平台冷却。
func TestBiliWrapBlocksOnStructuredErrors(t *testing.T) {
	cases := map[string]error{
		"HTTP 412": fmt.Errorf("GET https://api.live.bilibili.com/room/v1/Room/get_status_info_by_uids: %w",
			&biblib.HTTPError{Method: "GET", Endpoint: "https://api.live.bilibili.com/room/v1/Room/get_status_info_by_uids", StatusCode: 412}),
		"业务码 -412": fmt.Errorf("GET https://api.live.bilibili.com/x: %w", biblib.Error{Code: -412, Message: "请求被拦截"}),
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
