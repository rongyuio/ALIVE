package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func sha256Bytes(b []byte) string {
	s := sha256.Sum256(b)
	return strings.ToUpper(hex.EncodeToString(s[:]))
}

// fetch-mpv 对已就位的 DLL 必须短路：不下载、不解压。
// 判据：给一个哈希正确的目标 DLL，命令立刻成功且输出 already present。
func TestFetchMPVAlreadyPresentShortCircuits(t *testing.T) {
	bin := buildkitTestBin(t)
	root := t.TempDir()
	dll := filepath.Join(root, "libmpv-2.dll")
	body := []byte("dll-bytes")
	if err := os.WriteFile(dll, body, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := runBuildkit(t, bin, "fetch-mpv",
		"-url", "https://example.invalid/archive.7z",
		"-archive-sha", strings.Repeat("0", 64),
		"-dll-sha", sha256Bytes(body),
		"-dll", dll,
		"-cache", filepath.Join(root, "cache"))
	if err != nil {
		t.Fatalf("already-present 应当成功：%v\n%s", err, got)
	}
	if !strings.Contains(got, "already present") {
		t.Fatalf("没有短路提示：%s", got)
	}
	if _, err := os.Stat(filepath.Join(root, "cache")); !os.IsNotExist(err) {
		t.Fatalf("短路时不应创建缓存目录：%v", err)
	}
}

// 缓存里的包哈希不符时必须重下，不能直接用。
// 判据：本地 HTTP 服务访问计数 + "重新下载"那一行；不碰真实网络。
func TestFetchMPVRedownloadsBadCachedArchive(t *testing.T) {
	bin := buildkitTestBin(t)
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(cache, "archive.7z")
	if err := os.WriteFile(archive, []byte("bad-archive"), 0o644); err != nil {
		t.Fatal(err)
	}

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("downloaded-bytes"))
	}))
	defer srv.Close()

	got, err := runBuildkit(t, bin, "fetch-mpv",
		"-url", srv.URL+"/archive.7z",
		"-archive-sha", strings.Repeat("0", 64),
		"-dll-sha", strings.Repeat("0", 64),
		"-dll", filepath.Join(root, "libmpv-2.dll"),
		"-cache", cache)
	if err == nil {
		t.Fatalf("内容哈希不符最终应当失败：%s", got)
	}
	if !strings.Contains(got, "哈希不符，重新下载") {
		t.Fatalf("没报出缓存包哈希不符：%s", got)
	}
	if hits.Load() != 1 {
		t.Fatalf("应当重新下载一次，实际访问 %d 次", hits.Load())
	}
	// 下载到的坏包不能留在缓存里冒充好包：.part 被清理，缓存仍是原来那份。
	if _, err := os.Stat(archive + ".part"); !os.IsNotExist(err) {
		t.Fatalf(".part 没清理：%v", err)
	}
}

// 旧 PowerShell 脚本必须删除，且 Makefile 不能再引用它。
func TestOldPowerShellFetchScriptIsGone(t *testing.T) {
	if _, err := os.Stat("../../tools/deps/fetch-mpv.ps1"); !os.IsNotExist(err) {
		t.Errorf("tools/deps/fetch-mpv.ps1 还在，或 stat 出错：%v", err)
	}
	body, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "fetch-mpv.ps1") {
		t.Error("Makefile 还在引用 fetch-mpv.ps1")
	}
}
