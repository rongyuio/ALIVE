package live

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"alive/internal/diag"
)

// 斗鱼取流。
//
// 流程如下（同一套 pure_live 结论）：
//   - websec/getEncryption 拿加密描述符，缓存 5 分钟，失败强制刷新重试一次；
//   - 用 MD5 链算 auth，POST getH5PlayV1，表单里必须带
//     enc_data / tt / did / auth / cdn / rate / hevc / fa / ive / ver / iar；
//   - 每个进程一个随机 did，Cookie 里同时发 dy_did / acf_did；
//   - multirates 保持平台顺序，rate 是「请求码」不是码率，不能按数值排序；
//   - 每个档位按 CDN 逐个解析，按服务端确认的实际 rate 分组，
//     避免把不同实际档位的地址混进同一个选项；
//   - 只有 ws CDN 的直链会带 expire=300，补 expire=0 让 CDN 按默认时长签发。
const (
	// did 走 query，服务端按它识别游客。
	douyuEncryptionURL = "https://www.douyu.com/wgapi/livenc/liveweb/websec/getEncryption?did=%s"
	// 房间号走路径。
	douyuH5PlayURL = "https://www.douyu.com/lapi/live/getH5PlayV1/%s"

	douyuEncCacheMax = 5 * time.Minute
	// 距到期不足 30 秒就重新取，避免请求途中描述符过期。
	douyuEncGuard = 30 * time.Second

	// douyuRenewCooldown 是强制续期失败后的冷却：同一张废票不要在十分钟里
	// 反复撞 passport，passport 本身也有风控。
	douyuRenewCooldown = 10 * time.Minute
	// douyuGuestFallback 是游客兜底的维持时间：票据被判失效后先按游客看，
	// 过了这段时间再试一次登录态。
	douyuGuestFallback = 10 * time.Minute
)

// errDouyuRenewCooling 表示刚续期失败过，还在冷却里。
var errDouyuRenewCooling = errors.New("斗鱼续期冷却中")

// douyuEncryption 是缓存的签名材料。
type douyuEncryption struct {
	did       string
	key       string
	randStr   string
	encData   string
	encTime   int
	isSpecial int
	expiryAt  int64
}

// douyuSigner 缓存加密描述符。
//
// 描述符和 did 绑定、5 分钟内可复用。不做缓存的话，每个清晰度、
// 每个 CDN 都要多打一次 getEncryption，既慢又容易被风控盯上。
type douyuSigner struct {
	mu      sync.Mutex
	enc     *douyuEncryption
	fetched time.Time
	did     string
	// login 记录这份描述符是用哪种身份取的。描述符跟请求身份绑定：
	// 用登录态取的 enc_data 拿去发游客请求，服务端回 403 鉴权失败。
	login bool
}

// douyuPlayData 是 getH5PlayV1 的 data 对象。
//
// 数值字段用 any：同一个字段在不同房间会以数字或字符串下发。
type douyuPlayData struct {
	RoomID    any    `json:"room_id"`
	RtmpURL   string `json:"rtmp_url"`
	RtmpLive  string `json:"rtmp_live"`
	RtmpCDN   string `json:"rtmp_cdn"`
	FlvURL    any    `json:"flv_url"`
	Player1   any    `json:"player_1"`
	StreamURL any    `json:"stream_url"`
	URL       any    `json:"url"`
	Rate      any    `json:"rate"`

	CdnsWithName []struct {
		Name string `json:"name"`
		CDN  string `json:"cdn"`
	} `json:"cdnsWithName"`

	Multirates []struct {
		Name    string `json:"name"`
		Rate    any    `json:"rate"`
		Bit     any    `json:"bit"`
		HighBit any    `json:"highBit"`
	} `json:"multirates"`
}

type douyuPlayResponse struct {
	Error int            `json:"error"`
	Code  int            `json:"code"`
	Msg   string         `json:"msg"`
	Data  *douyuPlayData `json:"data"`
}

// douyuRate 是一个清晰度档位（斗鱼叫 rate）。
type douyuRate struct {
	Name string
	Rate int
	Bit  int
}

