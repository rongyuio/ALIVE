package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	biblib "github.com/rongyuio/bilibili"
	bilibiliLive "github.com/rongyuio/bilibili/live"
	bilibiliSearch "github.com/rongyuio/bilibili/search"
)

// B 站适配层：协议、Cookie、WBI、错误解码全部交给 github.com/rongyuio/bilibili，
// 这里只做参数归一化、缓存、限流和字段映射。
const (
	biliPageSize   = 40
	biliAreaTTL    = 30 * time.Minute
	biliListTTL    = 15 * time.Second
	biliSearchWait = 400 * time.Millisecond
	biliCoverWidth = 480

	// bilibiliBlockCooldown 是账号被上游点名（验证页、-352 风控校验失败）
	// 之后整个平台静默多久。接口限速不走这一条，见 biliThrottle。
	bilibiliBlockCooldown = 60 * time.Second

	// biliThrottle 是撞上上游拒绝之后放慢节奏多久。
	//
	// 实测（2026-12-03，同一账号同时开着 Edge 和 Chrome，两个账号都正常进
	// 直播间秒开）：`get_status_info_by_uids` 回
	// `{"code":-412,"message":"request was banned","ttl":1}`，而同一瞬间
	// get_info、getRoomBaseInfo、master/url、getRoomPlayInfo 全是 200。
	// 按账号风控冷 60 秒会让一次接口拒绝连坐用户的主动操作：取流排在同一个
	// 闸门后面，进直播间就变成「风控冷却中」。慢下来就够了。
	biliThrottle = 30 * time.Second

	// biliAvatarSize 是头像请求的边长。头像最大画到 40 DIP（关注列表），
	// 高 DPI 下 2 倍也只有 80 像素；120 留余量，同时避开上游默认的 480 宽。
	biliAvatarSize = 120
)

type bilibiliProvider struct {
	api   *biblib.Client
	lc    *bilibiliLive.Client
	sc    *bilibiliSearch.Client
	areas *cache[[]CategoryGroup]
	rooms *cache[Page]
	// faces 缓存主播头像。getRoomBaseInfo 不给 face，而唯一同时给 uid 和
	// face 的 get_status_info_by_uids 已被上游整条拦掉，头像只能按 uid 单独
	// 取一次。头像不会变，所以这个缓存取得很长，只在进直播间那条路上补。
	faces *cache[string]
	lim   *limiter
	// auth 是扫码登录；它和取流共用上面这个 api 会话。
	auth *qrAuth
}

func newBilibili() *bilibiliProvider {
	api := biblib.New()
	// 库自己的会话不可见，计时只能夹在它的 transport 上：没有这一条，
	// B 站的每一次请求在日志里都是空白（见 nettime.go）。
	wrapRestyTiming(api, Bilibili)
	search := biblib.New()
	wrapRestyTiming(search, Bilibili)
	p := &bilibiliProvider{
		api: api,
		lc:  bilibiliLive.New(api),
		// 搜索必须用独立会话：直播接口会下发 buvid3 等 Cookie，
		// 同一会话里再搜会稳定返回空 result。
		sc:    bilibiliSearch.New(search),
		areas: newCache[[]CategoryGroup](),
		rooms: newCache[Page](),
		faces: newCache[string](),
		// 关注刷新并发：前台 6 个 worker，后端不限流。
		// 平台限流器开到 6 并发，刷新时 6 个 worker 不会互相卡住。
		// 60ms 只用来避免同一瞬间把 6 个请求一起打出去。撞上真风控
		// （-352 / 验证页）时 block() 仍会把整个平台冷下来；接口限速
		// （-412）只让 throttle() 放慢节奏，不连坐别处的请求。
		lim: newLimiter("bilibili", refreshConcurrency, 60*time.Millisecond),
	}
	p.auth = newBiliAuth(p)
	return p
}

func (p *bilibiliProvider) Platform() Platform { return Bilibili }

