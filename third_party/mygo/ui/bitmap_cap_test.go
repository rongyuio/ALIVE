package ui

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"runtime"
	"testing"
)

// shortPNGDims is a PNG of ~75 bytes whose header claims w×h RGBA pixels.
func shortPNGDims(w, h uint32, interlace byte) []byte {
	var idat bytes.Buffer
	zw := zlib.NewWriter(&idat)
	zw.Write([]byte{0, 0, 0, 0, 255})
	zw.Close()

	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9], ihdr[12] = 8, 6, interlace

	var b bytes.Buffer
	b.Write(pngSignature)
	writeChunk(&b, "IHDR", ihdr)
	writeChunk(&b, "IDAT", idat.Bytes())
	writeChunk(&b, "IEND", nil)
	return b.Bytes()
}

// shortPNG is a PNG of 75 bytes whose header claims 16384×16384 RGBA
// pixels: image/png would allocate a gigabyte for them before finding
// its pixel data short.
func shortPNG(interlace byte) []byte {
	return shortPNGDims(16384, 16384, interlace)
}

// A PNG whose header claims more pixels than its bytes could inflate to
// fails as image/png fails it, without allocating the picture: neither a
// thumbnail, whose streaming path leaves interlaced PNGs and short ones
// to the full decode, nor a full decode.
func TestDecodePNGShortOfItsHeader(t *testing.T) {
	decoders := map[string]func([]byte) error{
		"DecodeBitmap":       func(d []byte) error { _, err := DecodeBitmap(d); return err },
		"DecodeBitmapScaled": func(d []byte) error { _, err := DecodeBitmapScaled(d, 200); return err },
		"DecodeImage":        func(d []byte) error { _, err := DecodeImage(d); return err },
	}
	for name, decode := range decoders {
		for _, interlace := range []byte{0, 1} {
			data := shortPNG(interlace)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			err := decode(data)
			runtime.ReadMemStats(&after)
			if want := png.FormatError("not enough pixel data"); err != want {
				t.Errorf("%s(interlace %d) err = %v, want %v", name, interlace, err, want)
			}
			if n := after.TotalAlloc - before.TotalAlloc; n > 1<<20 {
				t.Errorf("%s(interlace %d) allocated %d bytes, want under 1 MiB", name, interlace, n)
			}
		}
	}
}

// PNGs that compress as well as deflate can still decode.
func TestDecodeCompressiblePNG(t *testing.T) {
	gray := image.NewGray(image.Rect(0, 0, 3000, 2000))
	pal := image.NewPaletted(image.Rect(0, 0, 4000, 3000), color.Palette{color.Black, color.White})
	rgba := image.NewNRGBA64(image.Rect(0, 0, 1500, 1000))
	for _, img := range []image.Image{gray, pal, rgba} {
		var b bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		if pngTooShort(b.Bytes()) {
			t.Errorf("%T of %v in %d bytes: pngTooShort", img, img.Bounds().Size(), b.Len())
		}
		bm, err := DecodeBitmap(b.Bytes())
		if err != nil {
			t.Fatalf("DecodeBitmap(%T): %v", img, err)
		}
		if w, h := ImageSize(bm); int(w) != img.Bounds().Dx() || int(h) != img.Bounds().Dy() {
			t.Errorf("DecodeBitmap(%T) is %v×%v, want %v", img, w, h, img.Bounds().Size())
		}
	}
}

func patchedJPEG(t *testing.T, w, h uint16) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	for i := 2; i+9 <= len(data); i++ {
		if data[i] == 0xff && data[i+1] == 0xc0 {
			binary.BigEndian.PutUint16(data[i+5:], h)
			binary.BigEndian.PutUint16(data[i+7:], w)
			return data
		}
	}
	t.Fatal("SOF0 marker not found")
	return nil
}

