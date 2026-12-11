package live

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// 虎牙适配层：分区来自随包静态表，列表与搜索走两个公开的匿名接口。
// 协议细节已在线验证过，这里只保留数据层要用的部分，
// 并按本包的 cache / limiter / 错误分类重写。
const (
	huyaAreaTTL   = 30 * time.Minute
	huyaListTTL   = 15 * time.Second
	huyaSearchTTL = 60 * time.Second

	// 上游完全忽略 iPageSize，永远按 120 条/页返回，iTotalPage 也是按 120 算的。
	// 所以这里的“页”只是逻辑页，请求时要换算成上游页再切片。
	huyaUpstreamPageSize = 120

	// 与 UI 的 listPageSize 一致；调用方给 0 或超过上游单页容量时回落到它。
	huyaDefaultPageSize = 40

	huyaSearchRows = 20

	// 虎牙没有明确的验证码页，风控通常表现为 403 / 换验证页 / 空响应，
	// 冷却 60s 与 B 站保持同一节奏。
	huyaBlockCooldown = 60 * time.Second

	huyaLiveListURL = "https://live.huya.com/liveHttpUI/getLiveList"
	huyaSearchURL   = "https://search.cdn.huya.com/"
)

type huyaProvider struct {
	api    *apiClient
	areas  *cache[[]CategoryGroup]
	rooms  *cache[Page]
	search *cache[[]Room]
	lim    *limiter

	// 没有登录态。
	//
	// 虎牙的画质档位和弹幕在未登录态下同样下发：实测 6 个分类的在播房间，登录与未登录
	// 拿到的三档完全相同（原画 / 最高码率 / 标清），原画的 FLV 元数据是
	// 1440p，分片 CDN 对未登录请求同样返回 200；弹幕也照常收到。登录只换到头像和昵称，
	// 不值得再维护一套 webview。
	// 表情包是后台补的数据：拉一次存进 runtimeEmotes。
	// 失败 60 秒后再试，避免房间连不上时反复打接口。
	emoteTried atomic.Int64
}

func newHuya() *huyaProvider {
	p := &huyaProvider{
		// 虎牙接口要求 Referer 来自站内页面，缺了容易拿到空响应。
		api:    newAPIClient(Huya, "https://www.huya.com/"),
		areas:  newCache[[]CategoryGroup](),
		rooms:  newCache[Page](),
		search: newCache[[]Room](),
		// 关注刷新并发 6：6 个 worker 不会互相卡住。
		// 60ms 间隔只防同一瞬间齐发，风控冷却机制照常生效。
		lim: newLimiter("huya", refreshConcurrency, 60*time.Millisecond),
	}
	return p
}

func (p *huyaProvider) Platform() Platform { return Huya }

// Categories 返回分区树。数据是随包静态表，没有网络请求，也就没有限流。
func (p *huyaProvider) Categories(ctx context.Context) ([]CategoryGroup, error) {
	return p.areas.load(ctx, "all", huyaAreaTTL, func() ([]CategoryGroup, error) {
		return parseHuyaCategories()
	})
}

func (p *huyaProvider) Rooms(ctx context.Context, areaID string, page, size int) (Page, error) {
	gid, err := normalizeHuyaGID(areaID)
	if err != nil {
		return Page{}, err
	}
	if page < 1 {
		page = 1
	}
	if size <= 0 || size > huyaUpstreamPageSize {
		size = huyaDefaultPageSize
	}

	// 同一上游页内的不同逻辑页要各自切片，所以缓存键带上原始 page/size
	// 而不是上游页码。
	key := fmt.Sprintf("%s|%d|%d", gid, page, size)
	cached, err := p.rooms.load(ctx, key, huyaListTTL, func() (Page, error) {
		return huyaListPage(page, size, func(upstreamPage int) (huyaListBatch, error) {
			release, err := p.lim.acquire(ctx)
			if err != nil {
				return huyaListBatch{}, err
			}
			defer release()
			return p.fetchHuyaListBatch(ctx, gid, upstreamPage)
		})
	})
	if err != nil {
		return Page{}, err
	}
	// 缓存里的 Rooms 切片不能直接交出去，见 copyPageRooms。
	return copyPageRooms(cached), nil
}