// Stream 返回房间详情和全部清晰度 / 线路。
func (p *douyuProvider) Stream(ctx context.Context, roomID, line string) (Stream, error) {
	// 房间详情复用 RoomInfo：它已经把 show_status / 轮播都判好了，
	// 播放页和卡片上看到的也就是同一份结论。
	room, err := p.RoomInfo(ctx, roomID)
	if err != nil {
		return Stream{}, err
	}
	out := Stream{
		RoomID:   room.RoomID,
		Platform: Douyu,
		Title:    room.Title,
		Nickname: room.Nickname,
		Avatar:   room.Avatar,
		Live:     room.Live,
		// 斗鱼的目录和搜索接口同样没有房间背景图，只有房间信息可能有。
		Background: room.Background,
	}
	if !room.Live {
		return out, nil
	}

	rates, cdns, err := p.douyuPlayQualities(ctx, room.RoomID)
	if err != nil {
		return Stream{}, p.douyuStreamErr(err)
	}
	out.Lines = cdns
	resolveOrder := douyuOrderCDNs(cdns, line)

	type qualityResult struct {
		variant Variant
		err     error
	}
	results := make([]qualityResult, len(rates))

	var wg sync.WaitGroup
	for i, rate := range rates {
		wg.Add(1)
		go func(idx int, requested douyuRate) {
			defer wg.Done()
			urls, applied, unconfirmed, err := p.douyuResolveQuality(ctx, room.RoomID, requested, resolveOrder)
			if err != nil {
				results[idx] = qualityResult{err: err}
				return
			}
			if len(urls) == 0 {
				results[idx] = qualityResult{err: fmt.Errorf("清晰度 %s 没有可用地址", douyuRateLabel(requested))}
				return
			}
			// 服务端回填的 rate 才是实际下发的档位：请求档没被接受时，
			// 地址来自另一个档，菜单不能继续沿用请求档的名字。
			actual := requested
			if applied != nil && *applied >= 0 {
				actual = douyuRateByCode(rates, *applied)
			}
			variant := douyuNewVariant(room.RoomID, actual, urls[0])
			if unconfirmed {
				// 没有 rate 回填就无法确认实际档位，不能拿请求档（可能是最高档）
				// 冒充已确认结果；只保留地址，标签退到「默认」。
				variant.ID = ""
				variant.Label = "默认"
			}
			results[idx] = qualityResult{variant: variant}
		}(i, rate)
	}
	wg.Wait()

	var firstErr error
	confirmed := make(map[string]bool, len(rates))
	unconfirmed := make([]Variant, 0, len(rates))
	seenURL := make(map[string]bool, len(rates))
	for _, r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		if r.variant.ID == "" {
			if seenURL[r.variant.URL] {
				continue
			}
			seenURL[r.variant.URL] = true
			unconfirmed = append(unconfirmed, r.variant)
			continue
		}
		// 多个请求档可能落到同一个实际档位，只保留先出现的一条。
		if confirmed[r.variant.ID] {
			continue
		}
		confirmed[r.variant.ID] = true
		out.Variants = append(out.Variants, r.variant)
	}
	if len(out.Variants) == 0 {
		// 一个确认档都没有时才用未确认地址兜底。
		out.Variants = append(out.Variants, unconfirmed...)
	}
	if len(out.Variants) == 0 {
		if firstErr != nil {
			return Stream{}, p.douyuStreamErr(firstErr)
		}
		return Stream{}, fmt.Errorf("房间 %s 没有可用的直播流", room.RoomID)
	}
	return out, nil
}

// StreamForPlayback 只解析当前档位的首选线路，供播放页按需起播。
//
// 斗鱼每个「档位 × 线路」都要单独请求一次签名接口，全部解析会让起播白等
// 好几秒；这里先请求选中线路，服务端确认的就是这一档时立即返回，不行再
// 按顺序回退到下一条线路。其余档位只返回目录，URL 留空。
func (p *douyuProvider) StreamForPlayback(ctx context.Context, roomID, line, quality string) (Stream, Variant, error) {
	room, err := p.RoomInfo(ctx, roomID)
	if err != nil {
		return Stream{}, Variant{}, err
	}
	out := Stream{
		RoomID:   room.RoomID,
		Platform: Douyu,
		Title:    room.Title,
		Nickname: room.Nickname,
		Avatar:   room.Avatar,
		Live:     room.Live,
		// 同一份房间信息，同一份背景图：起播这条路一样要带出来。
		Background: room.Background,
	}
	if !room.Live {
		return out, Variant{}, nil
	}

	rates, cdns, err := p.douyuPlayQualities(ctx, room.RoomID)
	if err != nil {
		return Stream{}, Variant{}, p.douyuStreamErr(err)
	}
	out.Lines = cdns
	for _, rate := range rates {
		// 目录保持平台下发的完整档位，地址等真正选中时再解析。
		out.Variants = append(out.Variants, douyuNewVariant(room.RoomID, rate, ""))
	}

	requested := douyuPickRate(rates, quality)
	resolveOrder := douyuOrderCDNs(cdns, line)

	var (
		lastErr     error
		fallback    *Variant
		unconfirmed *Variant
	)
	for _, cdn := range resolveOrder {
		data, err := p.douyuPlayData(ctx, room.RoomID, requested.Rate, cdn.ID)
		if err != nil {
			lastErr = err
			continue
		}
		playURL, err := douyuParsePlayURL(data)
		if err != nil {
			lastErr = err
			continue
		}
		playURL = douyuExpirePatch(playURL)
		// 斗鱼请求固定 hevc=0，拿到的是 H.264。
		headers := douyuStreamHeaders(room.RoomID)

		applied, known := douyuIntOK(data.Rate)
		if !known || applied < 0 {
			// 服务端没给实际档位：地址可用，但不能冒充请求的档位。
			if unconfirmed == nil {
				v := Variant{URL: playURL, Headers: headers, Codec: "avc", Expires: douyuVariantExpiry(playURL)}
				unconfirmed = &v
			}
			continue
		}
		variant := douyuNewVariant(room.RoomID, douyuRateByCode(rates, applied), playURL)
		if applied == requested.Rate {
			info, selected := douyuFillSelected(out, variant)
			return info, selected, nil
		}
		if fallback == nil {
			fallback = &variant
		}
	}
	if fallback != nil {
		info, selected := douyuFillSelected(out, *fallback)
		return info, selected, nil
	}
	if unconfirmed != nil {
		// 未确认地址没有可用档位信息，不塞进目录，只交给播放器。
		return out, *unconfirmed, nil
	}
	if lastErr != nil {
		return Stream{}, Variant{}, p.douyuStreamErr(lastErr)
	}
	return Stream{}, Variant{}, fmt.Errorf("房间 %s 没有可用的直播流", room.RoomID)
}

