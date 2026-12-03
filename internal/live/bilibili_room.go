package live

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	biblib "github.com/rongyuio/bilibili"
	bilibiliLive "github.com/rongyuio/bilibili/live"
)

// B 站房间信息：一次 getRoomBaseInfo 拿全。
//
// 以前是两跳：get_info 换 uid，再 get_status_info_by_uids 按 uid 查状态。
// 2026-12-03 起第二跳被上游拦死——匿名 curl、补全浏览器 header、换 UA，
// 一律回 `HTTP 412 {"code":-412,"message":"request was banned","ttl":1}`
// （正文是 HTML 验证页），而同一时刻 get_info、getRoomBaseInfo、master/url、
// getRoomPlayInfo 全是 200，同一账号在 Edge 里进直播间秒开。被拦的是**这个
// 接口**，不是账号、也不是请求密度：顺序单发同样 412。
//
// 关注刷新整轮都靠它，于是 48 个房间全挂，还被当成平台风控去冻结取流。
//
// getRoomBaseInfo 给的是同一批字段（标题、昵称、封面、分区、人气、
// live_status、背景图），一次能带一百个 room_ids，所以刷新从「每房间两次
// 请求」变成「整轮一次」。头像（face）它不给，patchFollowFrom 会保留旧值。
const biliBaseInfoURL = "https://api.live.bilibili.com/xlive/web-room/v1/index/getRoomBaseInfo"

// biliBaseInfoBatch 是一次请求最多带多少个 room_ids。
// 实测 48 个一次成功（34KB）；留余量，超出的分片。
const biliBaseInfoBatch = 100

// RoomBasics 批量查房间状态，供关注刷新一次拿全。
//
// 返回的 key 是调用方传进来的原始字符串，查不到的房间不在返回值里。
func (p *bilibiliProvider) RoomBasics(ctx context.Context, roomIDs []string) (map[string]Room, error) {
	ids := make([]int64, 0, len(roomIDs))
	keep := make(map[int64]string, len(roomIDs))
	for _, raw := range roomIDs {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		ids = append(ids, id)
		keep[id] = raw
	}
	if len(ids) == 0 {
		return nil, nil
	}

	out := make(map[string]Room, len(ids))
	for start := 0; start < len(ids); start += biliBaseInfoBatch {
		end := start + biliBaseInfoBatch
		if end > len(ids) {
			end = len(ids)
		}
		items, err := p.roomBaseInfo(ctx, ids[start:end])
		if err != nil {
			return out, err
		}
		for _, id := range ids[start:end] {
			if item, ok := items[id]; ok {
				out[keep[id]] = biliRoomFromBase(item)
			}
		}
	}
	return out, nil
}

// RoomInfo 查单个房间。走同一条接口，短号先换成长号再查一次。
func (p *bilibiliProvider) RoomInfo(ctx context.Context, roomID string) (Room, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(roomID), 10, 64)
	if err != nil || id <= 0 {
		return Room{}, &UpstreamError{
			Platform: Bilibili, Op: "房间信息",
			Message: fmt.Sprintf("房间号 %q 不合法", roomID),
		}
	}

	items, err := p.roomBaseInfo(ctx, []int64{id})
	if err != nil {
		return Room{}, err
	}
	if item, ok := items[id]; ok {
		return p.roomWithFace(ctx, item), nil
	}

	// getRoomBaseInfo 只认长房间号。短号（签约主播常见）先换一次再查，
	// 这一步会多一次请求，但只在短号上发生。
	real, err := p.realRoomID(ctx, id)
	if err != nil {
		return Room{}, err
	}
	if real == id {
		return Room{}, &UpstreamError{
			Platform: Bilibili, Op: "房间详情",
			Message: fmt.Sprintf("上游没有返回房间 %d 的信息", id),
		}
	}
	items, err = p.roomBaseInfo(ctx, []int64{real})
	if err != nil {
		return Room{}, err
	}
	if item, ok := items[real]; ok {
		return p.roomWithFace(ctx, item), nil
	}
	return Room{}, &UpstreamError{
		Platform: Bilibili, Op: "房间详情",
		Message: fmt.Sprintf("上游没有返回房间 %d 的信息", real),
	}
}

// roomBaseInfo 发一次 getRoomBaseInfo，结果按长房间号索引。
func (p *bilibiliProvider) roomBaseInfo(ctx context.Context, ids []int64) (map[int64]bilibiliLive.GetRoomBaseInfoItem, error) {
	release, err := p.lim.acquire(ctx)
	if err != nil {
		return nil, err
	}
	res, err := biblib.Execute[*bilibiliLive.GetRoomBaseInfoResult](ctx, p.api,
		"GET", biliBaseInfoQuery(ids), nil)
	release()
	if err != nil {
		return nil, p.wrap("房间详情", err)
	}
	// data 缺失时库返回 (nil, nil)，判 err 不够。
	if res == nil {
		return nil, nil
	}
	out := make(map[int64]bilibiliLive.GetRoomBaseInfoItem, len(res.ByRoomIDs))
	for key, item := range res.ByRoomIDs {
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || id <= 0 {
			id = item.RoomID
		}
		out[id] = item
	}
	return out, nil
}