func (p *bilibiliProvider) Categories(ctx context.Context) ([]CategoryGroup, error) {
	return p.areas.load(ctx, "all", biliAreaTTL, func() ([]CategoryGroup, error) {
		release, err := p.lim.acquire(ctx)
		if err != nil {
			return nil, err
		}
		defer release()

		areas, err := p.lc.GetLiveAreaList(ctx)
		if err != nil {
			return nil, p.wrap("分区树", err)
		}

		groups := make([]CategoryGroup, 0, len(areas))
		for _, g := range areas {
			if len(g.List) == 0 {
				continue
			}
			parentID := strconv.Itoa(g.ID)
			cats := make([]Category, 0, len(g.List))
			for _, sub := range g.List {
				childID := strings.TrimSpace(sub.ID)
				if childID == "" {
					continue
				}
				pid := strings.TrimSpace(sub.ParentID)
				if pid == "" {
					pid = parentID
				}
				cats = append(cats, Category{
					ID:   pid + "_" + childID,
					Name: strings.TrimSpace(sub.Name),
				})
			}
			if len(cats) == 0 {
				continue
			}
			groups = append(groups, CategoryGroup{
				ID:         parentID,
				Name:       strings.TrimSpace(g.Name),
				Categories: cats,
			})
		}
		return groups, nil
	})
}

func (p *bilibiliProvider) Rooms(ctx context.Context, areaID string, page, size int) (Page, error) {
	if page < 1 {
		page = 1
	}
	if size <= 0 || size > 50 {
		size = biliPageSize
	}
	parent, child, err := splitAreaID(areaID)
	if err != nil {
		return Page{}, err
	}

	key := fmt.Sprintf("%d|%d|%d|%d", parent, child, page, size)
	return p.rooms.load(ctx, key, biliListTTL, func() (Page, error) {
		release, err := p.lim.acquire(ctx)
		if err != nil {
			return Page{}, err
		}
		defer release()

		list, err := p.lc.GetLiveAreaRoomList(ctx, bilibiliLive.GetLiveAreaRoomListParam{
			ParentAreaID: parent,
			AreaID:       child,
			Page:         page,
			PageSize:     size,
		})
		if err != nil {
			return Page{}, p.wrap("直播列表", err)
		}

		rooms := make([]Room, 0, len(list))
		for _, r := range list {
			if r.RoomID <= 0 {
				continue
			}
			rooms = append(rooms, Room{
				Platform: Bilibili,
				RoomID:   strconv.FormatInt(r.RoomID, 10),
				Title:    strings.TrimSpace(r.Title),
				Nickname: strings.TrimSpace(r.Uname),
				Cover:    biliImage(firstNonEmpty(r.Cover, r.UserCover, r.SystemCover)),
				Avatar:   biliAvatar(r.Face),
				Viewers:  int64(r.Online),
				Area:     firstNonEmpty(r.AreaV2Name, r.AreaName, r.ParentName),
				Live:     true, // 该接口只返回在播房间
			})
		}
		// 上游没有总数也没有 has_more：满页即认为还有下一页。
		return Page{Rooms: rooms, HasMore: len(list) >= size}, nil
	})
}

