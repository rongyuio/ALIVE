package main

import (
	"strings"
	"testing"
)

// 反例：internal/ui 直接 import 平台 SDK 与 HTTP 客户端——协议实现长进了
// 界面层，判据必须真的红，而且要指向 import 那一行。
func TestUINoProtocolRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/client.go", `package ui

import (
	_ "net/http"

	_ "github.com/rongyuio/bilibili/pkg"
)
`)
	got, err := checkUINoProtocol(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 findings（net/http 与平台 SDK）, got %d: %v", len(got), got)
	}
	for _, f := range got {
		if f.Rule != "ui-no-protocol" || f.File != "internal/ui/client.go" {
			t.Errorf("finding 不对：%v", f)
		}
		if f.Line != 4 && f.Line != 6 {
			t.Errorf("要指向 import 行，got line %d", f.Line)
		}
	}
}

// 正例：消费 internal/live 的类型是允许的；测试文件里造数据用 SDK 不归这条管。
func TestUINoProtocolGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/ui.go", `package ui

import _ "alive/internal/live"
`)
	writeFile(t, root, "internal/ui/ui_test.go", `package ui

import _ "net/http"
`)
	got, err := checkUINoProtocol(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("不该报：%v", got)
	}
}

// 反例：.gitignore 少了构建产物与构建输入，`git add -A` 会把它们吃进库。
func TestIgnoredArtifactsRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".gitignore", "/build/\n")
	got, err := checkIgnoredBuildDirs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(ignoreMust)-1 {
		t.Fatalf("want %d findings, got %d: %v", len(ignoreMust)-1, len(got), got)
	}
	joined := ""
	for _, f := range got {
		joined += f.Msg
	}
	for _, want := range []string{"/resources/libmpv-2.dll", "/.mygo/", "/.tmp/", "*.syso", "mygo-update.key"} {
		if !strings.Contains(joined, want) {
			t.Errorf("少报 `%s`：%v", want, got)
		}
	}
}

// 正例：每一条都在，判据静默。
func TestIgnoredArtifactsGreen(t *testing.T) {
	root := t.TempDir()
	body := ""
	for _, line := range ignoreMust {
		body += line + "\n"
	}
	writeFile(t, root, ".gitignore", body)
	got, err := checkIgnoredBuildDirs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("不该报：%v", got)
	}
}

// 反例：这一版没有安装段、也没点名安装器。
func TestChangelogInstallMissingSectionRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "CHANGELOG.md", "## 0.2.4\n\n说明。\n")
	got, err := checkChangelogInstall(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 findings（缺安装段、缺点名安装器）, got %d: %v", len(got), got)
	}
}

// 反例：安装段在，但写的是别的版本的文件名——用户会下错安装包。
func TestChangelogInstallWrongFilenameRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "CHANGELOG.md", "## 0.2.4\n\n### 安装\n\n下载 `alive-setup-0.2.3-amd64.exe`。\n")
	got, err := checkChangelogInstall(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0].Msg, "alive-setup-0.2.4-amd64.exe") {
		t.Fatalf("要报这一版的文件名，got %v", got)
	}
}

// 正例：安装段与文件名都对；非版本号的 `##` 小标题不归这条管。
func TestChangelogInstallGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "CHANGELOG.md", "# 更新记录\n\n## 0.2.4\n\n### 安装\n\n下载 `alive-setup-0.2.4-amd64.exe`。\n\n## 更新说明\n\n这不是版本号标题。\n")
	got, err := checkChangelogInstall(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("不该报：%v", got)
	}
}