func patchedGIF(t *testing.T, screenW, screenH, frameW, frameH uint16) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := gif.Encode(&buf, image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black, color.White}), nil); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	binary.LittleEndian.PutUint16(data[6:], screenW)
	binary.LittleEndian.PutUint16(data[8:], screenH)
	if frameW > 0 || frameH > 0 {
		// Skip header (13) + global color table to find image descriptor 0x2c.
		i := 13
		if data[10]&0x80 != 0 {
			i += 3 << (data[10]&7 + 1)
		}
		if i+10 > len(data) || data[i] != 0x2c {
			t.Fatalf("GIF image descriptor not found at %d", i)
		}
		binary.LittleEndian.PutUint16(data[i+5:], frameW)
		binary.LittleEndian.PutUint16(data[i+7:], frameH)
	}
	return data
}

// Oversized or truncated JPEG/GIF/PNG headers fail before image.Decode
// allocates a huge pixel buffer.
func TestDecodeBitmapRejectsHugeOrShortHeaders(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{
		{"jpeg-8000x8000-short", patchedJPEG(t, 8000, 8000)},
		{"jpeg-16384x16384", patchedJPEG(t, 16384, 16384)},
		{"gif-8000x8000-short", patchedGIF(t, 8000, 8000, 8000, 8000)},
		{"gif-16384x16384", patchedGIF(t, 16384, 16384, 16384, 16384)},
		{"png-10000000x100-short", shortPNGDims(10_000_000, 100, 0)},
	}
	decoders := map[string]func([]byte) error{
		"DecodeBitmap":       func(d []byte) error { _, err := DecodeBitmap(d); return err },
		"DecodeBitmapScaled": func(d []byte) error { _, err := DecodeBitmapScaled(d, 64); return err },
		"DecodeImage":        func(d []byte) error { _, err := DecodeImage(d); return err },
	}
	for _, tc := range cases {
		for name, decode := range decoders {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				err := decode(tc.data)
				runtime.ReadMemStats(&after)
				if err == nil {
					t.Fatalf("%s(%s): expected error, got nil", name, tc.name)
				}
				if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 1<<20 {
					t.Errorf("%s(%s) allocated %d KB, want under 1024 KB (err: %v)", name, tc.name, alloc>>10, err)
				}
			})
		}
	}
}

// Valid compressible JPEGs and GIFs, including a GIF with a large logical
// screen and a small first frame, still decode.
func TestDecodeValidJPEGAndGIF(t *testing.T) {
	// Solid-color 2000×2000 JPEG at Quality=1 (high compression).
	var jbuf bytes.Buffer
	if err := jpeg.Encode(&jbuf, image.NewGray(image.Rect(0, 0, 2000, 2000)), &jpeg.Options{Quality: 1}); err != nil {
		t.Fatal(err)
	}
	if bm, err := DecodeBitmap(jbuf.Bytes()); err != nil || bm.w != 2000 || bm.h != 2000 {
		t.Fatalf("DecodeBitmap(2000x2000 gray JPEG): %v", err)
	}
	if bm, err := DecodeBitmapScaled(jbuf.Bytes(), 64); err != nil || bm.w != 64 || bm.h != 64 {
		t.Fatalf("DecodeBitmapScaled(2000x2000 gray JPEG): %v", err)
	}

	// Solid-color 2000×2000 GIF (high LZW compression).
	var gbuf bytes.Buffer
	if err := gif.Encode(&gbuf, image.NewPaletted(image.Rect(0, 0, 2000, 2000), color.Palette{color.Black, color.White}), nil); err != nil {
		t.Fatal(err)
	}
	if bm, err := DecodeBitmap(gbuf.Bytes()); err != nil || bm.w != 2000 || bm.h != 2000 {
		t.Fatalf("DecodeBitmap(2000x2000 GIF): %v", err)
	}

	// Small 1×1 frame inside a 4000×4000 logical screen.
	smallFrameGIF := patchedGIF(t, 4000, 4000, 0, 0)
	if bm, err := DecodeBitmap(smallFrameGIF); err != nil || bm.w != 1 || bm.h != 1 {
		t.Fatalf("DecodeBitmap(4000x4000 screen, 1x1 frame GIF): %v", err)
	}
}