// douyuStreamErr 把一次取流的最终失败归类：403 进平台冷却，其余按上游错误上抛。
//
// 为什么不在每个上游请求上直接 wrap：斗鱼取流自己有一套自愈链（换票重试、
// 游客兜底、逐线路回退）。403 在链条中途出现时先要让它继续往下试，立刻
// block 会把同一次调用的后续请求全卡在冷却上，自愈反而失败。所以风控归档
// 统一放在整次取流真的失败之后做一次。
func (p *douyuProvider) douyuStreamErr(err error) error {
	if err == nil {
		return nil
	}
	// 取消与超时原样上抛，上层要区分「用户切走了」和「上游出错」。
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return p.wrap("取流", err)
}

// douyuPickRate 按菜单标签选档；空值或没命中时用平台默认档（下发顺序第一项）。
//
// 空表先返回：兜底档不索引 rates，任何用到 rates[0] 的分支都必须在长度
// 判断之后（旧实现把 len 判断写在 rates[0] 之后，空表直接 panic）。
func douyuPickRate(rates []douyuRate, quality string) douyuRate {
	if len(rates) == 0 {
		return douyuRate{Name: "默认", Rate: -1}
	}
	want := strings.TrimSpace(quality)
	if want != "" {
		for _, rate := range rates {
			if strings.EqualFold(douyuRateLabel(rate), want) {
				return rate
			}
		}
		// 菜单里的档位理论上都来自同一份列表；走到这里说明请求的标签
		// 和服务端当前档位对不上了（多半是菜单过期）。记录下来，
		// 上层还会用“点选 vs 实际”的对比给用户提示。
		diag.L().Info().Str("requested", want).Str("fallback", douyuRateLabel(rates[0])).Msg("斗鱼请求的清晰度不在当前档位表里，改用默认档")
	}
	return rates[0]
}

// douyuRateByCode 在平台下发的档位表里找实际 rate 对应的名字。
// 找不到时只带 code，标签用「rate N」，绝不借用请求档的名字。
func douyuRateByCode(rates []douyuRate, code int) douyuRate {
	for _, rate := range rates {
		if rate.Rate == code {
			return rate
		}
	}
	return douyuRate{Name: "rate " + strconv.Itoa(code), Rate: code}
}

// douyuNewVariant 按实际档位生成一个选项。
func douyuNewVariant(roomID string, rate douyuRate, playURL string) Variant {
	return Variant{
		ID:    strconv.Itoa(rate.Rate),
		Label: douyuRateLabel(rate),
		URL:   playURL,
		// 斗鱼的 FLV/HLS 都校验 Referer，不带就是 403
		Headers: douyuStreamHeaders(roomID),
		Codec:   "avc",
		Expires: douyuVariantExpiry(playURL),
	}
}

// douyuFillSelected 把确认到的地址填回档位目录，一起返回。
func douyuFillSelected(info Stream, selected Variant) (Stream, Variant) {
	for i := range info.Variants {
		if info.Variants[i].ID == selected.ID {
			info.Variants[i].URL = selected.URL
			// 目录项是取流之前建的，那时还没有地址，也就没有失效时刻。
			info.Variants[i].Expires = selected.Expires
			return info, info.Variants[i]
		}
	}
	info.Variants = append(info.Variants, selected)
	return info, selected
}

// douyuStreamHeaders 是回源要带的头。播放器按 Headers 把它们带上。
func douyuStreamHeaders(roomID string) []string {
	return []string{
		"Referer: https://www.douyu.com/" + roomID,
		"User-Agent: " + desktopUA,
	}
}

// ---------------------------------------------------------------- 清晰度 / 线路