func (p *huyaProvider) Search(ctx context.Context, keyword string) ([]Room, error) {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return nil, nil
	}
	return p.search.load(ctx, kw, huyaSearchTTL, func() ([]Room, error) {
		release, err := p.lim.acquire(ctx)
		if err != nil {
			return nil, err
		}
		defer release()

		q := url.Values{}
		q.Set("m", "Search")
		q.Set("do", "getSearchContent")
		q.Set("q", kw)
		q.Set("uid", "0")
		q.Set("v", "1")
		q.Set("typ", "-5") // -5 = 只看主播
		q.Set("livestate", "0")
		q.Set("rows", strconv.Itoa(huyaSearchRows))
		q.Set("start", "0")

		body, err := p.api.get(ctx, "搜索", huyaSearchURL+"?"+q.Encode(), header{
			"Referer": "https://www.huya.com/search/",
			"Origin":  "https://www.huya.com",
			"Accept":  "*/*",
		})
		if err != nil {
			return nil, p.wrap("搜索", err)
		}
		rooms, err := parseHuyaSearch(body)
		if err != nil {
			return nil, p.wrap("搜索", err)
		}
		return rooms, nil
	})
}

// wrap 把错误分成风控和上游业务错误两类。风控还要让 limiter 冷却，
// 否则下一次刷新的并发请求会继续撞在同一个风控上。
func (p *huyaProvider) wrap(op string, err error) error {
	return wrapUpstream(Huya, op, err, p.lim, huyaBlockCooldown)
}

/* ------------------------------------------------------------- 列表解析 */

// huyaLiveList 只声明用到的字段；iTotal 可能上百万，用 float 解析。
type huyaLiveList struct {
	PageNo    int              `json:"iPageNo"`
	PageSize  int              `json:"iPageSize"`
	Total     float64          `json:"iTotal"`
	TotalPage float64          `json:"iTotalPage"`
	Rooms     []map[string]any `json:"vList"`
}

// huyaListBatch 是上游一页解析后的样子：房间、总数、总页数。
type huyaListBatch struct {
	rooms     []Room
	total     float64
	totalPage int
}

// fetchHuyaListBatch 取一个上游页。
func (p *huyaProvider) fetchHuyaListBatch(ctx context.Context, gid string, pageNo int) (huyaListBatch, error) {
	q := url.Values{}
	q.Set("iGid", gid)
	q.Set("iPageNo", strconv.Itoa(pageNo))
	// 传了也不生效，显式带上只为对齐上游预期；真正决定页宽的是常量。
	q.Set("iPageSize", strconv.Itoa(huyaUpstreamPageSize))

	body, err := p.api.get(ctx, "直播列表", huyaLiveListURL+"?"+q.Encode(), nil)
	if err != nil {
		return huyaListBatch{}, p.wrap("直播列表", err)
	}
	batch, err := parseHuyaLiveList(body)
	if err != nil {
		return huyaListBatch{}, p.wrap("直播列表", err)
	}
	return batch, nil
}

// huyaListPage 把逻辑页换算成上游页，切出 [offset, offset+size) 这一段。
//
// 上游固定 120 条/页且不认 iPageSize，逻辑页因此可能横跨两个上游页：只按
// offset%120 在单页里切，跨过边界的那几间既不在本页也不在下一页的起点，
// 全局 120..149 这段会永远取不到（page=4、size=50 从下一页第 30 条开始，
// 中间 20 条沉在缝里）。所以跨页时多取一页拼起来再切；size ≤ 120，最多跨一页。
func huyaListPage(page, size int, fetch func(pageNo int) (huyaListBatch, error)) (Page, error) {
	offset := (page - 1) * size
	upstreamPage := offset/huyaUpstreamPageSize + 1
	start := offset % huyaUpstreamPageSize

	first, err := fetch(upstreamPage)
	if err != nil {
		return Page{}, err
	}
	rows, lastLen, lastPage := first.rooms, len(first.rooms), upstreamPage
	if start+size > huyaUpstreamPageSize {
		next, err := fetch(upstreamPage + 1)
		if err != nil {
			return Page{}, err
		}
		rows = append(rows, next.rooms...)
		lastLen, lastPage = len(next.rooms), upstreamPage+1
	}

	sliced, moreInBatch := huyaWindow(rows, start, size)
	hasMore := moreInBatch
	if !hasMore {
		// 这批已经切完，更多与否只能看总数：iTotalPage 最可靠，其次是 iTotal，
		// 两者都缺时退化成“最后一批满员”。
		fetched := (lastPage-1)*huyaUpstreamPageSize + lastLen
		switch {
		case first.totalPage > 0:
			hasMore = lastPage < first.totalPage
		case first.total > 0:
			hasMore = float64(fetched) < first.total
		default:
			hasMore = lastLen >= huyaUpstreamPageSize
		}
	}
	return Page{Rooms: sliced, HasMore: hasMore}, nil
}

