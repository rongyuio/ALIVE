//go:build (amd64 || arm64 || loong64) && !android

package shader

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"regexp"
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gl"
	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir"
)

// Linux's windows draw with Vulkan; the GL renderer, of browsers and
// Android, draws offscreen here in tests, from the GLSL shaders compile
// to for it too.
func init() {
	alsoCode = func(p *shaderir.Program, fx *scene.Effect) { glslCode(p, fx) }
}

// TestOpenGL checks that OpenGL 3.3 and OpenGL ES 3.0 draw a shader, its
// uniforms and its images, a bitmap and a canvas, as the CPU does.
func TestOpenGL(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := MustCompile(testSource)
	for _, es := range []bool{false, true} {
		sc := testScene(s)
		o, err := gl.NewOffscreen(es, sc.Width, sc.Height)
		if err != nil {
			t.Skip(err)
		}
		t.Log(o.Info())
		pix, err := o.Render(sc)
		o.Release()
		if err != nil {
			t.Fatal(err)
		}
		name := "ui-shader-gl"
		if es {
			name += "-es"
		}
		gputest.Compare(t, name, pix, sc.Width*4, sc)
	}
}

// TestOpenGLBools checks that OpenGL reads bool uniforms as the CPU does.
func TestOpenGLBools(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sc := boolScene()
	o, err := gl.NewOffscreen(false, sc.Width, sc.Height)
	if err != nil {
		t.Skip(err)
	}
	defer o.Release()
	pix, err := o.Render(sc)
	if err != nil {
		t.Fatal(err)
	}
	gputest.Compare(t, "ui-shader-gl-bools", pix, sc.Width*4, sc)
}

// TestOpenGLDfdy checks that dfdy grows downward on OpenGL, in a canvas
// and in the frame, whose rows go up.
func TestOpenGLDfdy(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, es := range []bool{false, true} {
		sc := dfdyScene()
		o, err := gl.NewOffscreen(es, sc.Width, sc.Height)
		if err != nil {
			t.Skip(err)
		}
		pix, err := o.Render(sc)
		o.Release()
		if err != nil {
			t.Fatal(err)
		}
		checkDfdy(t, pix, sc.Width*4)
	}
}

// TestOpenGLMasked checks that OpenGL fills mask glyphs with a shader, as
// text and paths, as the CPU does.
func TestOpenGLMasked(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, es := range []bool{false, true} {
		sc := maskedScene(MustCompile(maskedSource))
		o, err := gl.NewOffscreen(es, sc.Width, sc.Height)
		if err != nil {
			t.Skip(err)
		}
		pix, err := o.Render(sc)
		o.Release()
		if err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, "ui-shader-gl-masked", pix, sc.Width*4, sc)
	}
}

// TestOpenGLEffect checks that OpenGL draws an effect's shader from its
// content, as the CPU does.
func TestOpenGLEffect(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, es := range []bool{false, true} {
		for name, sc := range effectScenes(MustCompile(effectSource)) {
			o, err := gl.NewOffscreen(es, sc.Width, sc.Height)
			if err != nil {
				t.Skip(err)
			}
			pix, err := o.Render(sc)
			o.Release()
			if err != nil {
				t.Fatal(err)
			}
			gputest.Compare(t, "ui-shader-gl-effect-"+name, pix, sc.Width*4, sc)
		}
	}
}

// TestOpenGLBackdrop checks that OpenGL gives a shader its backdrop, as
// the CPU does.
func TestOpenGLBackdrop(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, es := range []bool{false, true} {
		for name, sc := range backdropCases() {
			o, err := gl.NewOffscreen(es, sc.Width, sc.Height)
			if err != nil {
				t.Skip(err)
			}
			pix, err := o.Render(sc)
			o.Release()
			if err != nil {
				t.Fatal(err)
			}
			gputest.Compare(t, "ui-shader-gl-backdrop-"+name, pix, sc.Width*4, sc)
		}
	}
}

// TestOpenGLInstances checks that OpenGL draws the quads of one draw
// (DrawInstances), each with its data and index, as the CPU does.
func TestOpenGLInstances(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, es := range []bool{false, true} {
		sc := instancesScene(MustCompile(instancesSource))
		o, err := gl.NewOffscreen(es, sc.Width, sc.Height)
		if err != nil {
			t.Skip(err)
		}
		pix, err := o.Render(sc)
		o.Release()
		if err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, "ui-shader-gl-instances", pix, sc.Width*4, sc)
	}
}

