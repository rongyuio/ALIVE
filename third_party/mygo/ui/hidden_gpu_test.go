package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// hiddenGPUSurface is a surface that tells whether nothing of the window
// shows, as Windows' does of one hidden or minimized, and counts the frames
// it is asked for and the ones presented in memory.
type hiddenGPUSurface struct {
	platform.Surface
	occluded             bool
	requested, presented int
}

func (s *hiddenGPUSurface) Occluded() bool                             { return s.occluded }
func (s *hiddenGPUSurface) Native() platform.SurfaceNative             { return platform.SurfaceNative{HWND: 1} }
func (s *hiddenGPUSurface) Size() (float64, float64, float64)          { return 200, 100, 1 }
func (s *hiddenGPUSurface) RequestFrame()                              { s.requested++ }
func (s *hiddenGPUSurface) PresentPixels(pix []byte, stride, w, h int) { s.presented++ }
func (s *hiddenGPUSurface) SetCursor(platform.Cursor)                  {}
func (s *hiddenGPUSurface) SetTextInput(platform.TextInputState)       {}
func (s *hiddenGPUSurface) UpdateAccessibility(*platform.AccessTree)   {}
func (s *hiddenGPUSurface) RefreshRate() float64                       { return 60 }

// hiddenGPUHost returns a window host showing view on a hiddenGPUSurface,
// whose GPU renderers newGPU makes, and a function drawing a frame as the
// surface asks for one. What the renderers need is made on the main thread
// (prepareGPU nil), so a frame made after a release makes a renderer at
// once.
func hiddenGPUHost(t *testing.T, view func(), make func() (gpuRenderer, error)) (*windowHost, *hiddenGPUSurface, func()) {
	t.Helper()
	t.Setenv("MYGO_GPU", "")
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return make() }
	t.Cleanup(func() { newGPU = newGPURenderer })
	prepare, drop := prepareGPU, dropPreparedGPU
	prepareGPU = nil
	dropPreparedGPU = func() {}
	t.Cleanup(func() { prepareGPU, dropPreparedGPU = prepare, drop })
	s := &hiddenGPUSurface{}
	h := &windowHost{conn: &surface.Conn{Surface: s, Post: func(f func()) { f() }}}
	h.e = newEngine(h)
	if view == nil {
		view = func() { Text("Hello") }
	}
	h.view = view
	t.Cleanup(h.detach)
	return h, s, func() { h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame}) }
}

// TestHiddenReleasesGPU checks that a window hidden long enough lets go
// of its GPU renderer, its swap chain and what its frames took (#4132),
// and that the frame that shows the window again makes another, which
// draws the same scene whole.
func TestHiddenReleasesGPU(t *testing.T) {
	var made []*testGPU
	h, s, frame := hiddenGPUHost(t, nil, func() (gpuRenderer, error) {
		g := &testGPU{}
		made = append(made, g)
		return g, nil
	})
	frame()
	if len(made) != 1 || made[0].frames != 1 || s.presented != 0 {
		t.Fatalf("first frame: %d renderers, %d frames on the GPU, %d in memory", len(made), made[0].frames, s.presented)
	}
	// What the timer runs hiddenIdle later, on the main thread.
	s.occluded = true
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	if h.hiddenRelease == nil {
		t.Fatal("a window hidden armed no release of its GPU renderer")
	}
	h.releaseHiddenGPU()
	if made[0].released != 1 || h.gpu != nil {
		t.Fatalf("the release: renderer released %d times, kept %v", made[0].released, h.gpu != nil)
	}
	s.occluded = false
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
	if h.hiddenRelease != nil {
		t.Fatal("shown again, the release of the renderer was left armed")
	}
	frame()
	if len(made) != 2 || made[1].frames != 1 || s.presented != 0 {
		t.Fatalf("shown again: %d renderers, %d frames on the GPU, %d in memory", len(made), made[1].frames, s.presented)
	}
	if made[0].released != 1 {
		t.Errorf("the first renderer was released %d times in all", made[0].released)
	}
}