// huyaWindow 从拼好的上游批里切出 [start, start+size)；
// 第二个返回值表示切完之后这批是否还有剩余。
func huyaWindow(rows []Room, start, size int) ([]Room, bool) {
	if start < 0 || size <= 0 || start >= len(rows) {
		return nil, false
	}
	end := start + size
	if end > len(rows) {
		end = len(rows)
	}
	return rows[start:end], end < len(rows)
}

// parseHuyaLiveList 解一个上游页。逻辑页的换算与跨页拼接在 huyaListPage，
// 这里只把一页解干净。
func parseHuyaLiveList(body []byte) (huyaListBatch, error) {
	var resp huyaLiveList
	if err := json.Unmarshal(body, &resp); err != nil {
		// 解不出来要看响应本身：验证页或空正文才是风控（bodyVerdict 判），
		// 是 JSON 却解不进结构体，说明上游换了字段类型，那是它的错——
		// 让整个平台冷却 60 秒既治不好，也会把别的请求一起挡在门外。
		if blocked, reason := bodyVerdict(body); blocked {
			return huyaListBatch{}, fmt.Errorf("%w: 直播列表%s: %v", ErrBlocked, reason, err)
		}
		return huyaListBatch{}, fmt.Errorf("直播列表响应结构变了: %v（%s）", err, snippet(body))
	}

	rooms := make([]Room, 0, len(resp.Rooms))
	for _, raw := range resp.Rooms {
		if room, ok := mapHuyaLiveRoom(raw); ok {
			rooms = append(rooms, room)
		}
	}
	return huyaListBatch{rooms: rooms, total: resp.Total, totalPage: int(resp.TotalPage)}, nil
}

func mapHuyaLiveRoom(raw map[string]any) (Room, bool) {
	roomID := huyaJSONString(raw["lProfileRoom"])
	if roomID == "" {
		return Room{}, false
	}
	nickname := huyaJSONString(raw["sNick"])
	if nickname == "" {
		nickname = "房间 " + roomID
	}
	title := huyaJSONString(raw["sIntroduction"])
	if title == "" {
		title = huyaJSONString(raw["sRoomName"])
	}
	return Room{
		Platform: Huya,
		RoomID:   roomID,
		Title:    strings.TrimSpace(title),
		Nickname: strings.TrimSpace(nickname),
		Cover:    httpsURL(huyaJSONString(raw["sScreenshot"])),
		Avatar:   httpsURL(huyaJSONString(raw["sAvatar180"])),
		Viewers:  int64(huyaJSONFloat(raw["lUserCount"])),
		// 列表接口直接带分区名，省一次请求
		Area: firstNonEmpty(huyaJSONString(raw["sGameFullName"]), huyaJSONString(raw["sGameHostName"])),
		Live: true, // 该接口只返回在播房间
	}, true
}

/* ------------------------------------------------------------- 搜索解析 */

// huyaSearch 的 response 是「结果集 id → 结果」的 map，键有 1/3/122/1024…
// 主播结果在 "1"（结构体），其它键有的直接是数组，所以只能逐个容错解析。
type huyaSearch struct {
	Header struct {
		Status int `json:"status"`
	} `json:"responseHeader"`
	Response map[string]json.RawMessage `json:"response"`
}

type huyaSearchSet struct {
	NumFound int              `json:"numFound"`
	Start    int              `json:"start"`
	Docs     []map[string]any `json:"docs"`
}