// TestOpenGLUnboundSample checks that sampling unbound images (size == 0)
// returns exact transparent black without NaNs under OpenGL 3.3 and ES 3.0.
func TestOpenGLUnboundSample(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	raw := MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	return image0Sample(pos) + image1Sample(pos) + image2Sample(pos) + image3Sample(pos)
}
`)
	// Comparing each channel to 0 fails on NaN as well as non-zero values.
	zeroCheck := MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	c := image0Sample(pos) + image1Sample(pos) + image2Sample(pos) + image3Sample(pos)
	if c.r == 0 && c.g == 0 && c.b == 0 && c.a == 0 {
		return vec4(0, 1, 0, 1)
	}
	return vec4(1, 0, 0, 1)
}
`)
	makeScene := func(s *Shader) *scene.Scene {
		words := make([]uint32, s.words)
		words[scaleWord-2], words[scaleWord-1] = math.Float32bits(32), math.Float32bits(32)
		words[scaleWord] = math.Float32bits(1)
		sc := &scene.Scene{Width: 32, Height: 32}
		sc.Ops = append(sc.Ops, scene.Op{Kind: scene.OpEffect, Rect: scene.Rect{W: 32, H: 32}})
		sc.Effects = append(sc.Effects, scene.EffectOp{Effect: s.fx, Uniforms: words})
		return sc
	}
	for _, es := range []bool{false, true} {
		o, err := gl.NewOffscreen(es, 32, 32)
		if err != nil {
			t.Skip(err)
		}
		scRaw := makeScene(raw)
		pixRaw, err := o.Render(scRaw)
		if err != nil {
			o.Release()
			t.Fatal(err)
		}
		gputest.Compare(t, "ui-shader-gl-unbound-raw", pixRaw, scRaw.Width*4, scRaw)
		for i := 0; i < len(pixRaw); i += 4 {
			if got := [4]byte(pixRaw[i : i+4]); got != [4]byte{0, 0, 0, 0} {
				o.Release()
				t.Fatalf("es=%v: unbound sample pixel %d = %v, want transparent black", es, i/4, got)
			}
		}

		scCheck := makeScene(zeroCheck)
		pixCheck, err := o.Render(scCheck)
		o.Release()
		if err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, "ui-shader-gl-unbound-check", pixCheck, scCheck.Width*4, scCheck)
		for i := 0; i < len(pixCheck); i += 4 {
			// BGRA: green is {0, 255, 0, 255}.
			if got := [4]byte(pixCheck[i : i+4]); got != [4]byte{0, 255, 0, 255} {
				t.Fatalf("es=%v: unbound zero/NaN check pixel %d = %v, want green", es, i/4, got)
			}
		}
	}
}

// TestOpenGLDegenerateImages checks 1×1, 1×N and N×1 bitmaps and flipped
// canvases with image0Sample, image1Sample and layerSample under OpenGL 3.3
// and OpenGL ES 3.0.
func TestOpenGLDegenerateImages(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	samplePair := MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	// Extend past all four edges to exercise clamping and interpolation.
	u := (pos/rectSize()*1.5 - 0.25) * image0Size()
	a := image0Sample(u)
	b := image1Sample(u)
	if pos.y < rectSize().y*0.5 {
		return a
	}
	return b
}
`)
	layerFX := MustCompile(`package main

