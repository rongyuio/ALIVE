package markdown

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

func testPNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFileImagesLoadsInsideDir(t *testing.T) {
	dir := t.TempDir()
	pngData := testPNGBytes(t)
	svgData := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8" fill="#f00"/></svg>`)

	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "logo.png"), pngData, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "icon.svg"), svgData, 0o644); err != nil {
		t.Fatal(err)
	}

	load := FileImages(dir)

	ctx := t.Context()
	for _, ref := range []string{"logo.png", "./logo.png", "sub/../logo.png"} {
		src, err := load(ctx, ref)
		if err != nil {
			t.Fatalf("load(%q) failed: %v", ref, err)
		}
		if _, ok := src.(*ui.Bitmap); !ok {
			t.Fatalf("load(%q) returned %T, want *ui.Bitmap", ref, src)
		}
	}

	src, err := load(ctx, "sub/icon.svg")
	if err != nil {
		t.Fatalf("load(%q) failed: %v", "sub/icon.svg", err)
	}
	if _, ok := src.(*ui.SVG); !ok {
		t.Fatalf("load(%q) returned %T, want *ui.SVG", "sub/icon.svg", src)
	}

	if err := os.Symlink(filepath.Join("sub", "icon.svg"), filepath.Join(dir, "in-dir-link.svg")); err == nil {
		src, err := load(ctx, "in-dir-link.svg")
		if err != nil {
			t.Fatalf("load(%q) failed: %v", "in-dir-link.svg", err)
		}
		if _, ok := src.(*ui.SVG); !ok {
			t.Fatalf("load(%q) returned %T, want *ui.SVG", "in-dir-link.svg", src)
		}
	}
}

func TestFileImagesConfinesToDir(t *testing.T) {
	parent := t.TempDir()
	docs := filepath.Join(parent, "docs")
	if err := os.MkdirAll(filepath.Join(docs, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	pngData := testPNGBytes(t)
	secret := filepath.Join(parent, "secret.png")
	if err := os.WriteFile(secret, pngData, 0o644); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(docs, "inside.png")
	if err := os.WriteFile(inside, pngData, 0o644); err != nil {
		t.Fatal(err)
	}

	load := FileImages(docs)

	rejects := []string{
		"",
		"../secret.png",
		"sub/../../secret.png",
		"../docs/inside.png",
		secret,
		inside,
		filepath.ToSlash(secret),
		"file:" + secret,
		"FILE:" + secret,
		"file:" + inside,
		"file:../secret.png",
		"file:inside.png",
		"file://" + filepath.ToSlash(secret),
		"//server/share/secret.png",
		"https://example.com/image.png",
		"data:image/png;base64,iVBORw0KGgo=",
		"DATA:image/png;base64,iVBORw0KGgo=",
	}
	if runtime.GOOS == "windows" {
		rejects = append(rejects, `..\secret.png`, `sub\..\..\secret.png`, `\secret.png`, `C:secret.png`)
	}

	ctx := t.Context()
	for _, ref := range rejects {
		src, err := load(ctx, ref)
		if err == nil || src != nil {
			t.Errorf("load(%q) = (%v, %v), want error and nil image", ref, src, err)
		}
	}

	if src, err := FileImages("")(ctx, "inside.png"); err == nil || src != nil {
		t.Errorf("FileImages(\"\")(\"inside.png\") = (%v, %v), want error", src, err)
	}

	// Symlink pointing outside dir (relative and absolute) and directory symlink escaping dir.
	if err := os.Symlink(filepath.Join("..", "secret.png"), filepath.Join(docs, "rel-escape.png")); err == nil {
		if src, err := load(ctx, "rel-escape.png"); err == nil || src != nil {
			t.Errorf("load(%q) = (%v, %v), want error for escaping relative symlink", "rel-escape.png", src, err)
		}
	}
	if err := os.Symlink(secret, filepath.Join(docs, "abs-escape.png")); err == nil {
		if src, err := load(ctx, "abs-escape.png"); err == nil || src != nil {
			t.Errorf("load(%q) = (%v, %v), want error for escaping absolute symlink", "abs-escape.png", src, err)
		}
	}
	if err := os.Symlink("..", filepath.Join(docs, "dir-escape")); err == nil {
		if src, err := load(ctx, "dir-escape/secret.png"); err == nil || src != nil {
			t.Errorf("load(%q) = (%v, %v), want error for escaping directory symlink", "dir-escape/secret.png", src, err)
		}
	}
}