func parseHuyaSearch(body []byte) ([]Room, error) {
	var resp huyaSearch
	if err := json.Unmarshal(body, &resp); err != nil {
		// 同直播列表：验证页或空正文才是风控，能解成 JSON 只是字段变了
		// 就不该让整个平台冷却。
		if blocked, reason := bodyVerdict(body); blocked {
			return nil, fmt.Errorf("%w: 搜索%s: %v", ErrBlocked, reason, err)
		}
		return nil, fmt.Errorf("搜索响应结构变了: %v（%s）", err, snippet(body))
	}
	if resp.Header.Status != 0 {
		return nil, &UpstreamError{
			Platform: Huya,
			Op:       "搜索",
			Message:  fmt.Sprintf("responseHeader.status=%d", resp.Header.Status),
		}
	}

	sets := make([]json.RawMessage, 0, len(resp.Response))
	if raw, ok := resp.Response["1"]; ok {
		sets = append(sets, raw)
	} else {
		// 上游万一换了主播结果集的键名，就把所有结果集扫一遍。
		for _, raw := range resp.Response {
			sets = append(sets, raw)
		}
	}

	rooms := make([]Room, 0, huyaSearchRows)
	seen := make(map[string]struct{}, huyaSearchRows)
	for _, rawSet := range sets {
		var set huyaSearchSet
		// 数组形式的结果集解析会失败，跳过即可
		if err := json.Unmarshal(rawSet, &set); err != nil {
			continue
		}
		for _, doc := range set.Docs {
			room, ok := mapHuyaSearchRoom(doc)
			if !ok {
				continue
			}
			if _, dup := seen[room.RoomID]; dup {
				continue
			}
			seen[room.RoomID] = struct{}{}
			rooms = append(rooms, room)
		}
	}
	return rooms, nil
}

func mapHuyaSearchRoom(doc map[string]any) (Room, bool) {
	roomID := huyaJSONString(doc["room_id"])
	if roomID == "" {
		return Room{}, false
	}
	nickname := huyaJSONString(doc["game_nick"])
	if nickname == "" {
		nickname = "房间 " + roomID
	}
	return Room{
		Platform: Huya,
		RoomID:   roomID,
		Title:    strings.TrimSpace(huyaJSONString(doc["live_intro"])),
		Nickname: strings.TrimSpace(nickname),
		// 搜索结果不带直播截图，卡片会回落到占位图，这里不硬凑封面。
		Avatar: httpsURL(huyaJSONString(doc["game_avatarUrl180"])),
		Area:   firstNonEmpty(huyaJSONString(doc["game_name"]), huyaJSONString(doc["rec_game_name"])),
		Live:   huyaJSONBool(doc["gameLiveOn"]),
	}, true
}

/* ------------------------------------------------------------- 分区 id */

// normalizeHuyaGID 把分区 id 归一成接口的 iGid。
//
// 订阅里可能存着网页地址（https://www.huya.com/g/lol），而 iGid 只认数字；
// 静态分区表里有 slug→数字的映射，正好用来兜底。
func normalizeHuyaGID(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return "", fmt.Errorf("live: 虎牙分区 id 为空")
	}
	if i := strings.LastIndex(text, "/g/"); i >= 0 {
		text = text[i+3:]
	}
	if i := strings.IndexAny(text, "?#"); i >= 0 {
		text = text[:i]
	}
	text = strings.TrimPrefix(strings.Trim(text, "/"), "g_")
	// 走到这里还带 / 或 : 说明给的是别的页面地址，取不到分区段。
	if text == "" || strings.ContainsAny(text, "/:") {
		return "", fmt.Errorf("live: 虎牙分区 id %q 无法识别", raw)
	}
	if huyaIsDigits(text) {
		return text, nil
	}
	if id, ok := huyaSlugGID(text); ok {
		return id, nil
	}
	// 不是数字也不在分区表里：交给上游判断，错误会以 UpstreamError 上抛。
	return text, nil
}

func huyaIsDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

/* ------------------------------------------------------------- JSON 取值 */

// 虎牙同一字段有时是数字、有时是字符串；取严格类型会整页解析失败，
// 所以列表和搜索的房间都用 map[string]any + 柔性取值。

func huyaJSONString(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case float64:
		if value == float64(int64(value)) {
			return strconv.FormatInt(int64(value), 10)
		}
		return strconv.FormatFloat(value, 'f', -1, 64)
	case json.Number:
		return value.String()
	case bool:
		if value {
			return "1"
		}
		return "0"
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", value)
	}
}

// huyaJSONFloat 读人气值：常见 2.52e+06 这类科学计数法，也可能被包成字符串。
func huyaJSONFloat(v any) float64 {
	switch value := v.(type) {
	case float64:
		return value
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return 0
		}
		return f
	case json.Number:
		f, err := value.Float64()
		if err != nil {
			return 0
		}
		return f
	case bool:
		if value {
			return 1
		}
		return 0
	default:
		return 0
	}
}

func huyaJSONBool(v any) bool {
	switch value := v.(type) {
	case bool:
		return value
	case float64:
		return value != 0
	case string:
		text := strings.ToLower(strings.TrimSpace(value))
		return text == "1" || text == "true"
	default:
		return false
	}
}
