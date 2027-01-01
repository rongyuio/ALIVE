package markdown

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

func hasImageEntry(o *Options, url string) bool {
	o.images.mu.Lock()
	defer o.images.mu.Unlock()
	_, ok := o.images.entries[url]
	return ok
}

func imageCacheStats(o *Options) (entries, running int, held int64) {
	o.images.mu.Lock()
	defer o.images.mu.Unlock()
	return len(o.images.entries), o.images.running, o.images.held
}

func imageLoaded(tt *ui.Tester, name string, wantW, wantH float32) bool {
	tt.Frame()
	a, ok := tt.AccessByRole(ui.RoleImage, name)
	return ok && a.Bounds.W == wantW && a.Bounds.H == wantH
}

func TestLoadImageConcurrencyLimit(t *testing.T) {
	const total = 20
	var b strings.Builder
	for i := range total {
		fmt.Fprintf(&b, "![img %d](img-%d.png)\n\n", i, i)
	}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))
	started := make(chan string, total)
	gate := make(chan struct{})
	var current, peak, loaded atomic.Int32
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		n := current.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		started <- url
		select {
		case <-gate:
		case <-loadCtx.Done():
			current.Add(-1)
			return nil, loadCtx.Err()
		case <-ctx.Done():
			current.Add(-1)
			return nil, ctx.Err()
		}
		current.Add(-1)
		loaded.Add(1)
		return bmp, nil
	}}
	tt := ui.NewTester(func() { View(b.String(), o) }, 400, 800)
	defer tt.Close()
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "a worker to start", started)
	}
	if _, running, _ := imageCacheStats(o); running != imageLoadWorkers {
		t.Fatalf("running = %d, want %d", running, imageLoadWorkers)
	}
	if got := peak.Load(); got > imageLoadWorkers {
		t.Fatalf("peak concurrent loads = %d, want <= %d", got, imageLoadWorkers)
	}

	close(gate)
	wait.Until(t, "all images to load", func() bool {
		tt.Frame()
		return loaded.Load() == total
	})
	if got := peak.Load(); got > imageLoadWorkers {
		t.Fatalf("peak concurrent loads = %d, want <= %d", got, imageLoadWorkers)
	}
}

func TestLoadImageCancelOnUnmount(t *testing.T) {
	const total = 12
	var b strings.Builder
	for i := range total {
		fmt.Fprintf(&b, "![img %d](cancel-%d.png)\n\n", i, i)
	}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))
	started := make(chan string, total)
	canceled := make(chan string, total)
	var phase atomic.Int32
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		if phase.Load() == 1 {
			return bmp, nil
		}
		started <- url
		select {
		case <-loadCtx.Done():
			canceled <- url
			return nil, loadCtx.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(shown.Get, func() { View(b.String(), o) })
	}, 400, 600)
	defer tt.Close()
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "in-flight load to start", started)
	}

	// Unmounting cancels in-flight loads and drops queued ones before they start.
	shown.Set(false)
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "in-flight load to be canceled", canceled)
	}
	wait.Until(t, "workers to drain", func() bool {
		entries, running, held := imageCacheStats(o)
		return entries == 0 && running == 0 && held == 0
	})
	if extra := len(started); extra != 0 {
		t.Fatalf("%d queued loads started after unmount", extra)
	}

	// Mounting again loads fresh now that canceled entries were not cached.
	phase.Store(1)
	shown.Set(true)
	tt.Frame()
	wait.Until(t, "remounted images to load", func() bool {
		return imageLoaded(tt, "img 0", 12, 12)
	})
}

func TestLoadImageCancelOnDocumentChange(t *testing.T) {
	var oldDoc strings.Builder
	for i := range 10 {
		fmt.Fprintf(&oldDoc, "![old %d](old-%d.png)\n\n", i, i)
	}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 16, 16)))
	startedOld := make(chan string, 10)
	canceledOld := make(chan string, 10)
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		if url == "new.png" {
			return bmp, nil
		}
		startedOld <- url
		select {
		case <-loadCtx.Done():
			canceledOld <- url
			return nil, loadCtx.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	doc := ui.NewSignal(oldDoc.String())
	tt := ui.NewTester(func() { View(doc.Get, o) }, 400, 600)
	defer tt.Close()
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "old doc load to start", startedOld)
	}

	doc.Set("![fresh](new.png)\n")
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "old doc load to cancel", canceledOld)
	}
	wait.Until(t, "new doc image to show", func() bool {
		return imageLoaded(tt, "fresh", 16, 16)
	})
	if extra := len(startedOld); extra != 0 {
		t.Fatalf("%d queued old-doc loads started after document switch", extra)
	}
}