func (p *douyuProvider) douyuPlayQualities(ctx context.Context, roomID string) ([]douyuRate, []Line, error) {
	// rate=-1 / cdn="" 就是「把全部档位和线路都列出来」
	data, err := p.douyuPlayData(ctx, roomID, -1, "")
	if err != nil {
		return nil, nil, err
	}
	return douyuParseRates(data), douyuParseCDNs(data), nil
}

// douyuParseRates 保持斗鱼下发顺序。
//
// rate 是请求码不是码率：原画常见 0、蓝光4M 为 4、超清 3、高清 2，
// 按数值排序会把顺序弄乱。
func douyuParseRates(data *douyuPlayData) []douyuRate {
	rates := make([]douyuRate, 0, len(data.Multirates))
	seen := make(map[int]bool, len(data.Multirates))
	for _, item := range data.Multirates {
		rate, ok := douyuIntOK(item.Rate)
		if !ok || seen[rate] {
			continue
		}
		seen[rate] = true
		bit, _ := douyuIntOK(item.Bit)
		rates = append(rates, douyuRate{Name: strings.TrimSpace(item.Name), Rate: rate, Bit: bit})
	}
	if len(rates) == 0 {
		rate, ok := douyuIntOK(data.Rate)
		if !ok {
			rate = -1
		}
		rates = append(rates, douyuRate{Name: "默认", Rate: rate})
	}
	return rates
}

// douyuParseCDNs 整理线路：
//   - rtmp_cdn 若不在 cdnsWithName 里，插到最前面；
//   - scdn* 排到最后，其余保持平台顺序；
//   - 一条都没有时留一个空 id，让服务端自己选默认线路。
func douyuParseCDNs(data *douyuPlayData) []Line {
	out := make([]Line, 0, len(data.CdnsWithName)+1)
	seen := make(map[string]bool, len(data.CdnsWithName)+1)

	add := func(cdn, label string) {
		cdn = strings.TrimSpace(cdn)
		if cdn == "" || seen[cdn] {
			return
		}
		seen[cdn] = true
		label = strings.TrimSpace(label)
		if label == "" {
			label = cdn
		}
		out = append(out, Line{ID: cdn, Label: label})
	}

	for _, item := range data.CdnsWithName {
		add(item.CDN, item.Name)
	}
	if current := strings.TrimSpace(data.RtmpCDN); current != "" && !seen[current] {
		out = append([]Line{{ID: current, Label: current}}, out...)
	}
	if len(out) == 0 {
		out = append(out, Line{ID: "", Label: "默认"})
	}

	sort.SliceStable(out, func(i, j int) bool {
		iScdn := strings.HasPrefix(strings.ToLower(out[i].ID), "scdn")
		jScdn := strings.HasPrefix(strings.ToLower(out[j].ID), "scdn")
		return !iScdn && jScdn
	})
	return out
}

// douyuOrderCDNs 把用户选中的线路挪到最前；只影响解析顺序，
// 界面上展示的线路列表仍保持平台顺序。
func douyuOrderCDNs(cdns []Line, line string) []Line {
	wanted := strings.ToLower(strings.TrimSpace(line))
	if wanted == "" {
		return cdns
	}
	index := -1
	for i, item := range cdns {
		if strings.ToLower(item.ID) == wanted || strings.ToLower(item.Label) == wanted {
			index = i
			break
		}
	}
	if index <= 0 {
		return cdns
	}
	ordered := make([]Line, 0, len(cdns))
	ordered = append(ordered, cdns[index])
	ordered = append(ordered, cdns[:index]...)
	ordered = append(ordered, cdns[index+1:]...)
	return ordered
}

// douyuResolveQuality 解析一个档位：逐 CDN 请求，按服务端确认的实际 rate 分组。
//
// 优先要请求的档位组；否则取第一个有确认的组；全都未确认时用未知组。
func (p *douyuProvider) douyuResolveQuality(ctx context.Context, roomID string, requested douyuRate, cdns []Line) ([]string, *int, bool, error) {
	type group struct {
		rate  int
		known bool
		urls  []string
	}
	groups := make([]group, 0, len(cdns))
	index := make(map[int]int, len(cdns))
	var lastErr error

	for _, cdn := range cdns {
		data, err := p.douyuPlayData(ctx, roomID, requested.Rate, cdn.ID)
		if err != nil {
			lastErr = err
			continue
		}
		playURL, err := douyuParsePlayURL(data)
		if err != nil {
			lastErr = err
			continue
		}
		playURL = douyuExpirePatch(playURL)

		key, known := -1, false
		if applied, ok := douyuIntOK(data.Rate); ok && applied >= 0 {
			key, known = applied, true
		}
		idx, ok := index[key]
		if !ok {
			idx = len(groups)
			index[key] = idx
			groups = append(groups, group{rate: key})
		}
		if known {
			groups[idx].known = true
		}
		if !douyuContains(groups[idx].urls, playURL) {
			groups[idx].urls = append(groups[idx].urls, playURL)
		}
	}

	if len(groups) == 0 {
		if lastErr != nil {
			return nil, nil, true, lastErr
		}
		return nil, nil, true, fmt.Errorf("斗鱼没有返回可用的直播流")
	}
	if requested.Rate >= 0 {
		if idx, ok := index[requested.Rate]; ok {
			rate := groups[idx].rate
			return groups[idx].urls, &rate, false, nil
		}
	}
	for _, item := range groups {
		if item.known {
			rate := item.rate
			return item.urls, &rate, false, nil
		}
	}
	return groups[0].urls, nil, true, nil
}

