package ui

import (
	"os"
	"testing"

	"alive/internal/images"
)

// TestMain 把图片取图关掉：界面测试只验「画什么」，不该联网、也不该读写
// 真实缓存目录。需要真图的用例用 images.SetLoaderForTest 注入。
func TestMain(m *testing.M) {
	images.DisableNetworkForTest()
	os.Exit(m.Run())
}
