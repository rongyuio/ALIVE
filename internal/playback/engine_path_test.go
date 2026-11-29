package playback

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// libraryPath 必须在开发态自己找到仓库里的 libmpv。
//
// 判据就是 `go run .` 那条路：测试二进制的 exe 也在临时目录里，旁边没有 DLL，
// 所以必须命中「往上找 third_party/mpv/bin」那一条。这条以前不存在，于是
// `go run` 点进直播间只会得到「找不到 libmpv-2.dll」——开发态从来没有 mpv。
//
// DLL 是 make deps 下的产物、不入库：没下过就跳过，不把它变成 CI 的前置。
func TestLibraryPathFindsRepoLib(t *testing.T) {
	t.Setenv("ALIVE_MPV_LIB", "")

	got, err := libraryPath()
	if err != nil {
		t.Skipf("仓库里没有 libmpv（先跑 make deps）：%v", err)
	}

	abs, err := filepath.Abs(got)
	if err != nil {
		t.Fatalf("拿到的路径解不开：%v", err)
	}
	if !strings.Contains(filepath.ToSlash(abs), "third_party/mpv/bin/") {
		t.Errorf("找到的是 %s：不是仓库里那一份", abs)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Errorf("返回了不存在的路径 %s：%v", abs, err)
	}
}

// 往上找有上限，不会一路走到盘符根。
//
// 判据只落在「不 panic、不无限循环、找不到就老实返回 false」：真正的路径由
// 上一条测。这里换到临时目录跑，那里一路上都没有 third_party/mpv/bin。
func TestRepoLibraryStopsAtRoot(t *testing.T) {
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("取不到工作目录：%v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("切到临时目录失败：%v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })

	if p, ok := repoLibrary("libmpv-2.dll"); ok {
		t.Errorf("临时目录里找到了 %s：搜索路径漏出了仓库", p)
	}
}
