// Package memtrim 在进程空下来时，把已经不用了的内存真正还给操作系统。
//
// 为什么要单独一个包：Go 的堆和 Windows 的 CRT 堆都不主动归还。Go 只按 GOGC
// 涨到高水位就留着；CRT 堆（libmpv 的解码缓冲落在里面）释放的块散成碎片，
// 不 decommit。观测墙一屏最多 12 路，起起落落后进程能多占几百 MB 不还——
// 2026-12-04 实测：11 间入墙、6 路在播时 ~1.5GB，全部移出墙后仍有 ~408MB，
// 其中 CRT 堆 136MB 是空闲碎块。这里就是在「最后一路引擎停下」这个时机，
// 把这两笔账各收一次。
//
// 代价是一次强制 GC（Go）加对每个进程堆加锁压缩（Windows），都在后台
// goroutine 上跑，量级是几十毫秒，所以调用方只在空闲时触发，不在播放路径上。
//
// 分工：memtrim 负责「什么时候回收」的策略——最后一路引擎停下后去抖一小段，
// 到点再确认一次空闲；Trim 只负责「怎么回收」。
package memtrim

import (
	"runtime/debug"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"alive/internal/diag"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetProcessHeaps    = kernel32.NewProc("GetProcessHeaps")
	procHeapSetInformation = kernel32.NewProc("HeapSetInformation")
)

const (
	// HeapOptimizeResources：让堆管理器把空闲页还给系统并合并碎片
	// （HEAP_INFORMATION_CLASS 里的值，2 号被保留）。
	heapOptimizeResources = 3
	// HEAP_OPTIMIZE_RESOURCES_CURRENT_VERSION。
	heapOptimizeResourcesVersion = 1
)

// heapOptimizeResourcesInfo 是 HeapSetInformation 收的结构，两个 DWORD。
type heapOptimizeResourcesInfo struct {
	Version uint32
	Flags   uint32
}

// trimDelay 是最后一路停下后等多久再回收；连续开关房间的短暂空档不去做。
const trimDelay = 1500 * time.Millisecond

// trimTimer 只为测试能替换掉 time.AfterFunc。
type trimTimer interface{ Stop() bool }

var (
	newTrimTimer = func(d time.Duration, f func()) trimTimer { return time.AfterFunc(d, f) }
	// trimNow 在测试里替换，避免单测真的去动系统堆。
	trimNow     = Trim
	trimMu      sync.Mutex
	trimPending trimTimer
	trimGen     uint64
)

// Request 在「最后一路引擎停下」时被调用。1.5 秒内再有引擎起来（idle 返回
// false）就不回收；连续调用只留最后一次。
func Request(idle func() bool) {
	trimMu.Lock()
	trimGen++
	gen := trimGen
	if trimPending != nil {
		trimPending.Stop()
	}
	trimPending = newTrimTimer(trimDelay, func() { fire(idle, gen) })
	trimMu.Unlock()
}

// fire 到点了才真正回收：代数过期（又排了新的）或此刻不空闲都跳过。
func fire(idle func() bool, gen uint64) {
	trimMu.Lock()
	if gen != trimGen {
		trimMu.Unlock()
		return
	}
	trimPending = nil
	trimMu.Unlock()
	if idle() {
		trimNow()
	}
}

// Trim 收一次空闲内存。只在没有引擎在跑时调用；重复调用是安全的。
func Trim() {
	started := time.Now()
	// Go 堆：强制一次 GC 并把空闲的 span 还给操作系统（含清扫）。
	debug.FreeOSMemory()
	// CRT 堆：每个进程堆各压一次，把空闲碎块 decommit。
	done := optimizeProcessHeaps()
	l := diag.L()
	l.Info().
		Str(diag.Event, diag.EvMemReclaim).
		Int64(diag.MS, time.Since(started).Milliseconds()).
		Int("heaps", done).
		Msg("回收空闲内存")
	// 一个堆都没压成功：通常是 HeapSetInformation 在这个系统上不认这个
	// information class。留痕，否则「回收了却一点没降」无从查起。
	if done == 0 {
		l.Warn().
			Str(diag.Event, diag.EvMemReclaim).
			Int("heaps", done).
			Msg("回收空闲内存：没有堆被优化")
	}
}

// optimizeProcessHeaps 枚举进程的所有堆并逐个优化，返回成功的堆数。
//
// 不能只压默认堆：libmpv 用自己的 CRT，解码缓冲落在它自己的堆里，那两个堆
// 才是碎片大头。
func optimizeProcessHeaps() int {
	var buf [64]uintptr
	n, _, _ := procGetProcessHeaps.Call(uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	if n == 0 {
		return 0
	}
	if n <= uintptr(len(buf)) {
		return optimize(buf[:n])
	}
	// 堆比缓冲多：按需要的数量重来一次。
	heaps := make([]uintptr, n)
	m, _, _ := procGetProcessHeaps.Call(n, uintptr(unsafe.Pointer(&heaps[0])))
	m = clampHeaps(m, uintptr(len(heaps)))
	return optimize(heaps[:m])
}

// clampHeaps 把「要处理的堆个数」夹到缓冲区实际大小。
// GetProcessHeaps 返回的是活跃堆总数，两次调用之间堆数可能增长，
// 直接拿它切 slice 会越界。
func clampHeaps(n, max uintptr) uintptr {
	if n > max {
		return max
	}
	return n
}

func optimize(heaps []uintptr) int {
	info := heapOptimizeResourcesInfo{Version: heapOptimizeResourcesVersion}
	done := 0
	for _, h := range heaps {
		ok, _, _ := procHeapSetInformation.Call(
			h,
			heapOptimizeResources,
			uintptr(unsafe.Pointer(&info)),
			unsafe.Sizeof(info),
		)
		if ok != 0 {
			done++
		}
	}
	return done
}
