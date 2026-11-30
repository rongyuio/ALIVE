package main

import (
	"strings"
	"testing"
)

// 每条判据都要有反例：一个在违规输入上真的会红的测试。
// 一条从不匹配的判据会静默绿，比没有判据更糟。

func TestColorLiteralRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/x.go", `package ui

import "strings"

type opts struct{ BackgroundColor string }

func f(d struct{ Color string }) opts {
	_ = strings.EqualFold(d.Color, "#ffffff")
	return opts{BackgroundColor: "#000000"}
}
`)
	got, err := checkColorLiteral(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 finding（只有键值里那处算，和 \"#ffffff\" 的比较不算）, got %d: %v", len(got), got)
	}
	if got[0].File != "internal/ui/x.go" || got[0].Rule != "color-literal" {
		t.Errorf("finding 不对：%v", got[0])
	}
}

func TestColorLiteralColorCall(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/y.go", `package ui

func g(c Color) Color { return c.TextColor("#ff0000") }
`)
	got, err := checkColorLiteral(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1（TextColor 的第一个参数是颜色位置）, got %d: %v", len(got), got)
	}
}

func TestColorLiteralSkipsDataFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/danmu_badge.go", `package ui

var palette = map[int]string{1: "#5c7dbc", 2: "#537dcf"}
`)
	got, err := checkColorLiteral(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("平台色号表是数据不是令牌，不该报：%v", got)
	}
}

func TestPlatformBranchRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/x/branch.go", `package x

import "runtime"

func f() string {
	switch runtime.GOOS {
	case "linux":
		return "a"
	}
	if runtime.GOOS == "darwin" {
		return "b"
	}
	return runtime.GOOS + "/" + runtime.GOARCH
}
`)
	got, err := checkPlatformBranch(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2（case 一个、比较一个；把 GOOS 当值打日志不算）, got %d: %v", len(got), got)
	}
}

func TestPlatformBranchBuildTag(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/x/tag.go", `//go:build darwin || linux

package x
`)
	got, err := checkPlatformBranch(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1（构建约束点名了别的平台）, got %d: %v", len(got), got)
	}
}

func TestAppDirRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/live/paths.go", `package live

import "os"

func f() string { return os.Getenv("APPDATA") }

func g() (string, error) { return os.UserConfigDir() }
`)
	got, err := checkAppDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2（Getenv(APPDATA) 与 UserConfigDir）, got %d: %v", len(got), got)
	}
}

func TestAppDirAllowsAppdirPackage(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/appdir/appdir.go", `package appdir

import "os"

func User() (string, error) { return os.UserConfigDir() }
`)
	got, err := checkAppDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("internal/appdir 就是唯一算这个路径的地方，不该报：%v", got)
	}
}

func TestTestSleepRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/a_test.go", `package ui

import (
	"testing"
	"time"
)

func TestA(t *testing.T) { time.Sleep(time.Millisecond) }
`)
	writeFile(t, root, "internal/ui/b.go", `package ui

import "time"

