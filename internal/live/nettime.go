package live

import (
	"net/http"
	"net/http/httptrace"
	"time"

	biblib "github.com/rongyuio/bilibili"

	"alive/internal/diag"
)

// 请求级计时。
//
// 存在的理由是一次真实排障：日志里关注刷新精确等于「房间数 / 6 × (15s + 20s)」
// = 4 分 40 秒，也就是每个请求都把自己的预算耗光，而当时的日志里一条请求级的
// 记录都没有——分不清是连不上、TLS 卡住、对端不回，还是请求根本没发出去
// （被限流闸门拦着，那一条是 net.gate）。四种处置完全不同，靠猜只会改错地方。
const slowMS = 1000

// timedTransport 给每一次 HTTP 往返记一条耗时。
//
// 放在 RoundTripper 上而不是每个调用点：四个平台各自拼 URL、各自解格式，
// 但出口只有这一条；夹在这里，新增的接口不用记着补日志。
type timedTransport struct {
	base     http.RoundTripper
	platform Platform
}

func (t *timedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	// 解析单独计时：一次「15 秒才失败」的往返，可能是名字查不出来、可能是
	// TCP 连不上、也可能是对端收了不回。三个处置完全不同，而总耗时一个数字
	// 看不出来。DNSDone 只在真的发生解析时才回调，DNSMS 缺省（不写这个键）
	// 表示这一趟用的是池里的连接。
	dnsMS := int64(-1)
	dnsAddrs := 0
	var dnsStarted time.Time
	var dnsErr error
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { dnsStarted = time.Now() },
		DNSDone: func(info httptrace.DNSDoneInfo) {
			dnsMS = time.Since(dnsStarted).Milliseconds()
			dnsAddrs = len(info.Addrs)
			dnsErr = info.Err
		},
	}
	resp, err := t.base.RoundTrip(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	ms := time.Since(start).Milliseconds()

	e := diag.L().Debug()
	// 被上游拒（4xx/5xx）也要进 info：412 只花几十毫秒返回，按「慢」判它就
	// 只留在 debug 里——而「平台在拒我们」恰恰是最该被看见的那一条。
	// 2026-12-03 第一次跑 e2e 就踩到了：48 个请求全 412，日志里一条都没有。
	if err != nil || ms >= slowMS || (resp != nil && resp.StatusCode >= 400) {
		e = diag.L().Info()
	}
	e = e.Str(diag.Event, diag.EvNetRequest).
		Str(diag.ErrPlatformField, string(t.platform)).
		Str(diag.URLHost, req.URL.Host).
		// 只记路径：取流地址的 query 里带签名 token，整条进日志就是把别人的
		// 播放凭据抄进磁盘。
		Str(diag.Path, req.URL.Path).
		Int64(diag.MS, ms)
	if dnsMS >= 0 {
		e = e.Int64(diag.DNSMS, dnsMS).Int(diag.DNSAddrs, dnsAddrs)
		if dnsErr != nil {
			// 子阶段的错误用独立的键：err 那个位置留给整次往返，两个都要看得到。
			e = e.Str(diag.DNSErr, dnsErr.Error())
		}
	}
	if err != nil {
		e.Dict(diag.ErrField, diag.Err(err)).Msg("HTTP 请求")
	} else {
		e.Int(diag.Status, resp.StatusCode).Msg("HTTP 请求")
	}
	return resp, err
}

// withNetTiming 给一个客户端装上请求计时。跟着客户端走，不另起一份配置。
func withNetTiming(c *http.Client, platform Platform) {
	if c == nil {
		return
	}
	if c.Transport == nil {
		c.Transport = http.DefaultTransport
	}
	c.Transport = &timedTransport{base: c.Transport, platform: platform}
}

// wrapRestyTiming 给库自己的会话装上请求计时。
//
// B 站的接口全在 github.com/rongyuio/bilibili 里，我们只传 ctx 和参数；
// 它自己的 resty 客户端是不可见的那一段，所以计时只能夹在它的 transport 上。
func wrapRestyTiming(c *biblib.Client, platform Platform) {
	if c == nil {
		return
	}
	withNetTiming(c.Resty().GetClient(), platform)
}