func LayerEffect(pos vec2) vec4 {
	// Sample inside and slightly outside the element's content bounds.
	return layerSample(pos*1.2 - rectSize()*0.1)
}
`)
	dims := [][2]int{{1, 1}, {1, 8}, {8, 1}}
	for _, es := range []bool{false, true} {
		for _, d := range dims {
			w, h := d[0], d[1]
			bmp := image.NewRGBA(image.Rect(0, 0, w, h))
			cv := scene.NewCanvas(w, h)
			for y := range h {
				for x := range w {
					r := uint8(40 + x*28)
					g := uint8(40 + y*28)
					bmp.SetRGBA(x, y, color.RGBA{R: r, G: g, B: 180, A: 255})
					cv.Scene.Ops = append(cv.Scene.Ops, scene.Op{
						Kind:  scene.OpFill,
						Rect:  scene.Rect{X: float32(x), Y: float32(y), W: 1, H: 1},
						Color: scene.Color{R: g, G: 220 - r/2, B: r, A: 255},
					})
				}
			}
			words := make([]uint32, samplePair.words)
			words[0], words[1] = math.Float32bits(float32(w)), math.Float32bits(float32(h))
			words[2], words[3] = math.Float32bits(float32(w)), math.Float32bits(float32(h))
			words[scaleWord-2], words[scaleWord-1] = math.Float32bits(64), math.Float32bits(64)
			words[scaleWord] = math.Float32bits(1)
			sc := &scene.Scene{Width: 64, Height: 64, Clear: scene.Color{R: 230, G: 230, B: 230, A: 255}}
			sc.Ops = append(sc.Ops, scene.Op{Kind: scene.OpEffect, Rect: scene.Rect{W: 64, H: 64}})
			sc.Effects = append(sc.Effects, scene.EffectOp{
				Effect:   samplePair.fx,
				Uniforms: words,
				Images:   [4]*scene.Image{scene.NewImage(bmp), cv},
			})

			o, err := gl.NewOffscreen(es, sc.Width, sc.Height)
			if err != nil {
				t.Skip(err)
			}
			pix, err := o.Render(sc)
			o.Release()
			if err != nil {
				t.Fatal(err)
			}
			gputest.Compare(t, fmt.Sprintf("ui-shader-gl-degenerate-%dx%d-es%v", w, h, es), pix, sc.Width*4, sc)

			// Exercise layerSample on both exact and padded flipped canvases.
			for _, pad := range []int{0, 16} {
				cw, ch := w+pad, h+pad
				layerCanvas := scene.NewCanvas(cw, ch)
				if pad > 0 {
					// Bright magenta in padding beyond logical content (w, h).
					layerCanvas.Scene.Ops = append(layerCanvas.Scene.Ops, scene.Op{
						Kind:  scene.OpFill,
						Rect:  scene.Rect{W: float32(cw), H: float32(ch)},
						Color: scene.Color{R: 255, G: 0, B: 255, A: 255},
					})
				}
				for y := range h {
					for x := range w {
						layerCanvas.Scene.Ops = append(layerCanvas.Scene.Ops, scene.Op{
							Kind:  scene.OpFill,
							Rect:  scene.Rect{X: float32(x), Y: float32(y), W: 1, H: 1},
							Color: scene.Color{R: uint8(30 + x*25), G: uint8(160 - y*15), B: uint8(60 + (x+y)*15), A: 255},
						})
					}
				}
				lwords := make([]uint32, layerFX.words)
				lwords[2*shader.LayerImage], lwords[2*shader.LayerImage+1] = math.Float32bits(float32(w)), math.Float32bits(float32(h))
				lwords[scaleWord-2], lwords[scaleWord-1] = math.Float32bits(float32(w)), math.Float32bits(float32(h))
				lwords[scaleWord] = math.Float32bits(1)
				lsc := &scene.Scene{Width: 32, Height: 32, Clear: scene.Color{R: 240, G: 240, B: 240, A: 255}}
				lsc.Ops = append(lsc.Ops, scene.Op{Kind: scene.OpEffect, Rect: scene.Rect{X: 8, Y: 8, W: float32(w), H: float32(h)}})
				var limages [4]*scene.Image
				limages[shader.LayerImage] = layerCanvas
				lsc.Effects = append(lsc.Effects, scene.EffectOp{Effect: layerFX.fx, Uniforms: lwords, Images: limages})

				lo, err := gl.NewOffscreen(es, lsc.Width, lsc.Height)
				if err != nil {
					t.Skip(err)
				}
				lpix, err := lo.Render(lsc)
				lo.Release()
				if err != nil {
					t.Fatal(err)
				}
				gputest.Compare(t, fmt.Sprintf("ui-shader-gl-layer-%dx%d-pad%d-es%v", w, h, pad, es), lpix, lsc.Width*4, lsc)
			}
		}
	}
}

// TestOpenGLBackdropReuse checks that sampling beyond the logical edge of a
// smaller backdrop inside a previously larger r.backdrop[0] texture does not
// bleed stale padding pixels from earlier frames.
func TestOpenGLBackdropReuse(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sh := MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	// Sample far past the right/bottom and left/top edges of the backdrop.
	a := backdropSample(pos + vec2(12, 12))
	b := backdropSample(pos - vec2(12, 12))
	return mix(a, b, 0.5)
}
`)
	makeScene := func(bg scene.Color, r scene.Rect, blur float32) *scene.Scene {
		sc := &scene.Scene{Width: 240, Height: 120, Clear: bg}
		sc.Ops = append(sc.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{W: 240, H: 120}, Color: bg})
		bk := sc.BackdropOf(r, blur, sc.Width, sc.Height)
		tw, th := bk.Size()
		words := make([]uint32, sh.words)
		f := func(i int, v float32) { words[i] = math.Float32bits(v) }
		f(2*shader.BackdropImage, float32(tw))
		f(2*shader.BackdropImage+1, float32(th))
		f(scaleWord-2, r.W)
		f(scaleWord-1, r.H)
		f(scaleWord, 1)
		f(row0Word, 1)
		f(row0Word+2, r.X)
		f(row1Word+1, 1)
		f(row1Word+2, r.Y)
		f(areaWord, float32(bk.Area.Min.X))
		f(areaWord+1, float32(bk.Area.Min.Y))
		f(areaWord+2, float32(bk.Down))
		sc.Ops = append(sc.Ops, scene.Op{Kind: scene.OpEffect, Rect: r, Start: 0})
		sc.Effects = append(sc.Effects, scene.EffectOp{Effect: sh.fx, Uniforms: words, Blur: blur})
		return sc
	}
	magenta := scene.Color{R: 255, G: 0, B: 255, A: 255}
	green := scene.Color{R: 20, G: 180, B: 60, A: 255}
	for _, es := range []bool{false, true} {
		o, err := gl.NewOffscreen(es, 240, 120)
		if err != nil {
			t.Skip(err)
		}
		// Frame 1: allocate a large r.backdrop[0] filled with bright magenta.
		large := makeScene(magenta, scene.Rect{W: 240, H: 120}, 0)
		if _, err := o.Render(large); err != nil {
			o.Release()
			t.Fatal(err)
		}
		// Frames 2–3: reuse the larger r.backdrop[0] for small sharp & blurred
		// green backdrops, verifying zero magenta bleed from padding texels.
		for _, blur := range []float32{0, 4} {
			smallRect := scene.Rect{X: 40, Y: 30, W: 40, H: 30}
			small := makeScene(green, smallRect, blur)
			pix, err := o.Render(small)
			if err != nil {
				o.Release()
				t.Fatal(err)
			}
			gputest.Compare(t, fmt.Sprintf("ui-shader-gl-backdrop-reuse-blur%.0f-es%v", blur, es), pix, small.Width*4, small)
			for y := 30; y < 60; y++ {
				for x := 40; x < 80; x++ {
					p := pix[y*small.Width*4+x*4:][:4] // BGRA
					if p[2] > 30 || p[1] < 170 || p[0] > 70 {
						o.Release()
						t.Fatalf("es=%v blur=%.0f: pixel (%d,%d) = BGRA%v bled stale magenta backdrop padding", es, blur, x, y, p)
					}
				}
			}
		}
		o.Release()
	}
}