// ---------------------------------------------------------------- 单次取流

// douyuPlayData 发起一次 getH5PlayV1，并在登录票据被拒时自愈。
//
// 斗鱼对「服务端已作废的登录票据」回 403 鉴权失败——和风控同一个状态码，
// 而且票据的 exp 可能还差好几天，本地完全看不出来。整站取流失败就是这么来的
// （2026-11-21）。所以带登录态吃 403 时：先强制续期换一张票，再不行就按
// 游客取流——看播比维持登录态重要。
//
// 但要区分「这张票被拒」和「旧票的 403 迟到」：并发取流里另一路可能已经
// 续期成功，回来的 403 针对的是请求发出时的旧票。票已经换了就直接用新票
// 重试，不降级、不记冷却。
func (p *douyuProvider) douyuPlayData(ctx context.Context, roomID string, rate int, cdn string) (*douyuPlayData, error) {
	if strings.TrimSpace(roomID) == "" {
		return nil, fmt.Errorf("live: 斗鱼房间号为空")
	}

	login := p.douyuLoginActive()
	// 记下这次失败请求实际用的票。请求在飞的时候另一路可能已经续期成功，
	// 403 回来时 authCookieString() 已经不是这张票了；判断要不要重试、
	// 要不要降级，都得拿「这张票现在还在不在用」为准，而不是 renew 入口
	// 那一刻读到的票——那会把刚续好的账号当成冷却失败。
	usedCookie := p.authCookieString()
	data, err := p.douyuPlayAttempts(ctx, roomID, rate, cdn, login)
	if err == nil || !login || !errors.Is(err, ErrBlocked) {
		return data, err
	}

	// ticketSwapped 报告现在用的是不是另一张可用的登录票。
	ticketSwapped := func() bool {
		cur := p.authCookieString()
		return cur != usedCookie && douyuCookieHasLogin(cur)
	}

	renewed := ticketSwapped()
	if renewed {
		diag.L().Info().Str("room", roomID).Int("rate", rate).Str("cdn", cdn).Msg("斗鱼取流被旧票拒绝，票据已经换新，按登录态重试")
	} else {
		diag.L().Info().Str("room", roomID).Int("rate", rate).Str("cdn", cdn).Msg("斗鱼取流被登录态拒绝，尝试刷新票据")
		if rerr := p.douyuRenewAuth(ctx); rerr == nil {
			renewed = true
		} else if errors.Is(rerr, errDouyuRenewCooling) && ticketSwapped() {
			// 冷却来自并发的另一路：它已经把票换好了，同样值得直接重试。
			renewed = true
		}
	}
	lastTried := usedCookie
	if renewed {
		lastTried = p.authCookieString()
		data, err = p.douyuPlayAttempts(ctx, roomID, rate, cdn, true)
		if err == nil {
			return data, nil
		}
		if !errors.Is(err, ErrBlocked) {
			return nil, err
		}
	}

	guest, gerr := p.douyuPlayAttempts(ctx, roomID, rate, cdn, false)
	if gerr != nil {
		// 游客也过不去，说明是真空控或网络问题，把登录态那次的原因报上去。
		diag.L().Info().Str("room", roomID).Int("rate", rate).Str("cdn", cdn).Dict(diag.ErrField, diag.Err(gerr)).Msg("斗鱼游客兜底也失败")
		return nil, err
	}
	// 只有当前这张登录票真的被 403 拒过，才有证据说它失效。票在窗口里被
	// 换掉却没来得及用新票试（例如续期冷却返回后 ctx 已取消），此时降级
	// 会把一张可能可用的账号整体切到游客十分钟，没有证据支持。
	if last := p.authCookieString(); last == lastTried && douyuCookieHasLogin(last) {
		p.douyuMarkGuest()
	}
	return guest, nil
}

