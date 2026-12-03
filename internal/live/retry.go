package live

import (
	"context"
	"time"
)

// BlockedRetryDelay 是偶发拒绝之后的重试间隔。
//
// 不设成 0：被拒之后立刻重发，和旧代码「被拒了就继续打」是同一个毛病，
// 只是看起来体面一点。400ms 够让一次限速窗口滑过去，又不至于让用户等着。
const BlockedRetryDelay = 400 * time.Millisecond

// RetryBlocked 在「被上游偶发拒绝」之后重试一次。
//
// 为什么是一次：412 实测是时间性的——同一秒交替发两个请求，一个 200、一个 412。
// 一次就放弃等于把这一位主播判死刑；而重试多了就是自己往枪口上撞，把偶发拒绝
// 变成持续拒绝。真正该冷的是持续拒绝，那由 limiter 的连续计数负责（见 block）。
//
// 只对 ErrBlocked 生效：超时、连接失败这些不该在这里重试——它们要么已经在
// 自己的预算里定过价，要么重试也只是再等一遍同样的时间。
func RetryBlocked[T any](ctx context.Context, call func(context.Context) (T, error)) (T, error) {
	v, err := call(ctx)
	if err == nil || !IsBlocked(err) || ctx.Err() != nil {
		return v, err
	}

	timer := time.NewTimer(BlockedRetryDelay)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return v, err
	}
	return call(ctx)
}