// TestOpenGLDynamicSample checks image0Sample and image1Sample inside a
// dynamic uniform-bounded loop and non-uniform per-pixel branch under both
// OpenGL 3.3 and OpenGL ES 3.0.
func TestOpenGLDynamicSample(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sh := MustCompile(`package main

var Steps int

func Fragment(dst vec4, pos vec2) vec4 {
	u := pos / rectSize() * image0Size()
	acc := vec4(0)
	if pos.x < rectSize().x*0.5 {
		for i := 0; i < Steps; i++ {
			acc += image0Sample(u + vec2(float(i)*0.75, float(i)*0.25))
		}
		return acc / float(Steps)
	}
	for i := 0; i < Steps; i++ {
		acc += image1Sample(u + vec2(-float(i)*0.5, float(i)*0.5))
	}
	return acc / float(Steps)
}
`)
	bmp := image.NewRGBA(image.Rect(0, 0, 24, 16))
	for y := range 16 {
		for x := range 24 {
			bmp.SetRGBA(x, y, color.RGBA{R: uint8(x * 10), G: uint8(y * 15), B: 140, A: 255})
		}
	}
	cv := scene.NewCanvas(24, 16)
	cv.Scene.Ops = []scene.Op{
		{Kind: scene.OpFill, Rect: scene.Rect{W: 12, H: 8}, Color: scene.Color{R: 220, G: 50, B: 40, A: 255}},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 12, W: 12, H: 8}, Color: scene.Color{R: 40, G: 110, B: 230, A: 255}},
		{Kind: scene.OpFill, Rect: scene.Rect{Y: 8, W: 24, H: 8}, Color: scene.Color{R: 40, G: 190, B: 80, A: 255}},
	}
	words := make([]uint32, sh.words)
	words[0], words[1] = math.Float32bits(24), math.Float32bits(16)
	words[2], words[3] = math.Float32bits(24), math.Float32bits(16)
	words[scaleWord-2], words[scaleWord-1] = math.Float32bits(96), math.Float32bits(64)
	words[scaleWord] = math.Float32bits(1)
	u := sh.uniforms["Steps"]
	set(words[u.word:u.word+u.n], u.t.Scalar(), "Steps", 4)
	sc := &scene.Scene{Width: 96, Height: 64, Clear: scene.Color{R: 240, G: 240, B: 240, A: 255}}
	sc.Ops = append(sc.Ops, scene.Op{Kind: scene.OpEffect, Rect: scene.Rect{W: 96, H: 64}})
	sc.Effects = append(sc.Effects, scene.EffectOp{
		Effect:   sh.fx,
		Uniforms: words,
		Images:   [4]*scene.Image{scene.NewImage(bmp), cv},
	})

	for _, es := range []bool{false, true} {
		o, err := gl.NewOffscreen(es, sc.Width, sc.Height)
		if err != nil {
			t.Skip(err)
		}
		pix, err := o.Render(sc)
		o.Release()
		if err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, fmt.Sprintf("ui-shader-gl-dynamic-es%v", es), pix, sc.Width*4, sc)
	}
}

