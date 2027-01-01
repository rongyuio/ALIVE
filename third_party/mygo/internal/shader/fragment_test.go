package shader_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir/glsl"
	"github.com/egoist/mygo/internal/shaderir/hlsl"
	"github.com/egoist/mygo/internal/shaderir/msl"
)

// The backends write a shader as a function for the renderers to call,
// as the files beside testdata/mygo/fragment.go hold, which MYGO_UPDATE_SHADERS
// writes anew, reading what it draws of an instance (InstanceUniform) from
// the renderer's code, as ui/shader has them.
func TestFragment(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "mygo", "fragment.go"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := shader.CompileFragment(src)
	if err != nil {
		t.Fatal(err)
	}
	for ext, got := range map[string]string{
		"metal": msl.Fragment(p, "shaderFragment", shader.InstanceUniform),
		"glsl":  glsl.Fragment(p, "shaderFragment", glsl.Options{FlipY: "flipY", FlipRows: "flipRowsOf", Instance: shader.InstanceUniform}),
		"hlsl":  hlsl.Fragment(p, "shaderFragment", 2, 6, shader.InstanceUniform),
	} {
		name := filepath.Join("testdata", "mygo", "fragment.expected."+ext)
		if os.Getenv("MYGO_UPDATE_SHADERS") != "" {
			if err := os.WriteFile(name, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s: got\n%s", name, got)
		}
		// A uint loop steps by a uint, and HLSL makes a vector of one scalar
		// by a cast, as it does not spread one.
		if !strings.Contains(got, "+= 2u") {
			t.Errorf("%s: the uint loop does not step by 2u", name)
		}
		if ext == "hlsl" && !strings.Contains(got, "(uint3)(") {
			t.Errorf("%s: uvec3 of a scalar is not a cast", name)
		}
	}
}

// Shaders read uints and ints as two kinds of integer, which mix only in
// shifts, and constants must fit theirs.
func TestUint(t *testing.T) {
	for _, c := range []struct {
		body, err string
	}{
		{"var x uint = 0xFFFFFFFF; _ = x", ""},
		{"var a uint; x := a * 2654435769; _ = x", ""},
		{"x := uint(3) * 2654435769; _ = x", "overflows uint"},
		{"var x uint = 1 << 32; _ = x", "overflows uint"},
		{"x := uint(-1); _ = x", "cannot convert"},
		{"var a int; var b uint; _ = a + b", "types don't match"},
		{"var a uint; _ = a << 3; _ = a >> int(dst.x); _ = 1 << a", ""},
		{"var v uvec2; v.x ^= 7; v %= 3; _ = v.yx + uvec2(dst.xy)", ""},
		{"x := int(2654435769); _ = x", "overflows int"},
		{"_ = max(uint(1), 2, 3); _ = clamp(uvec2(1), uint(0), 4)", ""},
		{"x := ^uint(0); y := ^N; _, _ = x, y", ""},
		{"x := -uint(1); _ = x", "overflows uint"},
		{"i := 5; var u uint = 1; i >>= u; i <<= N; _ = i", ""},
		{"s := uint(0); for i := uint(0); i < 3000000000; i++ { s += i }; _ = s", ""},
		{"s := uint(0); for i := uint(4000000000); i > 3000000000; i -= 3000000000 { s += i }; _ = s", ""},
		{"s := uint(0); for i := uint(0); i < 5000000000; i++ { s += i }; _ = s", "overflows uint"},
		{"var n uint; s := uint(0); for i := range n { s += i }; for i := range N { s += i }; _ = s", ""},
		{"var a [4]float; var u uint; _ = a[u]", ""},
		{"var m int; var x uint = 1 << m; y := N & (1 << m); x |= 1 << m; _, _ = x, y", ""},
		{"var m int; var f float = 1 << m; _ = f", "cannot use type int as type float"},
		{"var m int; x := 1 << m; var u uint; _ = x + u", "types don't match"},
	} {
		src := "package main\n\nconst N uint = 7\n\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\t" + c.body + "\n\treturn dst\n}\n"
		_, err := shader.CompileFragment([]byte(src))
		switch {
		case c.err == "" && err != nil:
			t.Errorf("%s: %v", c.body, err)
		case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
			t.Errorf("%s: %v, want an error saying %q", c.body, err, c.err)
		}
	}
}

// Integer constants are written as uints exactly where they are: a shift
// of an untyped constant by a count that is not one takes the type of its
// context, as in Go, and int where it has none.
func TestUntypedShift(t *testing.T) {
	src := `package main

const N uint = 7

func top(m int) uint {
	return 1 << m
}

func Fragment(dst vec4, pos vec2) vec4 {
	m := int(pos.x)
	var x uint = 1 << m
	y := N & ^(1 << m)
	i := 1 << m
	return vec4(float(x), float(y), float(i), float(top(m)))
}
`
	p, err := shader.CompileFragment([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	got := glsl.Fragment(p, "shaderFragment", glsl.Options{FlipY: "flipY"})
	for _, want := range []string{
		"return (1u) << (l0);",
		" = (1u) << (l2);",
		" = (7u) & (~((1u) << (l2)));",
		" = (1) << (l2);",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

// A held uint index built from an untyped shift and a multi-assigned uint
// constant both declare uint temporaries, as GLSL ES requires.
func TestHeldUintIndex(t *testing.T) {
	src := `package main

func Fragment(dst vec4, pos vec2) vec4 {
	var a [8]int
	u := uint(1)
	i := uint(0)
	i, a[(1<<u)+i] = 3, int(pos.x)
	return vec4(float(i), float(a[2]), float(a[5]), 1)
}
`
	p, err := shader.CompileFragment([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	got := glsl.Fragment(p, "shaderFragment", glsl.Options{FlipY: "flipY"})
	for _, want := range []string{
		"uint l5 = 0u;",
		"uint l7 = 0u;",
		"l5 = 3u;",
		"l7 = ((1u) << (l3)) + (l4);",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

// Redeclaring a function MyGo declares for shaders is an error at the
// shader's declaration, not in MyGo's source after it.
func TestRedeclaredBridge(t *testing.T) {
	src := "package main\n\nfunc rectSize() vec2 {\n\treturn vec2(0)\n}\n\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\treturn dst\n}\n"
	_, err := shader.CompileFragment([]byte(src))
	if err == nil || !strings.HasPrefix(err.Error(), "3:6: rectSize redeclared") {
		t.Errorf("%v, want an error at 3:6", err)
	}
}

// A shader needs its entry point.
func TestNoEntry(t *testing.T) {
	if _, err := shader.CompileFragment([]byte("package main\n\nfunc main() {}\n")); err == nil {
		t.Error("a shader without Fragment compiled")
	}
}

// TestLinearSampleGLSL checks that GLSL fragment libraries emit hardware
// textureLod linear sampling for image0Sample..image3Sample, layerSample
// and backdropSample, keep texelFetch for image*At, honor FlipRows, avoid
// bare texture() calls in dynamic loops/branches, and only pass declared
// global sampler uniforms to textureSize (SwiftShader 4, #4470).
func TestLinearSampleGLSL(t *testing.T) {
	bareTexture := regexp.MustCompile(`\btexture\s*\(`)
	uniformSampler := regexp.MustCompile(`(?m)^\s*uniform\s+sampler2D\s+(\w+)\s*;`)
	textureSizeArg := regexp.MustCompile(`textureSize\(\s*(\w+)\s*,`)

	t.Run("all slots plus layer and backdrop", func(t *testing.T) {
		src := `package main

func Fragment(dst vec4, pos vec2) vec4 {
	return image0Sample(pos) + image1Sample(pos) + image2Sample(pos) + image3Sample(pos) + layerSample(pos) + backdropSample(pos)
}
`
		p, err := shader.CompileFragment([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		got := glsl.Fragment(p, "shaderFragment", glsl.Options{FlipY: "true", FlipRows: "uShaderFlipRows"})
		for i := range shader.MaxImages {
			for _, want := range []string{
				fmt.Sprintf("vec2 ts = vec2(textureSize(T%d, 0));", i),
				fmt.Sprintf("int fh = uShaderFlipRows[%d];", i),
				fmt.Sprintf("return textureLod(T%d, q / ts, 0.0) * w.x * w.y;", i),
			} {
				if !strings.Contains(got, want) {
					t.Errorf("slot %d missing %q in\n%s", i, want, got)
				}
			}
		}
		if strings.Contains(got, "texelFetch") {
			t.Errorf("sample-only shader unexpectedly emitted texelFetch:\n%s", got)
		}
		if bareTexture.MatchString(got) {
			t.Errorf("sample-only shader emitted bare texture() instead of textureLod():\n%s", got)
		}

		// SwiftShader 4 guard (#4470): every textureSize call must reference a
		// declared global uniform sampler2D, never a function parameter.
		uniforms := map[string]bool{}
		for _, m := range uniformSampler.FindAllStringSubmatch(got, -1) {
			uniforms[m[1]] = true
		}
		calls := textureSizeArg.FindAllStringSubmatch(got, -1)
		if len(calls) != shader.MaxImages {
			t.Errorf("got %d textureSize calls, want %d:\n%s", len(calls), shader.MaxImages, got)
		}
		for _, m := range calls {
			if !uniforms[m[1]] {
				t.Errorf("textureSize references %q, which is not a global uniform sampler2D:\n%s", m[1], got)
			}
		}
	})

	t.Run("layerSample and backdropSample individually", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			call string
			slot int
		}{
			{"layerSample", "layerSample(pos)", shader.LayerImage},
			{"backdropSample", "backdropSample(pos)", shader.BackdropImage},
		} {
			t.Run(tc.name, func(t *testing.T) {
				src := fmt.Sprintf("package main\n\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\treturn %s\n}\n", tc.call)
				p, err := shader.CompileFragment([]byte(src))
				if err != nil {
					t.Fatal(err)
				}
				got := glsl.Fragment(p, "shaderFragment", glsl.Options{FlipY: "true", FlipRows: "uShaderFlipRows"})
				wantSize := fmt.Sprintf("textureSize(T%d, 0)", tc.slot)
				wantLod := fmt.Sprintf("textureLod(T%d, q / ts, 0.0)", tc.slot)
				if !strings.Contains(got, wantSize) || !strings.Contains(got, wantLod) {
					t.Errorf("%s missing %q or %q:\n%s", tc.name, wantSize, wantLod, got)
				}
				if strings.Contains(got, "texelFetch") {
					t.Errorf("%s unexpectedly emitted texelFetch:\n%s", tc.name, got)
				}
			})
		}
	})

	t.Run("image0At keeps texelFetch without textureLod", func(t *testing.T) {
		src := `package main

func Fragment(dst vec4, pos vec2) vec4 {
	return image0At(pos)
}
`
		p, err := shader.CompileFragment([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		got := glsl.Fragment(p, "shaderFragment", glsl.Options{FlipY: "true", FlipRows: "uShaderFlipRows"})
		if !strings.Contains(got, "texelFetch(T0,") {
			t.Errorf("image0At missing texelFetch(T0, ...):\n%s", got)
		}
		if strings.Contains(got, "textureLod") || strings.Contains(got, "textureSize") {
			t.Errorf("image0At-only shader unexpectedly emitted textureLod/textureSize:\n%s", got)
		}
	})

	t.Run("FlipRows empty omits row flip", func(t *testing.T) {
		src := `package main

func Fragment(dst vec4, pos vec2) vec4 {
	return image0Sample(pos)
}
`
		p, err := shader.CompileFragment([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		got := glsl.Fragment(p, "shaderFragment", glsl.Options{FlipY: "true"})
		if !strings.Contains(got, "textureLod(T0, q / ts, 0.0)") {
			t.Errorf("missing textureLod:\n%s", got)
		}
		for _, bad := range []string{"int fh =", "q.y = float(fh)", "flipRows"} {
			if strings.Contains(got, bad) {
				t.Errorf("FlipRows empty unexpectedly emitted %q:\n%s", bad, got)
			}
		}
	})

	t.Run("dynamic loop and non-uniform branch use textureLod", func(t *testing.T) {
		src := `package main

var Steps int

func Fragment(dst vec4, pos vec2) vec4 {
	sum := vec4(0)
	if pos.x > rectSize().x*0.5 {
		for i := 0; i < Steps; i++ {
			sum += image0Sample(pos + vec2(float(i)*0.5, 0))
		}
	} else {
		sum = image0Sample(pos)
	}
	return sum / max(float(Steps), 1)
}
`
		p, err := shader.CompileFragment([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		got := glsl.Fragment(p, "shaderFragment", glsl.Options{FlipY: "true", FlipRows: "uShaderFlipRows"})
		if !strings.Contains(got, "textureLod(T0, q / ts, 0.0)") {
			t.Errorf("dynamic loop/branch shader missing textureLod:\n%s", got)
		}
		if bareTexture.MatchString(got) {
			t.Errorf("dynamic loop/branch shader emitted bare texture():\n%s", got)
		}
		if strings.Contains(got, "texelFetch") {
			t.Errorf("dynamic loop/branch sample shader unexpectedly emitted texelFetch:\n%s", got)
		}
	})

	t.Run("non-library glsl.Compile unchanged", func(t *testing.T) {
		src := `package main

func Fragment(dst vec4, pos vec2) vec4 {
	return image0Sample(pos)
}
`
		p, err := shader.CompileFragment([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		_, fs := glsl.Compile(p, glsl.GLSLVersionES300, -1)
		if !strings.Contains(fs, "texelFetch(T0,") {
			t.Errorf("glsl.Compile should keep four-tap texelFetch body:\n%s", fs)
		}
		if strings.Contains(fs, "textureLod") {
			t.Errorf("glsl.Compile should not emit library-only textureLod:\n%s", fs)
		}
	})
}