// douyuPlayAttempts 用同一种身份（登录 / 游客）取流；描述符过期时强制刷新重试一次。
//
// 每次真正打上游的取流请求都要过 limiter：一次 Stream 会并发打「档位 × 线路」
// 十几个请求，不过闸门就是一串齐发的上游请求。错误这里原样上抛，由
// Stream / StreamForPlayback 的出口统一走 douyuStreamErr 归档（中途归档会把
// 「换票重试 → 游客兜底 → 逐线路回退」这条自愈链卡在冷却上）。
func (p *douyuProvider) douyuPlayAttempts(ctx context.Context, roomID string, rate int, cdn string, login bool) (*douyuPlayData, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		form, did, err := p.douyuSign(ctx, roomID, rate, cdn, attempt > 0, login)
		if err != nil {
			lastErr = err
			continue
		}

		release, err := p.lim.acquire(ctx)
		if err != nil {
			return nil, err
		}
		body, err := p.api.postForm(ctx, "取流", fmt.Sprintf(douyuH5PlayURL, roomID),
			strings.NewReader(form), p.douyuHeaders(roomID, did, login))
		release()
		if err != nil {
			// 403/412/429（ErrBlocked）是上游点名让人停，不是「描述符过期」。
			// 再试一次只会把请求量翻倍，正好撞在最该收敛的时刻。
			if errors.Is(err, ErrBlocked) {
				return nil, err
			}
			lastErr = err
			continue
		}

		var payload douyuPlayResponse
		if err := json.Unmarshal(body, &payload); err != nil {
			lastErr = fmt.Errorf("解析取流响应: %w", err)
			continue
		}
		code := payload.Error
		if code == 0 {
			code = payload.Code
		}
		if code != 0 {
			// 业务错误里最常见的是「描述符过期」，重试一次能自愈
			lastErr = fmt.Errorf("斗鱼取流返回 error=%d msg=%s（rate=%d cdn=%s）", code, payload.Msg, rate, cdn)
			continue
		}
		if payload.Data == nil {
			lastErr = fmt.Errorf("斗鱼取流没有返回 data（rate=%d cdn=%s）", rate, cdn)
			continue
		}
		return payload.Data, nil
	}
	return nil, lastErr
}

// douyuLoginActive 报告这次请求该不该带登录态。
func (p *douyuProvider) douyuLoginActive() bool {
	if !douyuCookieHasLogin(p.authCookieString()) {
		return false
	}
	p.stateMu.Lock()
	defer p.stateMu.Unlock()
	return !time.Now().Before(p.guestUntil)
}

// douyuMarkGuest 在票据被判失效后切到游客取流一段时间。
func (p *douyuProvider) douyuMarkGuest() {
	p.stateMu.Lock()
	p.guestUntil = time.Now().Add(douyuGuestFallback)
	until := p.guestUntil
	p.stateMu.Unlock()
	diag.L().Info().Str("until", until.Format("15:04")).Msg("斗鱼登录票据不可用，先按游客取流")
}