// TestOpenGLDownscaledSample checks the edge-fade behavior when the logical
// image size exceeds the uploaded texture size (ts < size, as happens when
// an oversized bitmap is scaled down to GL_MAX_TEXTURE_SIZE).
func TestOpenGLDownscaledSample(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sh := MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	// Sample from 0..16 across a 4×4 backing texture with logical size 16×16.
	return image0Sample(pos / rectSize() * image0Size())
}
`)
	bmp := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			bmp.SetRGBA(x, y, color.RGBA{R: uint8(160 + x*25), G: uint8(60 + y*40), B: 90, A: 255})
		}
	}
	words := make([]uint32, sh.words)
	// Logical size (16, 16) exceeds the 4×4 texture size (ts < size).
	words[0], words[1] = math.Float32bits(16), math.Float32bits(16)
	words[scaleWord-2], words[scaleWord-1] = math.Float32bits(64), math.Float32bits(64)
	words[scaleWord] = math.Float32bits(1)
	sc := &scene.Scene{Width: 64, Height: 64}
	sc.Ops = append(sc.Ops, scene.Op{Kind: scene.OpEffect, Rect: scene.Rect{W: 64, H: 64}})
	sc.Effects = append(sc.Effects, scene.EffectOp{
		Effect:   sh.fx,
		Uniforms: words,
		Images:   [4]*scene.Image{scene.NewImage(bmp)},
	})

	for _, es := range []bool{false, true} {
		o, err := gl.NewOffscreen(es, sc.Width, sc.Height)
		if err != nil {
			t.Skip(err)
		}
		pix, err := o.Render(sc)
		o.Release()
		if err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, fmt.Sprintf("ui-shader-gl-downscaled-es%v", es), pix, sc.Width*4, sc)
	}
}

// TestOpenGLEffectSourceTextureSizesOfUniforms checks that the full assembled
// GLSL effect shader produced for a user shader sampling all image slots only
// passes global uniform sampler2D variables to textureSize (SwiftShader 4, #4470).
func TestOpenGLEffectSourceTextureSizesOfUniforms(t *testing.T) {
	sh := MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	return image0Sample(pos) + image1Sample(pos) + backdropSample(pos) + image3Sample(pos)
}
`)
	src := gl.EffectSource(sh.fx.GLSL)
	uniforms := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*uniform\s+sampler2D\s+(\w+)\s*;`).FindAllStringSubmatch(src, -1) {
		uniforms[m[1]] = true
	}
	calls := regexp.MustCompile(`textureSize\(\s*(\w+)`).FindAllStringSubmatch(src, -1)
	if len(calls) == 0 {
		t.Fatal("found no textureSize calls in assembled effect GLSL")
	}
	for _, m := range calls {
		if !uniforms[m[1]] {
			t.Errorf("assembled effect GLSL passes %q (not a uniform sampler2D) to textureSize", m[1])
		}
	}
}