func TestLoadImageSharedViewCancelsOnLastUnmount(t *testing.T) {
	started := make(chan struct{}, 2)
	canceled := make(chan struct{}, 2)
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		started <- struct{}{}
		select {
		case <-loadCtx.Done():
			canceled <- struct{}{}
			return nil, loadCtx.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	showA := ui.NewSignal(true)
	showB := ui.NewSignal(true)
	first := ui.NewTester(func() {
		ui.Show(showA.Get, func() { View(imageTestSource, o) })
	}, 200, 120)
	defer first.Close()
	second := ui.NewTester(func() {
		ui.Show(showB.Get, func() { View(imageTestSource, o) })
	}, 200, 120)
	defer second.Close()
	first.Frame()
	second.Frame()

	wait.For(t, "shared load to start", started)

	// Unmounting only the first view keeps the shared load alive.
	showA.Set(false)
	first.Frame()
	select {
	case <-canceled:
		t.Fatal("shared load was canceled while another view was still mounted")
	default:
	}

	// Unmounting the last view cancels it.
	showB.Set(false)
	second.Frame()
	wait.For(t, "shared load to cancel after last unmount", canceled)
}

func TestSetImageCancelsInFlightAndQueuedLoads(t *testing.T) {
	const total = imageLoadWorkers + 2
	var b strings.Builder
	for i := range total {
		fmt.Fprintf(&b, "![img %d](img-%d.png)\n\n", i, i)
	}
	red := color.RGBA{R: 240, G: 15, B: 30, A: 255}
	green := color.RGBA{R: 20, G: 200, B: 40, A: 255}
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))

	var mu sync.Mutex
	seen := map[string]bool{}
	started := make(chan string, total)
	canceled0 := make(chan struct{}, 1)
	release := make(chan struct{})
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		mu.Lock()
		seen[url] = true
		mu.Unlock()
		started <- url
		select {
		case <-loadCtx.Done():
			if url == "img-0.png" {
				canceled0 <- struct{}{}
			}
			return nil, loadCtx.Err()
		case <-release:
			return bmp, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	tt := ui.NewTester(func() { View(b.String(), o) }, 400, 600)
	defer tt.Close()
	tt.Frame()

	for range imageLoadWorkers {
		wait.For(t, "initial worker to start", started)
	}

	// SetImage cancels an in-flight load and skips a queued one.
	o.SetImage("img-0.png", markdownTestBitmap(red))
	queuedURL := fmt.Sprintf("img-%d.png", total-1)
	o.SetImage(queuedURL, markdownTestBitmap(green))

	wait.For(t, "img-0.png load to cancel", canceled0)
	close(release)
	wait.Until(t, "all remaining loads to finish", func() bool {
		_, running, _ := imageCacheStats(o)
		return running == 0
	})

	mu.Lock()
	calledQueued := seen[queuedURL]
	mu.Unlock()
	if calledQueued {
		t.Fatalf("LoadImage was called for %q after SetImage populated it while queued", queuedURL)
	}
}

func TestLoadImageCacheEvictionLRU(t *testing.T) {
	// Each 10×10 RGBA bitmap is 400 bytes; limit 800 bytes holds at most 2.
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 10, 10)))
	var mu sync.Mutex
	loads := map[string]int{}
	o := &Options{
		LoadImage: func(_ context.Context, url string) (ui.ImageSource, error) {
			mu.Lock()
			loads[url]++
			mu.Unlock()
			return bmp, nil
		},
	}
	o.images.limit = 800

	// SetImage entries are never evicted by LRU.
	o.SetImage("pinned.png", bmp)

	loadAndUnmount := func(url string) {
		shown := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			ui.Show(shown.Get, func() { View("![pic]("+url+")\n", o) })
		}, 200, 120)
		defer tt.Close()
		wait.Until(t, url+" to show", func() bool {
			return imageLoaded(tt, "pic", 10, 10)
		})
		shown.Set(false)
		tt.Frame()
	}

	loadAndUnmount("a.png")
	loadAndUnmount("b.png")
	// Touch a.png so b.png becomes least-recently used; a.png is still cached.
	loadAndUnmount("a.png")

	mu.Lock()
	if loads["a.png"] != 1 || loads["b.png"] != 1 {
		t.Fatalf("loads after touching a.png = %v, want a=1 b=1", loads)
	}
	mu.Unlock()

	// Loading c.png pushes held to 1200 > 800 and evicts b.png, keeping a.png and c.png.
	loadAndUnmount("c.png")
	if hasImageEntry(o, "b.png") {
		t.Fatal("b.png was not evicted despite exceeding cache limit")
	}
	if !hasImageEntry(o, "a.png") || !hasImageEntry(o, "c.png") || !hasImageEntry(o, "pinned.png") {
		t.Fatal("recently used or SetImage entries were unexpectedly evicted")
	}
	if _, _, held := imageCacheStats(o); held > 800 {
		t.Fatalf("held = %d, want <= 800", held)
	}

	// Reloading b.png invokes LoadImage again.
	loadAndUnmount("b.png")
	mu.Lock()
	bLoads := loads["b.png"]
	mu.Unlock()
	if bLoads != 2 {
		t.Fatalf("b.png load count = %d, want 2 after eviction", bLoads)
	}

	// Mounted images are not evicted while still shown, then evicted on unmount.
	showAll := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(showAll.Get, func() {
			View("![m1](m1.png)\n\n![m2](m2.png)\n\n![m3](m3.png)\n", o)
		})
	}, 200, 300)
	defer tt.Close()
	wait.Until(t, "three mounted images to load", func() bool {
		tt.Frame()
		a1, ok1 := tt.AccessByRole(ui.RoleImage, "m1")
		a2, ok2 := tt.AccessByRole(ui.RoleImage, "m2")
		a3, ok3 := tt.AccessByRole(ui.RoleImage, "m3")
		return ok1 && ok2 && ok3 && a1.Bounds.W == 10 && a2.Bounds.W == 10 && a3.Bounds.W == 10
	})
	if !hasImageEntry(o, "m1.png") || !hasImageEntry(o, "m2.png") || !hasImageEntry(o, "m3.png") {
		t.Fatal("mounted images were evicted while visible")
	}
	showAll.Set(false)
	tt.Frame()
	if _, _, held := imageCacheStats(o); held > 800 {
		t.Fatalf("held after unmounting = %d, want <= 800", held)
	}
}