func Wait() { time.Sleep(time.Millisecond) }
`)
	got, err := checkTestSleep(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1（只有测试文件里的 sleep 算违规，生产代码里的不算这条判据）, got %d: %v", len(got), got)
	}
	if got[0].File != "internal/ui/a_test.go" {
		t.Errorf("finding 指错了文件：%v", got[0])
	}
}

// 反例里的假密钥用拼的，不在源码里出现一个真的密钥形态——否则这道判据
// 会先把自己的测试文件报出来。
func TestSecretsRed(t *testing.T) {
	root := t.TempDir()
	fake := "ghp" + "_" + strings.Repeat("a", 24)
	writeFile(t, root, "internal/live/key.go", "package live\n\nvar token = \""+fake+"\"\n")
	got, err := checkSecrets(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1, got %d: %v", len(got), got)
	}
	if got[0].Rule != "no-secret" || got[0].File != "internal/live/key.go" {
		t.Errorf("finding 不对：%v", got[0])
	}
}

func TestSecretsIgnoresProseMention(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "docs/conventions/boundaries.md", "密钥形态（`sk-`、`ghp_`、私钥块）由 make rules-check 扫。\n")
	got, err := checkSecrets(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("文档里提一句 sk- 不该算密钥：%v", got)
	}
}

// 反例：仓库自有代码里出现 PowerShell 脚本，判据必须真的红。
func TestNoPowerShellRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "tools/deps/fetch.ps1", "Write-Output 'hi'\n")
	got, err := checkNoPowerShell(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 finding, got %d: %v", len(got), got)
	}
	if got[0].Rule != "no-powershell" || got[0].File != "tools/deps/fetch.ps1" {
		t.Errorf("finding 不对：%v", got[0])
	}
}

// Makefile 的 recipe 里出现 PowerShell 语法也算违规：SHELL 已经是 sh。
func TestNoPowerShellInMakefile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Makefile", "dev:\n\t@$env:ALIVE_MOCK = 'danmu'; go run .\n")
	got, err := checkNoPowerShell(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 finding, got %d: %v", len(got), got)
	}
	if got[0].File != "Makefile" || got[0].Line != 2 {
		t.Errorf("finding 应当指向第 2 行：%v", got[0])
	}
}

// 注释里讲历史不算违规：教材有价值，只有真的会执行的代码才算。
func TestNoPowerShellIgnoresComments(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Makefile", "# 以前用 $env:APPDATA 和 pwsh.exe，删了\ndev:\n\t@go run .\n")
	got, err := checkNoPowerShell(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("注释里提 PowerShell 不该算违规：%v", got)
	}
}

// third_party 与忽略目录不归这条判据管。
func TestNoPowerShellSkipsVendored(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "third_party/x/install.ps1", "Write-Host x\n")
	writeFile(t, root, "build/install.ps1", "Write-Host x\n")
	got, err := checkNoPowerShell(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("third_party 与 build 不该被扫：%v", got)
	}
}

// 反例：版本号涨了、CHANGELOG 没跟上，判据必须真的红。
// 这是最容易忘的一步——改 mygo.json 是一行，写说明是一段。
func TestChangelogVersionRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "mygo.json", `{"name": "ALIVE", "version": "0.2.5"}`)
	writeFile(t, root, "CHANGELOG.md", "# 更新记录\n\n## 0.2.4\n\n上一版的说明。\n")
	got, err := checkChangelogVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 finding（0.2.5 没有说明）, got %d: %v", len(got), got)
	}
	if got[0].Rule != "changelog-version" || got[0].File != "CHANGELOG.md" {
		t.Errorf("finding 不对：%v", got[0])
	}
}

// 文件整个不在也算红：没有它就没有发版说明，客户端更新窗口会是空的。
func TestChangelogMissingRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "mygo.json", `{"version": "0.2.4"}`)
	got, err := checkChangelogVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Rule != "changelog-version" {
		t.Fatalf("want 1 finding（文件不存在）, got %d: %v", len(got), got)
	}
}

// 标题在、内容是空的也是红：空说明和没说明对用户是同一件事。
func TestChangelogEmptySectionRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "mygo.json", `{"version": "0.2.4"}`)
	writeFile(t, root, "CHANGELOG.md", "## 0.2.4\n\n## 0.2.3\n\n旧的。\n")
	got, err := checkChangelogVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 finding（空的一节）, got %d: %v", len(got), got)
	}
	if got[0].Line != 1 {
		t.Errorf("报错要指向那个空标题，line = %d", got[0].Line)
	}
}

// 正例：Keep a Changelog 的写法也要认，否则引一份标准格式就红。
func TestChangelogVersionGreen(t *testing.T) {
	for _, body := range []string{
		"## 0.2.4\n\n说明。\n",
		"## [0.2.4]\n\n说明。\n",
		"## [0.2.4] - 2026-11-30\n\n说明。\n",
		"## v0.2.4\n\n说明。\n",
	} {
		root := t.TempDir()
		writeFile(t, root, "mygo.json", `{"version": "0.2.4"}`)
		writeFile(t, root, "CHANGELOG.md", "# 更新记录\n\n"+body+"\n## 0.2.3\n\n旧的。\n")
		got, err := checkChangelogVersion(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Errorf("%q 是合法的一节，不该报：%v", body, got)
		}
	}
}

// 没有 mygo.json 就没有这条判据的对象（别的仓库、别的工具链），不该报。
func TestChangelogNoManifestGreen(t *testing.T) {
	root := t.TempDir()
	got, err := checkChangelogVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("没有 mygo.json 时不该报：%v", got)
	}
}