// TestHiddenShownBeforeRelease checks that a window shown again before
// the release is due keeps its GPU renderer, as one un-minimized soon
// does: the frame that shows it draws on the renderer it made, none
// released, and the release timer is cancelled rather than left to fire.
func TestHiddenShownBeforeRelease(t *testing.T) {
	count := NewSignal(0)
	var made []*testGPU
	h, s, frame := hiddenGPUHost(t, func() {
		Text(func() string { return fmt.Sprint(count.Get()) })
	}, func() (gpuRenderer, error) {
		g := &testGPU{}
		made = append(made, g)
		return g, nil
	})
	frame()
	s.occluded = true
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	s.occluded = false
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
	if h.hiddenRelease != nil {
		t.Fatal("shown again before the release was due, it was not cancelled")
	}
	if made[0].released != 0 || h.gpu != made[0] {
		t.Fatalf("shown again soon: renderer released %d times, kept %v", made[0].released, h.gpu != made[0])
	}
	// What changed as it showed draws on the renderer it kept.
	count.Set(1)
	frame()
	if len(made) != 1 || made[0].frames != 2 || s.presented != 0 {
		t.Fatalf("shown again soon: %d renderers, %d frames on the GPU, %d in memory", len(made), made[0].frames, s.presented)
	}
	// Hidden long enough after, the release comes.
	s.occluded = true
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	h.releaseHiddenGPU()
	if made[0].released != 1 || h.gpu != nil {
		t.Fatalf("hidden after shown soon: released %d times, kept %v", made[0].released, h.gpu != nil)
	}
}

// TestShownAfterHiddenRelease checks that a window shown again after its
// renderer was released draws on one made again, and that hiding and
// showing and hiding again, as a tray window comes and goes, releases
// each renderer once and keeps none.
func TestShownAfterHiddenRelease(t *testing.T) {
	var made []*testGPU
	h, s, frame := hiddenGPUHost(t, nil, func() (gpuRenderer, error) {
		g := &testGPU{}
		made = append(made, g)
		return g, nil
	})
	for i := range 3 {
		frame()
		s.occluded = true
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
		h.releaseHiddenGPU()
		s.occluded = false
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
		frame()
		if len(made) != i+2 || made[i+1].frames != 1 {
			t.Fatalf("cycle %d: %d renderers, the last drew %d frames", i, len(made), made[i+1].frames)
		}
		if made[i].released != 1 || h.gpu != made[i+1] {
			t.Fatalf("cycle %d: the renderer before was released %d times, kept %v", i, made[i].released, h.gpu != made[i+1])
		}
	}
	for i, g := range made[:len(made)-1] {
		if g.released != 1 {
			t.Errorf("renderer %d of the cycles was released %d times", i, g.released)
		}
	}
	last := made[len(made)-1]
	if last.released != 0 || h.gpu != last {
		t.Fatal("the last renderer, of the window showing, was released")
	}
}

// TestHiddenReleaseKeepsDeviceForShownWindow checks that the device made
// for a renderer that none took yet, as one drawing in memory while it is
// made does, is not given back while another window shows: its renderer
// may take the device yet. With none showing, it is given back.
func TestHiddenReleaseKeepsDeviceForShownWindow(t *testing.T) {
	h, s, frame := hiddenGPUHost(t, nil, func() (gpuRenderer, error) {
		g := &testGPU{}
		return g, nil
	})
	drop := dropPreparedGPU
	var dropped int
	dropPreparedGPU = func() { dropped++ }
	t.Cleanup(func() { dropPreparedGPU = drop })
	windowOpened(h)
	t.Cleanup(func() { windowClosed(h) })
	frame()
	s.occluded = true
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	h.releaseHiddenGPU()
	if dropped != 1 {
		t.Fatalf("a window hidden alone gave back the device %d times, want 1", dropped)
	}
	// A window showing keeps the prepared device.
	o := &windowHost{conn: &surface.Conn{Surface: &hiddenGPUSurface{}, Post: func(f func()) { f() }}}
	o.e = newEngine(o)
	windowOpened(o)
	t.Cleanup(func() { windowClosed(o) })
	h.releaseHiddenGPU()
	if dropped != 1 {
		t.Fatalf("a window showing, another hidden gave back the device %d more times", dropped-1)
	}
	// A second window hidden within its grace period (hiddenRelease armed)
	// still keeps the prepared device until it too releases.
	o.conn.Surface.(*hiddenGPUSurface).occluded = true
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	h.releaseHiddenGPU()
	if dropped != 1 {
		t.Fatalf("another window within grace period gave back the device %d more times", dropped-1)
	}
	o.releaseHiddenGPU()
	if dropped != 2 {
		t.Fatalf("both windows past grace period: dropped=%d, want 2", dropped)
	}
}

