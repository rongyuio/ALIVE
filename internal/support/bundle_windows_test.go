//go:build windows

package support

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestBundleRemovesPartialArchiveOnError 盯着失败那一侧：中途出错时不能留下
// 半个包。那种文件没有中央目录、解不开，却在日志目录里叫 bundle-*.zip，面板
// 下次刷新就会把它列成一份导出成功的产物。
//
// 独占句柄造出「认得出、读不了」的日志文件——真实场景里它被别的东西按住
// （杀软正在扫、写它的进程还没放手），打包走到一半才撞上。
func TestBundleRemovesPartialArchiveOnError(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "alive-20261210-210947-2.log")
	if err := os.WriteFile(logPath, []byte("boot\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(logPath)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.CloseHandle(h) }()

	out := filepath.Join(dir, "bundle-out.zip")
	if _, err := Bundle(Options{Out: out, LogDir: dir}); err == nil {
		t.Fatal("日志读不了，打包却成功了")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("失败的打包留下了 %s（stat 返回 %v）", out, err)
	}
}
