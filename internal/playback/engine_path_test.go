package playback

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

// libraryPath 只认一个地方：应用资源。
//
// 判据用 MyGo 自己的口子（paths.go 的 App.SetPath）把 PathResources 指到临时
// 目录：不设环境变量，也不靠工作目录往上找。三种运行形态（打包 / mygo dev /
// go run）之所以能对齐，靠的就是这一个函数把「资源在哪」交给框架算。
func TestLibraryPathUsesResources(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathResources, dir)

	// 缺库时必须报出来，而且要说清怎么办：裸克隆下第一条 `make dev` 就会撞上。
	_, err := libraryPath()
	if err == nil {
		t.Fatal("资源里没有 DLL 却成功了")
	}
	if !strings.Contains(err.Error(), "make deps") {
		t.Errorf("错误没说怎么补库：%v", err)
	}

	want := filepath.Join(dir, libmpvName)
	if err := os.WriteFile(want, []byte("not a real dll"), 0o644); err != nil {
		t.Fatalf("建临时文件失败：%v", err)
	}
	got, err := libraryPath()
	if err != nil {
		t.Fatalf("libraryPath 失败：%v", err)
	}
	if got != want {
		t.Errorf("拿到的是 %s，期望 %s", got, want)
	}
}