// TestHiddenNoReleaseWithoutDropHook checks that platforms without a
// releasable shared GPU device (macOS Metal, WebGL) never arm hidden GPU
// release on SurfaceHidden.
func TestHiddenNoReleaseWithoutDropHook(t *testing.T) {
	var made []*testGPU
	h, s, frame := hiddenGPUHost(t, nil, func() (gpuRenderer, error) {
		g := &testGPU{}
		made = append(made, g)
		return g, nil
	})
	dropPreparedGPU = nil
	frame()
	s.occluded = true
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	if h.hiddenRelease != nil || made[0].released != 0 || h.gpu != made[0] {
		t.Fatalf("without dropPreparedGPU: armed=%v released=%d gpu=%v", h.hiddenRelease != nil, made[0].released, h.gpu != nil)
	}
}

// TestHiddenReleaseWhileMadeOffThread checks that a window hidden before
// the device made off the main thread for it came, and shown and hidden
// again before one drew with it, neither keeps a renderer nor leaks one
// when the device tells it is made: the frame it shows asks for a device
// to be made again, and draws in memory while it is, as one does before
// the device is made (#2695).
func TestHiddenReleaseWhileMadeOffThread(t *testing.T) {
	made := false
	var asked []func()
	var renderers []*testGPU
	h, s, frame := hiddenGPUHost(t, nil, func() (gpuRenderer, error) {
		g := &testGPU{}
		renderers = append(renderers, g)
		return g, nil
	})
	prepare, drop := prepareGPU, dropPreparedGPU
	var calls int
	prepareGPU = func(_ platform.Surface, ready func()) bool {
		calls++
		if !made && ready != nil {
			asked = append(asked, ready)
		}
		return made
	}
	var dropped int
	dropPreparedGPU = func() { dropped++ }
	t.Cleanup(func() { prepareGPU, dropPreparedGPU = prepare, drop })
	// Hidden before the device was made: the release asks for none, and
	// the frame that shows the window draws in memory while one is.
	s.occluded = true
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	h.releaseHiddenGPU()
	s.occluded = false
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
	frame()
	if len(asked) != 1 || !h.gpuWaiting || s.presented != 1 || len(renderers) != 0 || dropped != 1 {
		t.Fatalf("shown after the release: asked %d times, waiting %v, %d frames in memory, %d renderers, the device given back %d times",
			len(asked), h.gpuWaiting, s.presented, len(renderers), dropped)
	}
	// Hidden again before the device came: when the in-flight Prepare finishes
	// while still hidden past hiddenIdle, gpuReady drops the newly prepared
	// device immediately rather than pinning it in the tray.
	s.occluded = true
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	h.releaseHiddenGPU()
	droppedBeforeReady := dropped
	made = true
	for _, ready := range asked {
		ready()
	}
	if h.gpuWaiting || dropped != droppedBeforeReady+1 {
		t.Fatalf("the device came while hidden: waiting %v, dropped %d (want %d)", h.gpuWaiting, dropped, droppedBeforeReady+1)
	}
	s.occluded = false
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
	frame()
	if calls != 2 || len(renderers) != 1 || renderers[0].frames != 1 || s.presented != 1 {
		t.Fatalf("shown again: asked %d times, %d renderers, %d frames on the GPU, %d in memory",
			calls, len(renderers), renderers[0].frames, s.presented)
	}
	for _, g := range renderers {
		if g.released != 0 {
			t.Errorf("a renderer was released %d times", g.released)
		}
	}
}

// TestHiddenReleaseCancelledByClose checks that a window closed while its
// release is armed neither releases its renderer twice nor runs anything
// after the close.
func TestHiddenReleaseCancelledByClose(t *testing.T) {
	var made []*testGPU
	h, s, _ := hiddenGPUHost(t, nil, func() (gpuRenderer, error) {
		g := &testGPU{}
		made = append(made, g)
		return g, nil
	})
	frame := func() { h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame}) }
	frame()
	s.occluded = true
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	h.detach()
	if h.hiddenRelease != nil {
		t.Fatal("closed, the release of the renderer was left armed")
	}
	if made[0].released != 1 || h.gpu != nil {
		t.Fatalf("closed: renderer released %d times, kept %v", made[0].released, h.gpu != nil)
	}
	// The timer's callback runs after the close: nothing does.
	h.releaseHiddenGPU()
	if made[0].released != 1 || h.gpu != nil {
		t.Fatalf("after the close: renderer released %d times, kept %v", made[0].released, h.gpu != nil)
	}
}