// biliFaceTTL 是主播头像的缓存时长。头像不常改，一周一换已经算勤的。
const biliFaceTTL = 7 * 24 * time.Hour

// roomWithFace 给 baseinfo 的结果补上头像。
//
// getRoomBaseInfo 只给 uid，不给 face；而唯一同时给这两样的
// get_status_info_by_uids 已被上游整条拦掉（见文件头）。所以头像单独取：
// **只在这一条路上补**，不在关注刷新的批量路径里补——刷新是几十个房间一起
// 打的形状，为了一张头像再打几十个请求正是我们要摆脱的东西。
//
// 进直播间时会走这里，补到的头像由 applyRoomMeta 写回关注记录
// （patchFollowFrom 只在非空时覆盖），下一次批量刷新就不用再补了。
func (p *bilibiliProvider) roomWithFace(ctx context.Context, item bilibiliLive.GetRoomBaseInfoItem) Room {
	room := biliRoomFromBase(item)
	room.Avatar = p.biliFace(ctx, item.UID)
	return room
}

// biliFace 按 uid 取主播头像，取不到就留空，不算这次查询失败。
func (p *bilibiliProvider) biliFace(ctx context.Context, uid int64) string {
	if uid <= 0 {
		return ""
	}
	raw, err := p.faces.load(strconv.FormatInt(uid, 10), biliFaceTTL, func() (string, error) {
		release, err := p.lim.acquire(ctx)
		if err != nil {
			return "", err
		}
		info, err := p.lc.GetMasterInfo(ctx, bilibiliLive.GetMasterInfoParam{UID: uid})
		release()
		if err != nil {
			return "", p.wrap("主播信息", err)
		}
		if info == nil {
			return "", nil
		}
		return info.Info.Face, nil
	})
	if err != nil {
		return ""
	}
	return biliAvatar(raw)
}

// realRoomID 把短号换成长房间号。
// get_info 是唯一能拿到这层映射的匿名接口；它没被拦，仍然可用。
func (p *bilibiliProvider) realRoomID(ctx context.Context, id int64) (int64, error) {
	release, err := p.lim.acquire(ctx)
	if err != nil {
		return 0, err
	}
	info, err := p.lc.GetLiveRoomInfo(ctx, bilibiliLive.GetLiveRoomInfoParam{RoomID: int(id)})
	release()
	if err != nil {
		return 0, p.wrap("房间信息", err)
	}
	if info == nil || info.RoomID <= 0 {
		return id, nil
	}
	return int64(info.RoomID), nil
}

// biliRoomFromBase 把一条 getRoomBaseInfo 结果摊成 Room。
func biliRoomFromBase(item bilibiliLive.GetRoomBaseInfoItem) Room {
	realID := strconv.FormatInt(item.RoomID, 10)
	return Room{
		Platform: Bilibili,
		RoomID:   realID,
		Title:    item.Title,
		Nickname: item.Uname,
		Cover:    biliImage(item.Cover),
		Viewers:  item.Online,
		Area:     item.AreaName,
		// 只有 live_status==1 才算直播中；2 是轮播，界面按未开播处理。
		Live: item.LiveStatus == 1,
		// 房间背景图：主播自己设的那张。B 站播放页拿它铺黑边底。
		Background: biliBackground(item.Background),
	}
}

// biliBaseInfoQuery 拼 getRoomBaseInfo 的 query。
//
// 库的 GetRoomBaseInfo 这条走不通：`room_ids` 必须**重复出现**
// （`room_ids=1&room_ids=2`），逗号形态回 `-400 请求错误`；少了 `req_biz`
// 也是同一个 -400。两个形状都在 2026-12-03 实测过，所以这里自己拼 query，
// 参数与网页端一致。
func biliBaseInfoQuery(ids []int64) string {
	var b strings.Builder
	b.WriteString(biliBaseInfoURL)
	b.WriteString("?req_biz=web_room_componet")
	for _, id := range ids {
		b.WriteString("&room_ids=")
		b.WriteString(strconv.FormatInt(id, 10))
	}
	return b.String()
}

// biliBackground 是房间背景图的地址。
//
// 和封面不同，这里不追加 @480w：背景要放大到整个舞台、还要被重度模糊，
// 太小的源图放大后会糊成一块。原图多大就多大，反正只下载一次。
func biliBackground(raw string) string { return httpsURL(raw) }

// 编译期确认 B 站满足 RoomInfoer 和 RoomBasicser。
var (
	_ RoomInfoer   = (*bilibiliProvider)(nil)
	_ RoomBasicser = (*bilibiliProvider)(nil)
)
