package images

import (
	"bytes"
	"encoding/base64"
	"image"
	"testing"
)

// 抖音的封面和头像都是 WebP。netimage 走 image.Decode，格式由 blank import
// 注册；漏了 webp 时只有抖音的图全挂，其它平台是 JPEG 看不出来。
func TestWebPDecoderRegistered(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=")
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("WebP 没有被注册到 image 解码器: %v", err)
	}
	if format != "webp" || cfg.Width != 1 || cfg.Height != 1 {
		t.Fatalf("format=%q size=%dx%d，应为 webp 1x1", format, cfg.Width, cfg.Height)
	}
}
