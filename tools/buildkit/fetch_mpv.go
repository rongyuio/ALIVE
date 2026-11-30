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

// fetchMPVCmd mirrors the old PowerShell fetch script: verify an already
// present DLL, reuse a cached archive only when its sha256 matches, download
// through System32 curl.exe, extract only libmpv-2.dll through System32
// tar.exe, verify it, then promote it. Constants remain in the Makefile.
func fetchMPVCmd(args []string) error {
	fs := flag.NewFlagSet("fetch-mpv", flag.ContinueOnError)
	rawURL := fs.String("url", "", "archive URL")
	archiveSHA := fs.String("archive-sha", "", "sha256 of the archive")
	dllSHA := fs.String("dll-sha", "", "sha256 of libmpv-2.dll")
	dll := fs.String("dll", "", "destination DLL path")
	cache := fs.String("cache", "", "archive cache directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *rawURL == "" || *archiveSHA == "" || *dllSHA == "" || *dll == "" || *cache == "" {
		return fmt.Errorf("fetch-mpv: -url, -archive-sha, -dll-sha, -dll and -cache are all required")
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
	stage, err := os.MkdirTemp("", "alive-mpv-")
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
