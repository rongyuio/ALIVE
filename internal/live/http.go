package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// 各平台共用的一套 HTTP 细节：桌面 UA、超时、响应体上限、错误分类。
//
// 平台实现只管拼 URL、加自己需要的头、解自己的格式；
// 超时、风控识别、错误包装这些重复逻辑集中在这里，
// 免得三个平台各写一份还各漏一点。

const (
	// 上层给的是 20s 的整体预算，单次请求必须更短，
	// 否则一个卡住的域名会吃掉整次刷新的时间。
	httpTimeout = 15 * time.Second

	// 列表与分区响应都是几十 KB 的量级；8MB 只用于兜住异常响应。
	httpMaxBody = 8 << 20

	desktopUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
)

// apiClient 是一个平台的 HTTP 出口，自带 UA 与 Referer 默认值。
type apiClient struct {
	platform Platform
	http     *http.Client
	ua       string
	referer  string
	// cookies 在每次请求时取一次 Cookie 头，nil 表示不带。
	// 登录态是进程内可变的（扫码完成、续期、退出），所以这里取函数
	// 而不是字符串，免得每次换号都要重建 client。
	cookies func() string
	// cookieHosts 限定登录 Cookie 只发给哪些域（含子域）；空表示不筛选。
	//
	// 浏览器按域发 cookie，这个 client 只有一串扁平的登录态，所以要由
	// 平台说自己属于谁。抖音就是在这里踩的坑：登录态是 live.douyin.com
	// 的，房间信息却在 webcast.amemv.com；会话一过期，把 sessionid 发过去
	// 上游就回 status_code=101 invalid session——连匿名请求都不如。
	cookieHosts []string
}

func newAPIClient(platform Platform, referer string) *apiClient {
	c := &apiClient{
		platform: platform,
		// 不复用全局 DefaultClient：各平台的连接池互相隔离，
		// 一个平台被拖慢时不影响另一个。
		http:    &http.Client{Timeout: httpTimeout},
		ua:      desktopUA,
		referer: referer,
	}
	withNetTiming(c.http, platform)
	return c
}

// header 是单次请求要额外带的头，可为 nil。
type header map[string]string

// get 发一个 GET 并返回响应体。op 是给错误信息用的中文动作名。
func (c *apiClient) get(ctx context.Context, op, url string, h header) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: 构造请求失败: %w", op, err)
	}
	c.apply(req, h)
	return c.do(req, op)
}

// getWithCookies 和 get 一样，但把响应的 Set-Cookie 一并交回。
//
// 只有扫码登录用它：斗鱼的登录态就是登录回调响应头里的 Set-Cookie，
// 普通的 do() 只留响应体，把它丢掉了就没法把会话接上。
func (c *apiClient) getWithCookies(ctx context.Context, op, url string, h header) ([]byte, []*http.Cookie, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: 构造请求失败: %w", op, err)
	}
	c.apply(req, h)
	resp, err := c.http.Do(req)
	if err != nil {
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return nil, nil, ctxErr
		}
		return nil, nil, fmt.Errorf("%s: 请求失败: %w", op, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, httpMaxBody))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: 读取响应失败: %w", op, err)
	}
	switch resp.StatusCode {
	case http.StatusForbidden, http.StatusPreconditionFailed, http.StatusTooManyRequests:
		return nil, nil, fmt.Errorf("%w: %s HTTP %d", ErrBlocked, op, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, &UpstreamError{
			Platform: c.platform,
			Op:       op,
			Status:   resp.StatusCode,
			Message:  snippet(body),
		}
	}
	return body, resp.Cookies(), nil
}

// getJSON 发 GET 并把响应体解成 out。
func (c *apiClient) getJSON(ctx context.Context, op, url string, out any, h header) error {
	body, err := c.get(ctx, op, url, h)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return jsonBodyError(op, body, err)
	}
	return nil
}

// jsonBodyError 给「解不出 JSON」的响应对症下药：分类归 bodyVerdict，这里只
// 负责把结论拼成一条带 op 的错误。
//
// 状态码不在这里看：403/412/429 在 do() 里已经是 ErrBlocked，其余非 2xx
// 是 UpstreamError，走到这里的响应都是 2xx，「成功却给了我们别的东西」只能
// 从正文认。
func jsonBodyError(op string, body []byte, parseErr error) error {
	if blocked, reason := bodyVerdict(body); blocked {
		return fmt.Errorf("%w: %s %s", ErrBlocked, op, reason)
	} else if reason != "" {
		return fmt.Errorf("%s %s: %v", op, reason, parseErr)
	}
	return fmt.Errorf("%s 响应不是 JSON: %v", op, parseErr)
}

// bodyVerdict 认一段响应体到底是什么：上游拒了我们，还是它只是不是我们要的
// JSON。
//
// 谁都能调：四家平台各自解自己的格式，但「200 回来一页别的东西」是同一种
// 病，判据只能有一份——两份实现必然分叉（一份认验证页、一份不认，同一张页面
// 在列表接口上冻平台、在房间接口上不冻）。所以这里不碰 http.Response，也不
// 碰 op，只吃 body、只交出结论和一句人话。
//
// 反过来，判据里带了 json.Valid：能解成 JSON 就说明不是被换成了验证页，解不进
// 结构体是上游换了字段，那是它的错，冷却 60 秒既治不好又会把别的请求一起挡在
// 门外。调用方不必自己再判一次 JSON。
//
// 三类结论：
//   - 空正文与验证页是上游拒了我们（types.go 把「空响应」算在 ErrBlocked 里：
//     抖音签名或 cookie 有一处不对就回空 body，见 douyin.go）；
//   - 到顶 8MB 的截断是我们自己的 io.LimitReader 造成的，跟上游无关；
//   - 自己就是合法 JSON、或者只是别的东西（维护页也算这一档）：没有特别信号，
//     reason 为空。
func bodyVerdict(body []byte) (blocked bool, reason string) {
	// 到顶说明 8MB 的 LimitReader 把响应截断了，JSON 断在半截。
	if len(body) >= httpMaxBody {
		return false, fmt.Sprintf("响应超过 %d 字节被截断", httpMaxBody)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return true, "上游回了空正文"
	}
	if json.Valid(body) {
		return false, ""
	}
	if riskPage(body) {
		return true, "响应是验证页"
	}
	return false, ""
}

