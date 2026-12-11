package live

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// cacheMaxItems 是一张缓存的条目上限，cacheSweepTo 是淘汰到的水位。
//
// key 里带游标和搜索词，一次滑动就是一条，而且多半不会被读第二次；不设
// 上限的话挂一晚上就能涨到几千条。卡着上限淘汰会让之后每次插入都扫一遍
// 全表，所以一次淘汰到四分之三。
const (
	cacheMaxItems = 512
	cacheSweepTo  = cacheMaxItems * 3 / 4
)

// errFlightPanic 是同一次加载 panic 时交给等待方的错误。加载协程自己照原样
// 继续 panic，等它的人不能把零值当成功拿回去。
var errFlightPanic = errors.New("缓存加载时 panic")

// cache 是带 TTL 的缓存，并合并同一 key 的并发请求：
// 切分区时多个 goroutine 同时要同一份数据，只会真的打一次上游。
type cache[T any] struct {
	mu       sync.Mutex
	seq      uint64 // 命中序号，只在锁内加，给 used 排一个全序
	items    map[string]cacheItem[T]
	inflight map[string]*flight[T]
}

type cacheItem[T any] struct {
	val  T
	exp  time.Time
	used uint64 // 最后一次命中的序号，淘汰时靠它区分热 key
}

// flight 是一次进行中的加载。loaded 只在加载协程真的把结果写进 val/err
// 之后才置位：没置位就说明它 panic 了，等它的人拿到的是错误，不是零值。
type flight[T any] struct {
	done   chan struct{}
	val    T
	err    error
	loaded bool
}

func newCache[T any]() *cache[T] {
	return &cache[T]{
		items:    map[string]cacheItem[T]{},
		inflight: map[string]*flight[T]{},
	}
}

// drop 丢掉一个 key。部分结果不能留在缓存里：下一次同一个 cursor 要真的
// 重试没取到的区间。
func (c *cache[T]) drop(key string) {
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}

// sweep 在条目超过上限时腾地方：先丢已经过期的，还不够就丢最久没被用过的。
//
// 只动 items，绝不动 inflight——正在加载的 key 只能由加载协程自己收尾，
// 这里删掉 flight，等它的人就永远等不到 done。
func (c *cache[T]) sweep(now time.Time) {
	if len(c.items) <= cacheMaxItems {
		return
	}
	for key, item := range c.items {
		if !now.Before(item.exp) {
			delete(c.items, key)
		}
	}
	if len(c.items) <= cacheMaxItems {
		return
	}
	type aged struct {
		key  string
		used uint64
	}
	keys := make([]aged, 0, len(c.items))
	for key, item := range c.items {
		keys = append(keys, aged{key: key, used: item.used})
	}
	drop := len(keys) - cacheSweepTo
	slices.SortFunc(keys, func(a, b aged) int { return cmp.Compare(a.used, b.used) })
	for _, victim := range keys[:drop] {
		delete(c.items, victim.key)
	}
}

func (c *cache[T]) load(ctx context.Context, key string, ttl time.Duration, fn func() (T, error)) (T, error) {
	c.mu.Lock()
	if item, ok := c.items[key]; ok && time.Now().Before(item.exp) {
		c.seq++
		item.used = c.seq
		c.items[key] = item
		c.mu.Unlock()
		return item.val, nil
	}
	if f, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		// 等的是「结果」或者「自己这次调用的 ctx」：别人那次加载可能要打满
		// 一整个上游请求，调用方的 ctx 先结束时不该陪着它一起卡住。
		select {
		case <-f.done:
			if !f.loaded {
				var zero T
				return zero, errFlightPanic
			}
			return f.val, f.err
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		}
	}
	f := &flight[T]{done: make(chan struct{})}
	c.inflight[key] = f
	c.mu.Unlock()

	// 收尾必须走 defer：fn panic 时也要摘掉 flight 并叫醒等它的人，否则
	// 这个 key 永远留在 inflight 里，之后每次调用都挂在这条死 flight 上。
	// panic 本身不在这里接住，照原样抛给加载协程。
	defer func() {
		c.mu.Lock()
		delete(c.inflight, key)
		c.mu.Unlock()
		close(f.done)
	}()

	f.val, f.err = fn()
	f.loaded = true
	if f.err == nil {
		// 只缓存成功结果：失败让下一次重试真的重试。
		c.mu.Lock()
		now := time.Now()
		c.seq++
		// TTL 从结果落地开始算，不从上一次加载开始算。
		c.items[key] = cacheItem[T]{val: f.val, exp: now.Add(ttl), used: c.seq}
		c.sweep(now)
		c.mu.Unlock()
	}

	return f.val, f.err
}

// copyPageRooms 复制一页房间再交给调用方。
//
// cache 存 Page 时，页里的 Rooms 切片和缓存共用同一块底层数组：调用方
// append 或者改 Rooms[0]，写的就是缓存本身，下一次命中拿到的就是脏数据。
// 所以命中缓存后必须先把切片复制一份再返回。
func copyPageRooms(page Page) Page {
	page.Rooms = append([]Room(nil), page.Rooms...)
	return page
}