func (p *bilibiliProvider) Search(ctx context.Context, keyword string) ([]Room, error) {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return nil, nil
	}
	release, err := p.lim.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	param := bilibiliSearch.CategorySearchParam{
		SearchType: "live_room",
		Keyword:    kw,
		Page:       1,
	}
	result, err := p.sc.CategorySearch(ctx, param)
	if err != nil {
		return nil, p.wrap("搜索", err)
	}
	// 库在 HTTP 200 且 data 缺失 / 为 null 时返回 (nil, nil)。搜索跑在界面
	// 后台 goroutine 上，下面任何一次 result.Result 都是 nil 解引用，
	// panic 没有 recover，会带走整个进程。
	if result == nil {
		return nil, &UpstreamError{
			Platform: Bilibili, Op: "搜索",
			Message: "上游没有返回搜索结果",
		}
	}

	// 上游偶发返回 code=0、numResults>0 但 result 为空（限流/瞬态）。
	// 直接透给 UI 会显示「无结果」，等一小会儿重试一次。
	if biliEmptyResult(result.Result) && result.NumResults > 0 {
		select {
		case <-time.After(biliSearchWait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if retry, err := p.sc.CategorySearch(ctx, param); err == nil && retry != nil {
			result = retry
		}
	}
	if biliEmptyResult(result.Result) {
		return []Room{}, nil
	}

	// live_room 的 result 正常是数组，个别情况会回落成 {live_room: [...]}。
	var items []*bilibiliSearch.CategorySearchLiveRoomItem
	if err := json.Unmarshal(result.Result, &items); err != nil {
		var wrapped bilibiliSearch.CategorySearchLiveResult
		if err := json.Unmarshal(result.Result, &wrapped); err != nil {
			return nil, p.wrap("搜索解析", err)
		}
		items = wrapped.LiveRoom
	}

	rooms := make([]Room, 0, len(items))
	for _, item := range items {
		if item == nil || item.RoomID <= 0 {
			continue
		}
		rooms = append(rooms, Room{
			Platform: Bilibili,
			RoomID:   strconv.Itoa(item.RoomID),
			Title:    stripTags(item.Title),
			Nickname: stripTags(item.Uname),
			Cover:    biliImage(firstNonEmpty(item.Cover, item.UserCover)),
			Avatar:   biliAvatar(item.Uface),
			Viewers:  int64(item.Online),
			Area:     item.CateName,
			Live:     item.LiveStatus == 1,
		})
	}
	return rooms, nil
}

// biliEmptyResult 报告搜索结果的 result 字段是不是空的。
//
// 库把 result 原样留在 RawMessage 里，空值有三种写法：字段缺失（0 字节）、
// null（4 字节）、[]（2 字节）。拿 len(raw)==0 判空只挡得住第一种，另外两种
// 字节数都不是 0，会一路走到解析，把「上游没给结果」当成「有结果、只是解不出房间」。
func biliEmptyResult(raw json.RawMessage) bool {
	switch strings.TrimSpace(string(raw)) {
	case "", "null", "[]":
		return true
	}
	return false
}

// wrap 把库的错误分三类：账号被点名（冻结平台）、接口限速（放慢节奏）、
// 上游业务错误。
//
// biblib 三个客户端不返回我们的 sentinel，认拒绝只能看它自己的结构化错误：
// HTTPError 的状态码、Error 的业务码。**不要退回文案匹配**——库的传输错误
// 是 *url.Error，文本里带着完整 URL，而 `room_id=6154037` 这种房间号本身
// 就含 "403"：`strings.Contains(msg, "403")` 会把一次普通超时判成风控。
func (p *bilibiliProvider) wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	switch biliVerdictOf(err) {
	case biliVerdictBlocked:
		p.lim.block(bilibiliBlockCooldown)
		return blockedError(op, fmt.Errorf("%w: %s", ErrBlocked, err.Error()))
	case biliVerdictThrottled:
		p.lim.throttle(biliThrottle)
		return blockedError(op, fmt.Errorf("%w: %s", ErrBlocked, err.Error()))
	}
	return wrapUpstream(Bilibili, op, err, p.lim, bilibiliBlockCooldown)
}

// biliVerdict 是一次上游拒绝的性质。
//
// 分两档而不是一档，因为「该罚谁」不一样：账号被上游点名时再打只会加重，
// 该冻结整个平台；接口嫌我们打得密时慢一点就好，而用户在别的接口上的主动
// 操作全程无辜，不该陪葬。
type biliVerdict int

const (
	biliVerdictOK biliVerdict = iota
	biliVerdictBlocked
	biliVerdictThrottled
)

