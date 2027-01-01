//go:build darwin && !ios

package e2e

import (
	"image"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// TestContentWindowFullScreenFrame takes a window of native UI into full
// screen and out of it, its content unchanged since it last changed size, and
// checks that the content drew at the new size on the way, and shows at the
// window's own once out. AppKit animates a picture of the window that it takes
// once it resized it: without that frame, it was the last one, stretched to the
// new size, and the content jumped to its size once the window was there.
func TestContentWindowFullScreenFrame(t *testing.T) {
	const width = 500
	var drawn int // the width the content last drew at, on the main thread
	w := newWindow(t, mygo.WindowOptions{
		Title: "Frame of full screen", Width: width, Height: squaresTall, UseContentSize: true,
		Content: ui.View(func() {
			squares(ui.NewSignal(5)).Draw(func(_ *ui.Painter, r ui.Rect) { drawn = int(r.W + 0.5) })
		}),
	})
	watchFullScreen(t, w)
	// The cleanup may leave full screen too.
	entered, left := make(chan int, 2), make(chan int, 3)
	w.OnEnterFullScreen(func() { entered <- drawn })
	w.OnLeaveFullScreen(func() { left <- drawn })
	waitOnScreen(w)
	// Twice, as the frame before the second is that of leaving.
	for range 2 {
		idle(t, w) // the frames of this size are done
		w.SetFullScreen(true)
		if got := wait.For(t, "the window in full screen", entered); got <= width {
			t.Errorf("in full screen, the content had last drawn %d points wide, want more than %d", got, width)
		}
		idle(t, w)
		w.SetFullScreen(false)
		if got := wait.For(t, "the window out of full screen", left); got != width {
			t.Errorf("out of full screen, the content had last drawn %d points wide, want %d", got, width)
		}
	}
	waitOnScreen(w) // the window server has no image of it right away
	var img *image.RGBA
	var ok bool
	if !wait.Poll(func() bool {
		mygo.RunOnMain(func() { img, ok = darwin.TestWindowPixels(w.NativeHandle()) })
		if !ok {
			return true
		}
		x, sw, sh := firstSquare(img)
		return abs(img.Bounds().Dx()-width) <= 1 && abs(x-squareMargin) <= 2 && abs(sw-squareSide) <= 2 && abs(sh-squareSide) <= 2
	}) || !ok {
		if !ok {
			t.Skip("the window server gives no image of the window")
		}
		x, sw, sh := firstSquare(img)
		t.Fatalf("the screen never showed the window %d points wide with its first square at x %d, %d×%d (waited %v): %d wide, the square at x %d, %d×%d",
			width, squareMargin, squareSide, squareSide, wait.Guard, img.Bounds().Dx(), x, sw, sh)
	}
}