// riskPageMarkers 是四家验证页里都会出现的词，写在标题或首屏脚本里。
var riskPageMarkers = []string{"验证", "captcha", "geetest"}

// riskPage 报告这段响应是不是被换成了风控 / 验证页。
//
// 只看开头 2KB：验证页的字样都在 <head> 里，扫完 8MB 的正文既慢又容易撞上
// 正常内容（房间标题里就有「验证」两个字）。所以它只走「这次响应不是我们要
// 的格式」那条路（bodyVerdict 的调用方都在那条路上），解出来的正常响应不用
// 再过一遍。
func riskPage(body []byte) bool {
	const head = 2 << 10
	if len(body) > head {
		body = body[:head]
	}
	body = bytes.ToLower(body)
	for _, marker := range riskPageMarkers {
		if bytes.Contains(body, []byte(marker)) {
			return true
		}
	}
	return false
}

// postForm 发一个 application/x-www-form-urlencoded POST。
func (c *apiClient) postForm(ctx context.Context, op, url string, body io.Reader, h header) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return nil, fmt.Errorf("%s: 构造请求失败: %w", op, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.apply(req, h)
	return c.do(req, op)
}

func (c *apiClient) apply(req *http.Request, h header) {
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if c.referer != "" {
		req.Header.Set("Referer", c.referer)
	}
	// 先上默认登录态，再让调用方的头覆盖：单次请求要带别的 cookie 时
	// 直接传 "Cookie"，不用改 client。
	if c.cookies != nil && c.sendsCookies(req.URL.Hostname()) {
		if v := c.cookies(); v != "" {
			req.Header.Set("Cookie", v)
		}
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
}

// sendsCookies 报告发往 host 的请求该不该带登录 Cookie。
func (c *apiClient) sendsCookies(host string) bool {
	if len(c.cookieHosts) == 0 {
		return true
	}
	host = strings.ToLower(host)
	for _, h := range c.cookieHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

func (c *apiClient) do(req *http.Request, op string) ([]byte, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		// 超时与主动取消不算风控，原样交给上层区分
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("%s: 请求失败: %w", op, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, httpMaxBody))
	if err != nil {
		return nil, fmt.Errorf("%s: 读取响应失败: %w", op, err)
	}

	// 403 / 412 / 429 是各平台风控最常用的三个状态码；
	// 挑出来标成 ErrBlocked，上层才能提示「请求过于频繁」而不是「加载失败」。
	switch resp.StatusCode {
	case http.StatusForbidden, http.StatusPreconditionFailed, http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w: %s HTTP %d", ErrBlocked, op, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &UpstreamError{
			Platform: c.platform,
			Op:       op,
			Status:   resp.StatusCode,
			Message:  snippet(body),
		}
	}
	return body, nil
}

// snippet 截一小段响应体放进错误信息：够定位问题，又不会把整页 HTML 塞进日志。
func snippet(b []byte) string {
	const max = 120
	if len(b) <= max {
		return string(b)
	}
	// 切在字节上会把一个多字节字符劈成两半，日志里落一个替换字符；
	// 退到最近的字符边界再截。
	cut := max
	for cut > 0 && !utf8.RuneStart(b[cut]) {
		cut--
	}
	return string(b[:cut]) + "…"
}

// ---------------------------------------------------------------- 错误归一

// wrapUpstream 是四家共用的失败归一。
//
// 界面按错误分类决定文案（IsBlocked / ErrAuth），四家各写一份 wrap 的后果不是
// 「重复」，是同一颗错误在不同平台给出不同答案。三条必须一致：
//
//   - 风控：冷却限流器，错误能 errors.Is 到 ErrBlocked，且带着 op 与首行原文；
//   - 取消与超时：原样上抛，上层要能区分「用户切走了」和「上游出错」；
//   - 其余：包成 UpstreamError，带着平台与 op。
func wrapUpstream(p Platform, op string, err error, lim *limiter, cooldown time.Duration) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrBlocked) {
		lim.block(cooldown)
		return blockedError(op, err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var upstream *UpstreamError
	if errors.As(err, &upstream) {
		return err
	}
	return &UpstreamError{Platform: p, Op: op, Message: err.Error()}
}

// blockedError 拼一条既可 errors.Is 到 ErrBlocked、又没丢掉 op 与原文的错误。
//
// 内层常常已经带过 op（apiClient.do 就是 `%w: op HTTP 403`），再拼一次会变成
// 「平台风控: 列表: 列表 HTTP 403」，所以只在缺的时候补。
func blockedError(op string, err error) error {
	msg := strings.TrimPrefix(err.Error(), ErrBlocked.Error()+": ")
	if !strings.Contains(msg, op) {
		msg = op + ": " + msg
	}
	return fmt.Errorf("%w: %s", ErrBlocked, msg)
}