// douyuRenewAuth 强制续期一次票据。
//
// 同时到达的十几个取流请求会一起失败，这里只让一个真去续：其余等它的
// 完成信号（可以被 ctx 打断），续完发现 cookie 换了就直接当成功。
// 冷却期内的重试直接放弃，别连着撞 passport。
func (p *douyuProvider) douyuRenewAuth(ctx context.Context) error {
	if p.forceRenew == nil {
		return errNoRenewNeeded{"没有续期实现"}
	}
	seen := p.authCookieString()

	p.renewMu.Lock()
	if wait := p.renewWait; wait != nil {
		p.renewMu.Unlock()
		select {
		case <-wait:
			if p.authCookieString() != seen {
				return nil
			}
			return errDouyuRenewCooling
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if p.authCookieString() != seen {
		p.renewMu.Unlock()
		return nil
	}
	if !p.renewAt.IsZero() && time.Since(p.renewAt) < douyuRenewCooldown {
		p.renewMu.Unlock()
		return errDouyuRenewCooling
	}
	done := make(chan struct{})
	p.renewWait = done
	p.renewMu.Unlock()

	err := p.forceRenew(ctx)

	p.renewMu.Lock()
	p.renewWait = nil
	// 冷却只属于失败。以前在尝试之前就盖上时间戳，成功的续期也把之后十分钟
	// 锁死：新票再被上游作废时没法再续一次，只能降级成游客看满十分钟。
	if err != nil {
		p.renewAt = time.Now()
	} else {
		p.renewAt = time.Time{}
	}
	p.renewMu.Unlock()
	close(done)
	return err
}

// douyuSign 生成 getH5PlayV1 的表单。
//
// Go 的 url.Values 会把 key 排序，而斗鱼只校验字段值，不校验顺序。
func (p *douyuProvider) douyuSign(ctx context.Context, roomID string, rate int, cdn string, force, login bool) (string, string, error) {
	enc, err := p.douyuEncryption(ctx, force, login)
	if err != nil {
		return "", "", err
	}

	ts := time.Now().Unix()
	suffix := ""
	if enc.isSpecial != 1 {
		// 非特殊房间的 auth 要把房间号和秒级时间戳拼进后缀
		suffix = roomID + strconv.FormatInt(ts, 10)
	}
	secret := enc.randStr
	for i := 0; i < enc.encTime; i++ {
		secret = douyuMD5(secret + enc.key)
	}

	form := url.Values{}
	form.Set("enc_data", enc.encData)
	form.Set("tt", strconv.FormatInt(ts, 10))
	form.Set("did", enc.did)
	form.Set("auth", douyuMD5(secret+enc.key+suffix))
	form.Set("cdn", cdn)
	form.Set("rate", strconv.Itoa(rate))
	form.Set("hevc", "0")
	form.Set("fa", "0")
	form.Set("ive", "0")
	form.Set("ver", "Douyu_new")
	form.Set("iar", "0")
	return form.Encode(), enc.did, nil
}

// douyuEncryption 取/复用加密描述符。
//
// 描述符和 did、请求身份都绑定：换 did 或从登录态切到游客（反之亦然）
// 都必须重新取一份，不能拿旧身份签的材料去发新身份的请求。
func (p *douyuProvider) douyuEncryption(ctx context.Context, force, login bool) (*douyuEncryption, error) {
	s := p.signer
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	did := p.did
	if !force && s.enc != nil && s.did == did && s.login == login &&
		now.Sub(s.fetched) < douyuEncCacheMax &&
		s.enc.expiryAt > now.Unix()+int64(douyuEncGuard/time.Second) &&
		s.enc.encTime >= 1 && s.enc.encTime <= 16 &&
		s.enc.key != "" && s.enc.randStr != "" && s.enc.encData != "" {
		return s.enc, nil
	}

	// 只有真的去取描述符时才占限流槽位：缓存命中不该白等一个 gap。
	// 这里不 wrap：风控归档放在整次取流的出口做一次（douyuStreamErr），
	// 免得刚进冷却就把同一次取流的重试卡在闸门上。
	release, err := p.lim.acquire(ctx)
	if err != nil {
		return nil, err
	}
	body, err := p.api.get(ctx, "取流签名", fmt.Sprintf(douyuEncryptionURL, did), p.douyuHeaders("", did, login))
	release()
	if err != nil {
		return nil, err
	}

	var payload struct {
		Error int    `json:"error"`
		Msg   string `json:"msg"`
		Data  *struct {
			Key       string `json:"key"`
			RandStr   string `json:"rand_str"`
			EncTime   int    `json:"enc_time"`
			EncData   string `json:"enc_data"`
			IsSpecial int    `json:"is_special"`
			ExpireAt  int64  `json:"expire_at"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析取流签名: %w", err)
	}
	if payload.Error != 0 {
		return nil, fmt.Errorf("斗鱼签名接口返回 error=%d msg=%s", payload.Error, payload.Msg)
	}
	d := payload.Data
	if d == nil || d.Key == "" || d.RandStr == "" || d.EncData == "" {
		return nil, fmt.Errorf("斗鱼签名接口没有返回有效参数")
	}
	if d.EncTime < 1 || d.EncTime > 16 {
		return nil, fmt.Errorf("斗鱼签名接口 enc_time 非法: %d", d.EncTime)
	}
	if d.ExpireAt <= now.Unix()+int64(douyuEncGuard/time.Second) {
		return nil, fmt.Errorf("斗鱼签名描述符已过期")
	}

	s.enc = &douyuEncryption{
		did:       did,
		key:       d.Key,
		randStr:   d.RandStr,
		encData:   d.EncData,
		encTime:   d.EncTime,
		isSpecial: d.IsSpecial,
		expiryAt:  d.ExpireAt,
	}
	s.fetched = now
	s.did = did
	s.login = login
	return s.enc, nil
}

// douyuHeaders 是取流相关请求的头。
//
// Cookie 里 did 必须一直在（dy_did / acf_did 两个都发，少一个会被判成
// 异常客户端）；登录之后再叠上登录字段，清晰度才按账号给。
func (p *douyuProvider) douyuHeaders(roomID, did string, login bool) header {
	referer := "https://www.douyu.com/"
	if roomID != "" {
		referer = "https://www.douyu.com/" + roomID
	}
	return header{
		"Accept":          "application/json, text/plain, */*",
		"Accept-Language": "zh-CN,zh;q=0.9,en;q=0.7",
		"Origin":          "https://www.douyu.com",
		"Referer":         referer,
		"Cookie":          p.douyuCookieHeader(did, login),
	}
}

// ---------------------------------------------------------------- 地址清洗

// douyuParsePlayURL 从取流响应里取一条能播的地址。
//
// 斗鱼的响应里没有格式参数可控（请求表单只有 enc_data / rate / cdn / hevc=0，
// 没有 format），所以**服务端给什么就是什么**。这里能做的是：把响应里所有
// 候选都收集起来，优先选 FLV。
//
// 为什么 FLV 优先：libmpv 的嵌入式用法强制自定义 io_open，mpv 因此关掉 hls
// 的连接复用（它自己的日志：「hls: Disabling http_persistent due to custom
// io_open」），HLS 每片新建 TCP+TLS，实测单片 380ms，追不上实时；FLV 是单条
// 长连接，没有这个问题。B 站就是因为一直走 HLS 才反复缓冲。
//
// 旧实现直接 return 第一个非空字段（rtmp_live），既不挑格式也不留日志——哪天
// 斗鱼换成下发 m3u8，会静默踩同一个坑。
func douyuParsePlayURL(data *douyuPlayData) (string, error) {
	live := strings.TrimSpace(html.UnescapeString(data.RtmpLive))

	var candidates []string
	if douyuIsPlayable(live) {
		candidates = append(candidates, live)
	}
	for _, base := range []string{
		strings.TrimSpace(html.UnescapeString(data.RtmpURL)),
		strings.TrimSpace(html.UnescapeString(douyuAnyString(data.FlvURL))),
	} {
		if base == "" || live == "" {
			continue
		}
		combined := strings.TrimRight(base, "/") + "/" + strings.TrimLeft(live, "/")
		if douyuIsPlayable(combined) {
			candidates = append(candidates, combined)
		}
	}
	for _, candidate := range []string{
		douyuAnyString(data.Player1),
		douyuAnyString(data.StreamURL),
		douyuAnyString(data.URL),
	} {
		value := strings.TrimSpace(html.UnescapeString(candidate))
		if douyuIsPlayable(value) {
			candidates = append(candidates, value)
		}
	}
	if flv := strings.TrimSpace(html.UnescapeString(douyuAnyString(data.FlvURL))); douyuIsDirectMedia(flv) {
		candidates = append(candidates, flv)
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("斗鱼取流响应里没有可播放地址")
	}

	best := candidates[0]
	for _, c := range candidates {
		if douyuIsFLVURL(c) && !douyuIsFLVURL(best) {
			best = c
		}
	}
	// 只记格式，不记地址（地址带签名）。
	diag.L().Debug().Int("candidates", len(candidates)).Bool("flv", douyuIsFLVURL(best)).
		Bool("hls", strings.Contains(strings.ToLower(best), ".m3u8")).Msg("斗鱼取流地址")
	return best, nil
}

// douyuIsFLVURL 判断地址是不是 FLV。
func douyuIsFLVURL(raw string) bool {
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		raw = raw[:i]
	}
	return strings.HasSuffix(strings.ToLower(raw), ".flv")
}

func douyuIsPlayable(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return false
	}
	switch parsed.Scheme {
	case "http", "https", "rtmp":
		return true
	default:
		return false
	}
}

func douyuIsDirectMedia(value string) bool {
	if !douyuIsPlayable(value) {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	path := strings.ToLower(parsed.Path)
	return strings.HasSuffix(path, ".flv") || strings.HasSuffix(path, ".m3u8") || strings.HasSuffix(path, ".mp4")
}

// douyuExpirePatch 是续期补丁：ws CDN 的直链只签 300 秒，
// 补 expire=0 让 CDN 按默认时长重新签发，避免播五分钟就断。
func douyuExpirePatch(rawURL string) string {
	if strings.Contains(rawURL, "expire=300") && strings.Contains(rawURL, "fcdn=ws") {
		return rawURL + "&expire=0"
	}
	return rawURL
}

// douyuVariantExpiry 读这条地址的失效时刻。
//
// CDN 到点会主动断开连接（实测 300 秒整），mpv 把「连接被关」当成文件播完，
// 画面就停在最后一帧。把失效时刻交出去，播放层就能提前换一份新地址。
func douyuVariantExpiry(rawURL string) time.Time {
	return expiryFromQuery(rawURL, "expire")
}

// ---------------------------------------------------------------- 小工具

func douyuMD5(value string) string {
	sum := md5.Sum([]byte(value))
	return hex.EncodeToString(sum[:])
}

func douyuRateLabel(rate douyuRate) string {
	name := strings.TrimSpace(rate.Name)
	if name == "" || strings.EqualFold(name, "default") {
		return "默认"
	}
	return name
}

// douyuIntOK 把 JSON 里的数字/字符串统一取成 int，并报告字段是否真的存在。
//
// 不能用 douyuInteger：它把「字段缺失」也返回 0，
// 而这里 0 是合法档位（原画的 rate 就是 0），必须区分。
func douyuIntOK(v any) (int, bool) {
	switch x := v.(type) {
	case nil:
		return 0, false
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return 0, false
		}
		return int(n), true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, false
		}
		return n, true
	}
	return 0, false
}

// douyuAnyString 把 JSON 里的 string/number 统一取成字符串。
func douyuAnyString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	}
	return ""
}

func douyuContains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// 编译期确认斗鱼实现了取流接口。
var (
	_ Streamer         = (*douyuProvider)(nil)
	_ PlaybackStreamer = (*douyuProvider)(nil)
)
