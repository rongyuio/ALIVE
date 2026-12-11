package live

import (
	"context"
	"fmt"
	"sync"
	"time"

	"alive/internal/diag"
)

// refreshConcurrency 是关注列表刷新的前台 worker 数，值为 6。各平台限流器的
// 并发不低于它，否则刷新会卡在平台闸门上——6 个 worker 要一直跑满。
const refreshConcurrency = 6

const (
	// blockStrikes 是「连续被拒几次才冷却整个平台」。1 会让一次偶发的 412
	// 静默整平台一分钟；无穷会让持续风控下的请求一直往外打。
	blockStrikes = 2
	// blockWindow 是这些拒绝算作「同一串」的时间窗。
	blockWindow = 30 * time.Second
	// slowFactor 是限速期把请求间隔放大几倍。B 站 6 并发齐发 48 个 uid 实测
	// 47 个被拒（-412 request was banned）；同一批改成间隔 250ms 也只捞回
	// 一部分——那个接口后来整条被拦，所以放慢只是把压力摊开，不是解药
	// （解药是换接口，见 bilibili_room.go）。60ms × 4 = 240ms。
	slowFactor = 4
)

// limiter 控制一个平台的请求节奏：最多若干并发，两次请求之间至少间隔 gap；
// 被风控后进入冷却期，冷却结束前所有请求都在这里等。
type limiter struct {
	// name 只用来记日志：排队排了多久必须知道是哪个平台的闸门。
	name string

	gap time.Duration
	sem chan struct{}

	mu   sync.Mutex
	next time.Time // 下一次可以发请求的时间
	cool time.Time // 风控冷却截止时间

	// slow 是「接口拒绝」的降速截止时间。-412 request was banned 这类回复
	// 说的是某个接口这次不服务，不是账号被风控。冻结整个平台会把用户在
	// 别的接口上的主动操作一起堵死：取流和关注刷新共用这条闸门，刷新被拒
	// 一次，进直播间就跟着「风控」了。
	slow time.Time
	// lastBlock / strikes 是「被上游拒了」的连续计数：单次拒绝不冷却整个
	// 平台，连续两次才冷。见 block。
	lastBlock time.Time
	strikes   int
}

func newLimiter(name string, concurrency int, gap time.Duration) *limiter {
	if concurrency < 1 {
		concurrency = 1
	}
	return &limiter{name: name, gap: gap, sem: make(chan struct{}, concurrency)}
}

// acquire 等到可以发请求，返回的 release 必须在请求结束后调用。
//
// 排队等多久要记：一次刷新精确等于「房间数 / 6 × (15s + 20s)」时，那些秒数
// 可能全花在这道闸门上而不是网络上——两种情况在旧日志里长得一模一样。
func (l *limiter) acquire(ctx context.Context) (func(), error) {
	start := time.Now()
	defer func() { l.logWait(time.Since(start)) }()

	select {
	case l.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	for {
		l.mu.Lock()
		wait := time.Until(l.next)
		cool := time.Until(l.cool)
		if cool > wait {
			wait = cool
		}
		l.mu.Unlock()
		if wait <= 0 {
			break
		}
		// 等得下去就等，等不下去就立刻说清楚：空等到预算耗尽只会报一个
		// 「超时」，然后上层把它当成网络问题重试、再等一轮。这正是关注刷新
		// 「48 个房间 / 6 个 worker × (15s + 20s) = 4 分 40 秒」的算式——
		// 时间全花在闸门上，一个请求都没发出去。
		//
		// 两种等法要分开说。真冷却（上游点名）是风控，上层据 ErrBlocked 冷
		// 却平台；单纯的排队只是我们自己的节奏，一个请求都还没出门，报成风控
		// 会让一条落在队尾的慢请求把整个平台冻结一分钟。所以只有冷却那一档
		// 带 ErrBlocked。
		//
		// 只对带 deadline 的调用生效：无预算的后台调用没有「等不到」这回事。
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < wait {
			<-l.sem
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			// 这一条也要落日志：日志里只看到一条 412、却有 48 个失败，读的人
			// 会以为其余 47 个也发出去了。实际情况是那 47 个根本没出门——
			// 「被拒一次」和「被拒四十八次」是两种病，处置也不同。
			if cool > 0 && time.Until(deadline) < cool {
				remain := cool.Round(time.Second)
				diag.L().Info().Str(diag.Event, diag.EvNetGate).
					Str(diag.ErrPlatformField, l.name).
					Str(diag.Reason, "cooling").
					Int64(diag.RetryMS, remain.Milliseconds()).
					Msg("风控冷却中，请求未发出")
				return nil, fmt.Errorf("%w: %s 风控冷却中，还需 %s",
					ErrBlocked, l.name, remain)
			}
			remain := wait.Round(time.Second)
			diag.L().Info().Str(diag.Event, diag.EvNetGate).
				Str(diag.ErrPlatformField, l.name).
				Str(diag.Reason, "pacing").
				Int64(diag.RetryMS, remain.Milliseconds()).
				Msg("闸门排队超出请求预算，请求未发出")
			return nil, fmt.Errorf("live: %s 排队超出本次请求预算（平台闸门，还需 %s）",
				l.name, remain)
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			<-l.sem
			return nil, ctx.Err()
		}
	}

	l.mu.Lock()
	step := l.gap
	if time.Now().Before(l.slow) {
		step *= slowFactor
	}
	l.next = time.Now().Add(step)
	l.mu.Unlock()
	return func() { <-l.sem }, nil
}

// throttle 放慢节奏，不冻结平台。
//
// 与 block 的分工是「谁该被罚」：block 罚的是账号被上游点名（-352、验证页、
// 403），再打只会加重；throttle 罚的是我们自己打得太密的接口限速，停一下
// 就会好，但用户在别的接口上的操作没有错，不该陪葬。
func (l *limiter) throttle(d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if until := time.Now().Add(d); until.After(l.slow) {
		l.slow = until
	}
	diag.L().Info().Str(diag.ErrPlatformField, l.name).
		Int64(diag.RetryMS, d.Milliseconds()).
		Msg("上游限速，放慢请求节奏")
}

// logWait 记一次排队。1 秒以下不记：正常节奏里 6 个 worker 互相错开只等几十
// 毫秒，那些噪音会把真正的那一条埋掉。
func (l *limiter) logWait(d time.Duration) {
	ms := d.Milliseconds()
	if ms < slowMS {
		return
	}
	diag.L().Info().Str(diag.Event, diag.EvNetGate).
		Str(diag.ErrPlatformField, l.name).
		Int64(diag.MS, ms).Msg("请求在限流闸门前排队")
}

// block 让这个平台进入冷却期（被风控时调用）。
//
// 单次 412 不冷整个平台。实测过：同一秒交替发两个请求，app 原样的 6 次全 200，
// 浏览器样式的反而吃了 1 次 412——这类拒绝是偶发的，下一次就过去了。旧的
// 「一被拒就静默一分钟」把一次抖动放大成整平台瘫痪：48 个房间全失败、取流全堵。
//
// 所以只有**连续**被拒才冷却（blockWindow 之内算同一串）。窗口外重新计数。
func (l *limiter) block(d time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastBlock) > blockWindow {
		l.strikes = 0
	}
	l.lastBlock = now
	l.strikes++
	if l.strikes < blockStrikes {
		diag.L().Info().Str(diag.ErrPlatformField, l.name).
			Int(diag.Attempt, l.strikes).
			Msg("上游拒了一次，不冷却整平台")
		return
	}
	if until := now.Add(d); until.After(l.cool) {
		l.cool = until
	}
}