func TestLoadImageFailedEntryDroppedOnUnmount(t *testing.T) {
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))
	var calls atomic.Int32
	doneFirst := make(chan struct{})
	o := &Options{LoadImage: func(_ context.Context, url string) (ui.ImageSource, error) {
		if calls.Add(1) == 1 {
			defer close(doneFirst)
			return nil, errors.New("temporary error")
		}
		return bmp, nil
	}}
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(shown.Get, func() { View("![flaky](flaky.png)\n", o) })
	}, 200, 120)
	defer tt.Close()
	tt.Frame()
	wait.For(t, "first load to fail", doneFirst)
	wait.Until(t, "failed load to finish", func() bool {
		_, running, _ := imageCacheStats(o)
		return running == 0
	})

	shown.Set(false)
	tt.Frame()
	if hasImageEntry(o, "flaky.png") {
		t.Fatal("failed load entry stayed in cache after unmount")
	}

	shown.Set(true)
	tt.Frame()
	wait.Until(t, "retry after unmount to succeed", func() bool {
		return imageLoaded(tt, "flaky", 12, 12)
	})
	if calls.Load() != 2 {
		t.Fatalf("LoadImage calls = %d, want 2", calls.Load())
	}
}

func TestClearImages(t *testing.T) {
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 12, 12)))
	startedSlow := make(chan struct{}, 1)
	canceledSlow := make(chan struct{}, 1)
	var aLoads atomic.Int32
	ctx := t.Context()
	o := &Options{LoadImage: func(loadCtx context.Context, url string) (ui.ImageSource, error) {
		if url == "slow.png" {
			startedSlow <- struct{}{}
			select {
			case <-loadCtx.Done():
				canceledSlow <- struct{}{}
				return nil, loadCtx.Err()
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		aLoads.Add(1)
		return bmp, nil
	}}
	o.SetImage("set.png", bmp)

	tt := ui.NewTester(func() { View("![a](a.png)\n\n![slow](slow.png)\n", o) }, 200, 200)
	defer tt.Close()
	wait.Until(t, "a.png to load", func() bool {
		return imageLoaded(tt, "a", 12, 12)
	})
	wait.For(t, "slow.png to start", startedSlow)

	o.ClearImages()
	wait.For(t, "slow.png to cancel on ClearImages", canceledSlow)
	wait.Until(t, "cache to drain after ClearImages", func() bool {
		entries, running, held := imageCacheStats(o)
		return entries == 0 && running == 0 && held == 0
	})

	again := ui.NewTester(func() { View("![a](a.png)\n", o) }, 200, 120)
	defer again.Close()
	wait.Until(t, "a.png to reload after ClearImages", func() bool {
		return aLoads.Load() == 2 && imageLoaded(again, "a", 12, 12)
	})
}

func TestFileImagesCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	load := FileImages(t.TempDir())
	src, err := load(ctx, "pic.png")
	if !errors.Is(err, context.Canceled) || src != nil {
		t.Fatalf("FileImages with canceled ctx = (%v, %v), want (nil, context.Canceled)", src, err)
	}
}
