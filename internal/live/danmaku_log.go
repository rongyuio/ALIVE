package live

import (
	"time"

	"alive/internal/diag"
)

// danmakuDrop 记一次弹幕连接断开，四个平台共用这一份。
//
// 弹幕的实现是每个平台一条「连上 → 读到断开 → 退避 → 再连」的主循环，而断开
// 那一句原本是 `diag.L().Debug()`，默认级别是 info：它从来没有落过盘。于是
// 「弹幕偶发断开连不上」在日志里零痕迹——上层只看得见连上的那一次（ui 的
// danmaku.connect），断开在哪、断了几次、有没有连回来，全在下探不到的 debug
// 里。四条循环各写一遍也迟早会漂，所以判据只有这一处。
//
// lived 是这次连接活了多久，它是分诊的第一刀：连上几秒就断是鉴权或风控，挂了
// 两小时才断是链路抖动。attempt 是本次会话的第几次重连，配合 retry 就能直接
// 读出「是偶发一次，还是在死循环里重连」。房间字段已经带着平台
// （`bilibili|6154037`），不再单独记一遍。
func danmakuDrop(room string, lived time.Duration, attempt int, retry time.Duration, err error) {
	diag.L().Info().
		Str(diag.Event, diag.EvDanmakuDrop).
		Str(diag.Room, room).
		Int(diag.Attempt, attempt).
		Int64(diag.LivedMS, lived.Milliseconds()).
		Int64(diag.RetryMS, retry.Milliseconds()).
		Dict(diag.ErrField, diag.Err(err)).
		Msg("弹幕断开")
}
