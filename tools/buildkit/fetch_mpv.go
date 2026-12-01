package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// fetchMPVCmd 把 libmpv 的运行库取到应用资源里。
//
// 来源是 shinchiro/mpv-winbuild-cmake 的 mpv-dev 包（.7z）：mpv 官方不发
// Windows 二进制，第三方构建也只发整个包，没有单独一个 libmpv-2.dll 可以
// 直接引用（mygo-plugin.json 只能吃单个文件），所以取包、验包、抽单文件
// 这三步只能我们自己走。
//
// 地址与两道哈希是这里的常量，不是 Makefile 的：CI 没有 make，两边要能调
// 同一条命令（`go run ./tools/buildkit fetch-mpv`），常量分两处就会分叉。
// 改任何一个都要同时改 third_party/mpv/README.md。
//
// 产物固定落在 resources/libmpv-2.dll（gitignore）：它是应用运行时读的文件，
// 走 MyGo 的 resources —— 打包时拷到 exe 旁边，`mygo dev` 拷进开发包，
// `go run` / `go test` 下 PathResources 就是仓库的 resources/。

const (
	mpvURL        = "https://github.com/shinchiro/mpv-winbuild-cmake/releases/download/20261111/mpv-dev-x86_64-20261111-git-bcde6b93cc.7z"
	mpvArchiveSHA = "273c079b11ea5575822f972756f4c9a71149a5c10130353abeb8586738938452"
	mpvDLLSHA     = "88504ee5560942a955405e99dfb5971368e4cf851321f36565bf2a667271db1b"
	mpvDLLPath    = "resources/libmpv-2.dll"
	mpvCachePath  = ".tmp/mpv"
)

// 已就位就短路，不动网络；否则下包、验包哈希、只抽 libmpv-2.dll、验它。
// 下载走 System32 的 curl.exe，解包走 System32 的 tar.exe：两者在
// Windows 10 1803 之后是系统自带的。
func fetchMPVCmd(args []string) error {
	fs := flag.NewFlagSet("fetch-mpv", flag.ContinueOnError)
	rawURL := fs.String("url", mpvURL, "archive URL")
	archiveSHA := fs.String("archive-sha", mpvArchiveSHA, "sha256 of the archive")
	dllSHA := fs.String("dll-sha", mpvDLLSHA, "sha256 of libmpv-2.dll")
	dll := fs.String("dll", mpvDLLPath, "destination DLL path")
	cache := fs.String("cache", mpvCachePath, "archive cache directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *rawURL == "" || *archiveSHA == "" || *dllSHA == "" || *dll == "" || *cache == "" {
		return fmt.Errorf("fetch-mpv: -url, -archive-sha, -dll-sha, -dll and -cache 都不能为空")
	}
	wantArchive := strings.ToUpper(*archiveSHA)
	wantDLL := strings.ToUpper(*dllSHA)

	if have, err := sha256File(*dll); err == nil && strings.EqualFold(have, wantDLL) {
		fmt.Printf("libmpv ok (already present): %s  %s\n", *dll, sizeLabel(*dll))
		return nil
	} else if err == nil {
		fmt.Printf("libmpv 哈希不符，重新取：got %s\n", have)
	}

	parsed, err := url.Parse(*rawURL)
	if err != nil {
		return err
	}
	leaf := filepath.Base(parsed.Path)
	if leaf == "." || leaf == "/" || leaf == "" {
		leaf = "libmpv-dev.7z"
	}
	if err := os.MkdirAll(*cache, 0o755); err != nil {
		return err
	}
	archive := filepath.Join(*cache, leaf)

	need := true
	if have, err := sha256File(archive); err == nil && strings.EqualFold(have, wantArchive) {
		need = false
		fmt.Printf("archive ok (cached): %s  %s\n", archive, sizeLabel(archive))
	} else if err == nil {
		fmt.Printf("archive 哈希不符，重新下载：%s\n", archive)
	}
	if need {
		if err := downloadArchive(*rawURL, archive, wantArchive); err != nil {
			return err
		}
	}

	return extractDLL(archive, *dll, wantDLL)
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return strings.ToUpper(hex.EncodeToString(h.Sum(nil))), nil
}

func sizeLabel(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return "?"
	}
	return fmt.Sprintf("%.1f MB", float64(st.Size())/(1024*1024))
}

func downloadArchive(rawURL, archive, wantSHA string) error {
	curl := filepath.Join(os.Getenv("SystemRoot"), "System32", "curl.exe")
	if _, err := os.Stat(curl); err != nil {
		return fmt.Errorf("curl.exe 不存在：%s", curl)
	}
	partial := archive + ".part"
	_ = os.Remove(partial)
	fmt.Printf("downloading %s\n", rawURL)
	cmd := exec.Command(curl, "--fail", "--location", "--silent", "--show-error", "--retry", "3", "--output", partial, rawURL)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		_ = os.Remove(partial)
		return fmt.Errorf("libmpv download failed: %v", err)
	}
	have, err := sha256File(partial)
	if err != nil {
		_ = os.Remove(partial)
		return err
	}
	if !strings.EqualFold(have, wantSHA) {
		_ = os.Remove(partial)
		return fmt.Errorf("archive sha256 mismatch: got '%s'", strings.ToLower(have))
	}
	if err := os.Rename(partial, archive); err != nil {
		return err
	}
	fmt.Printf("archive ok: %s  %s\n", archive, sizeLabel(archive))
	return nil
}

func extractDLL(archive, dll, wantSHA string) error {
	tar := filepath.Join(os.Getenv("SystemRoot"), "System32", "tar.exe")
	if _, err := os.Stat(tar); err != nil {
		return fmt.Errorf("tar.exe 不存在：%s", tar)
	}
	// 解包目录放在包旁边：仓库一般在 D:，系统 TEMP 在 C:，跨卷 rename 会
	// 直接失败（「The system cannot move the file to a different disk drive」）。
	// 放在缓存目录里不把半成品丢进源码树，同一卷上也才能原子换上去。
	stage, err := os.MkdirTemp(filepath.Dir(archive), ".extract-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()

	cmd := exec.Command(tar, "-xf", archive, "-C", stage, "libmpv-2.dll")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("libmpv extract failed: %v", err)
	}
	extracted := filepath.Join(stage, "libmpv-2.dll")
	have, err := sha256File(extracted)
	if err != nil {
		return fmt.Errorf("libmpv extract failed: 包里没有 libmpv-2.dll")
	}
	if !strings.EqualFold(have, wantSHA) {
		return fmt.Errorf("libmpv sha256 mismatch: got '%s'", strings.ToLower(have))
	}
	if err := os.MkdirAll(filepath.Dir(dll), 0o755); err != nil {
		return err
	}
	if err := os.Rename(extracted, dll); err != nil {
		return err
	}
	fmt.Printf("libmpv ok: %s  %s\n", dll, sizeLabel(dll))
	return nil
}