// biliVerdictOf 认 B 站的拒绝，只看结构化来源。
//
// HTTP 412 分两档，判据是响应体：
//   - `{"code":-412,"message":"request was banned"}` 是接口限速。这个接口这次
//     不服务，而同一账号在同一时刻用浏览器进直播间秒开、取流接口也全 200，
//     放慢节奏就好；冻结整个平台会把用户在别处的主动操作一起堵死。
//   - 验证页是 HTML，解不出 -412，那是账号被点名，再打只会加重，该冻结。
//
// 两者的状态码完全相同，所以「库把响应体交出来」是这里的前提
// （v0.15.0 的 HTTPError.Body）。
//
// 没有响应体时按限速处理：误判冻结会让用户的操作陪葬，误判限速只是多打几次。
func biliVerdictOf(err error) biliVerdict {
	if httpErr, ok := errors.AsType[*biblib.HTTPError](err); ok {
		switch httpErr.StatusCode {
		case 403, 419, 429:
			return biliVerdictBlocked
		case 412:
			if bili412IsThrottle(httpErr.Body) {
				return biliVerdictThrottled
			}
			return biliVerdictBlocked
		}
	}
	if apiErr, ok := errors.AsType[biblib.Error](err); ok {
		switch apiErr.Code {
		case -352:
			return biliVerdictBlocked
		case -412:
			return biliVerdictThrottled
		}
	}
	return biliVerdictOK
}

// bili412IsThrottle 判断一个 412 是接口限速还是账号被点名。
//
// 上游限速的响应体恒为 JSON 信封 {"code":-412,...}；验证页是没有 code 的
// HTML，解析必然失败。空响应体按限速处理，理由见 biliVerdictOf。
func bili412IsThrottle(body []byte) bool {
	if len(body) == 0 {
		return true
	}
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return false
	}
	return envelope.Code == -412
}

// splitAreaID 把 "父_子" 拆成两个 id；只给子分区时父分区传 0（库表示不限）。
func splitAreaID(id string) (parent, child int64, err error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return 0, 0, fmt.Errorf("live: 分区 id 为空")
	}
	if i := strings.IndexByte(id, '_'); i > 0 {
		parent, err = strconv.ParseInt(id[:i], 10, 64)
		if err != nil {
			return 0, 0, fmt.Errorf("live: 分区 id %q 格式错误", id)
		}
		child, err = strconv.ParseInt(id[i+1:], 10, 64)
		if err != nil {
			return 0, 0, fmt.Errorf("live: 分区 id %q 格式错误", id)
		}
		return parent, child, nil
	}
	child, err = strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("live: 分区 id %q 格式错误", id)
	}
	return 0, child, nil
}

var tagPattern = regexp.MustCompile(`<[^>]+>`)

func stripTags(s string) string {
	return strings.TrimSpace(tagPattern.ReplaceAllString(s, ""))
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func httpsURL(raw string) string {
	raw = strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(raw, "//"):
		return "https:" + raw
	case strings.HasPrefix(raw, "http://"):
		return "https://" + strings.TrimPrefix(raw, "http://")
	}
	return raw
}

// biliImage 给封面加上宽度参数：列表卡片用 480 宽足够，
// 比原图少一个数量级的流量。已经有 @ 参数的地址不再追加。
func biliImage(raw string) string {
	u := httpsURL(raw)
	if u == "" || strings.Contains(u, "@") {
		return u
	}
	return fmt.Sprintf("%s@%dw.webp", u, biliCoverWidth)
}

// biliAvatar 把头像地址改写成一枚静态小图。
//
// 上游的 face 自带 `@480w.webp`。源图是 GIF 的头像（B 站允许动图头像）会因为
// 这个参数被 CDN 转成动画 WebP，而 Go 的 webp 解码器只认单帧 VP8/VP8L，
// 整张图直接解不出来——界面上就是永远停在字母占位。换成 `.jpg` 取的是首帧
// 静态图，顺带把 480 宽降到头像真正需要的尺寸。
func biliAvatar(raw string) string {
	u := httpsURL(raw)
	if u == "" {
		return ""
	}
	if i := strings.IndexByte(u, '@'); i >= 0 {
		u = u[:i]
	}
	return fmt.Sprintf("%s@%dw_%dh.jpg", u, biliAvatarSize, biliAvatarSize)
}
