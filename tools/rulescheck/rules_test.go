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

// 反例：playbackEngineOf 之外又写死一处引擎类型断言，判据必须真的红。
func TestEngineAssertSingleRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/media.go", `package ui

func playbackEngineOf(p Player) *playback.Engine {
	e, _ := p.Engine().(*playback.Engine)
	return e
}

func trackContinuity(p Player) {
	e, _ := p.Engine().(*playback.Engine)
	_ = e
}
`)
	got, err := checkEngineAssertSingle(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1（playbackEngineOf 里那处是唯一合法的），got %d: %v", len(got), got)
	}
	if got[0].Rule != "engine-assert-single" || got[0].Line != 8 {
		t.Errorf("finding 不对（应指向第 8 行那个函数）：%v", got[0])
	}
}

// 正例：只有 playbackEngineOf 里那一处，不报。测试文件也算例外面（它可能为了
// 断言去取引擎），这条只管生产代码。
func TestEngineAssertSingleGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/media.go", `package ui

func playbackEngineOf(p Player) *playback.Engine {
	e, _ := p.Engine().(*playback.Engine)
	return e
}
`)
	writeFile(t, root, "internal/ui/media_test.go", `package ui

func wantEngine(p Player) {
	e, _ := p.Engine().(*playback.Engine)
	_ = e
}
`)
	got, err := checkEngineAssertSingle(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("合法的那一处和测试文件都不该报：%v", got)
	}
}

// 反例：给元素挂了 Match 身份，判据必须真的红。
func TestNoMatchIdentityRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/player.go", `package ui

func stage(c *Context) {
	ui.Box(c).Options(ui.Options{Match: ui.ElementTransition("stage")})
}
`)
	got, err := checkNoMatchIdentity(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Rule != "no-match-identity" {
		t.Fatalf("want 1 no-match-identity，got %d: %v", len(got), got)
	}
}

// 正例：Matchable 之类的相邻字段不算挂身份。
func TestNoMatchIdentityGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/player.go", `package ui

func stage(c *Context) {
	ui.Box(c).Options(ui.Options{Matchable: true})
}
`)
	got, err := checkNoMatchIdentity(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("Matchable 不是 Match，不该报：%v", got)
	}
}

// 反例：那台「等第二拍」的机器回来了，判据必须真的红。
func TestNoExitArmRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/surface_motion.go", `package ui

func tickExitArm() {}

var exitArmAt int
`)
	got, err := checkNoExitArm(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2（函数名与变量名各一处），got %d: %v", len(got), got)
	}
	if got[0].Rule != "no-exit-arm" {
		t.Errorf("rule 不对：%v", got[0])
	}
}

// 正例：名字相近但不属于那台机器的不报。
func TestNoExitArmGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/surface_motion.go", `package ui

func leavePlayer() {}
func tickLeavePlayer() {}
`)
	got, err := checkNoExitArm(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("leavePlayer / tickLeavePlayer 不是那台机器，不该报：%v", got)
	}
}

// 反例：在页签的构建里直接切分区，滑块和内容会错开一帧，判据必须真的红。
func TestFollowsTabDeferredRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/follows_page.go", `package ui

func (a *App) followsSectionTab(c *Context, id string) {
	section := followsSectionOf(id)
	a.selectFollowsSection(section)
}
`)
	got, err := checkFollowsTabDeferred(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Rule != "follows-tab-deferred" {
		t.Fatalf("want 1 follows-tab-deferred，got %d: %v", len(got), got)
	}
}

// 正例：经 OnClick 推迟，或者直接写这个字段以外的东西，都不报。
func TestFollowsTabDeferredGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/follows_page.go", `package ui

func (a *App) followsSectionTab(c *Context, id string) {
	section := followsSectionOf(id)
	tab := ui.Box(c)
	tab.OnClick(func() { a.selectFollowsSection(section) })
}
`)
	got, err := checkFollowsTabDeferred(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("OnClick 里推迟是合法的，不该报：%v", got)
	}
}

// 反例：别的文件里这么写不归这条判据管（只管分区页签那一个函数）。
func TestFollowsTabDeferredOtherFileGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/elsewhere.go", `package ui

func (a *App) other() { a.selectFollowsSection(1) }
`)
	got, err := checkFollowsTabDeferred(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("只该看 follows_page.go 的 followsSectionTab：%v", got)
	}
}

// 反例：leavePlayer 从别的路径被调了（每多一处就多一次没人数的平台往返）。
func TestLeavePlayerEdgeRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/surface_motion.go", `package ui

func (a *App) tickLeavePlayer(onPlayer bool) {
	if !onPlayer && a.wasOnPlayer {
		a.leavePlayer()
	}
}

func (a *App) home(c *Context) {
	a.leavePlayer()
}
`)
	got, err := checkLeavePlayerEdge(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2（home 里那处 + 「不止一处调用点」各一条）, got %d: %v", len(got), got)
	}
}

// 正例：只有 tickLeavePlayer 那一处。
func TestLeavePlayerEdgeGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/surface_motion.go", `package ui

func (a *App) tickLeavePlayer(onPlayer bool) {
	if !onPlayer && a.wasOnPlayer {
		a.leavePlayer()
	}
}
`)
	got, err := checkLeavePlayerEdge(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("边沿里那一处是合法的，不该报：%v", got)
	}
}

// 反例：调用点没了（改名或整段删掉）也算红——这条判据的对象不能凭空消失。
func TestLeavePlayerEdgeMissingRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/surface_motion.go", "package ui\n\nfunc (a *App) tickLeavePlayer(onPlayer bool) {}\n")
	got, err := checkLeavePlayerEdge(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1（找不到调用点要报，别静默绿）, got %d: %v", len(got), got)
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
	writeFile(t, root, "doc/conventions/boundaries.md", "密钥形态（`sk-`、`ghp_`、私钥块）由 make rules-check 扫。\n")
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

// 反例：浮层淡出值缓在 App 上懒建，离开时淡到 0 就冻结，再进播放页永远不显。
func TestChromeFadePerPageRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/player.go", `package ui

func (a *App) ensureChromeFade() *ui.Animated {
	a.chromeFadeAnim = ui.AnimateTo(nil, ui.Smooth)
	return a.chromeFadeAnim
}
`)
	got, err := checkChromeFadePerPage(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Rule != "chrome-fade-per-page" {
		t.Fatalf("want 1 chrome-fade-per-page，got %d: %v", len(got), got)
	}
}

// 正例：每张播放页在 PlayerPage 里各建一条。
func TestChromeFadePerPageGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/player.go", `package ui

func (a *App) PlayerPage() {
	a.chromeFadeAnim = ui.AnimateTo(nil, ui.Smooth)
}
`)
	got, err := checkChromeFadePerPage(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("PlayerPage 里建是合法的，不该报：%v", got)
	}
}

// 反例：对象没了（字段改名）要红，不能静默绿。
func TestChromeFadePerPageMissingRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/player.go", "package ui\n\nfunc (a *App) PlayerPage() {}\n")
	got, err := checkChromeFadePerPage(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 finding（对象没了）, got %d: %v", len(got), got)
	}
}

// 反例：起播/连弹幕写在只建一次的播放页体里，同页换台之后就没人再问。
func TestPlayerFrameEnsuresRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/player.go", `package ui

func (a *App) PlayerPage() {
	a.ensureFocusMedia()
	a.ensureDanmaku()
	a.ensureDanmuLoop()
	a.syncAuthAvatars()
}
`)
	writeFile(t, root, "internal/ui/home.go", `package ui

func (a *App) tickShell(c *Context) {}
`)
	got, err := checkPlayerFrameEnsures(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("want 4 findings（四个都写在页面体里），got %d: %v", len(got), got)
	}
}

// 正例：三个 ensure 都在 tickShell 里每帧问。
func TestPlayerFrameEnsuresGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/home.go", `package ui

func (a *App) tickShell(c *Context) {
	a.ensureFocusMedia()
	a.ensureDanmaku()
	a.ensureDanmuLoop()
	a.syncAuthAvatars()
}
`)
	got, err := checkPlayerFrameEnsures(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("tickShell 里问是合法的，不该报：%v", got)
	}
}

// 反例：对象没了（函数改名）要红，不能静默绿。
func TestPlayerFrameEnsuresMissingRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/home.go", "package ui\n\nfunc (a *App) tickShell(c *Context) {}\n")
	got, err := checkPlayerFrameEnsures(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("want 4 findings（四个对象都没了）, got %d: %v", len(got), got)
	}
}

// 反例：路由边沿留在只建一次的外壳构建体里，进关注页永远不会自动刷新。
func TestFollowsEnterEdgeRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/home.go", `package ui

func (a *App) shellBody() {
	if p := a.routePath(); p != a.lastRoute {
		a.lastRoute = p
	}
}
`)
	got, err := checkFollowsEnterEdge(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Rule != "follows-enter-edge" {
		t.Fatalf("want 1 follows-enter-edge，got %d: %v", len(got), got)
	}
}

// 正例：边沿在 tickShell 里每帧查。
func TestFollowsEnterEdgeGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/home.go", `package ui

func (a *App) tickShell(c *Context) {
	if p := a.routePath(); p != a.lastRoute {
		a.lastRoute = p
	}
}
`)
	got, err := checkFollowsEnterEdge(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("tickShell 里查是合法的，不该报：%v", got)
	}
}

// 反例：对象没了（lastRoute 改了名）要红，不能静默绿。
func TestFollowsEnterEdgeMissingRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/home.go", "package ui\n\nfunc (a *App) tickShell(c *Context) {}\n")
	got, err := checkFollowsEnterEdge(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 finding（对象没了）, got %d: %v", len(got), got)
	}
}

// 反例：岛的构建体直接读普通字段，第一帧之后换台还是旧的那一间，判据必须红。
func TestIslandProjectionRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/island.go", `package ui

func (a *App) playerIsland(w float32) {
	s := a.current()
	_ = s
}
`)
	got, err := checkIslandProjection(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Rule != "island-projection" {
		t.Fatalf("want 1 island-projection，got %d: %v", len(got), got)
	}
	if got[0].Line != 4 {
		t.Errorf("line = %d，应指向 a.current() 那一行", got[0].Line)
	}
}

// 正例：绑 islandNow 投影（或者别的函数读普通字段，如动作处理）都不报。
func TestIslandProjectionGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/island.go", `package ui

func (a *App) playerIsland(w float32) {
	s := a.ensureIslandNow().Get().room
	_ = s
}

func (a *App) islandTap() { a.openRoom(a.current()) }
`)
	got, err := checkIslandProjection(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("绑投影是合法的，不该报：%v", got)
	}
}

// 反例：别的文件里这么写不归这条判据管（只管 island.go 的三个构建体）。
func TestIslandProjectionOtherFileGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/elsewhere.go", `package ui

func (a *App) elsewhere() { _ = a.current() }
`)
	got, err := checkIslandProjection(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("只该看 island.go：%v", got)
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

// 反例：墙的每帧同步留在外壳构建体/别处，回墙时不会再跑。
func TestWallFrameShowRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/home.go", `package ui

func (a *App) shellBody() {
	a.watchShow(nil)
}
`)
	got, err := checkWallFrameShow(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 findings（调错了地方 + tickShell 里没有）, got %d: %v", len(got), got)
	}
}

// 正例：tickShell 每帧调，watchWall 建墙那一帧带新 rects 调一次。
func TestWallFrameShowGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/home.go", `package ui

func (a *App) tickShell(c *Context) {
	a.watchShow(a.watch.rects)
}
`)
	writeFile(t, root, "internal/ui/watch.go", `package ui

func (a *App) watchWall() {
	a.watchShow(rm)
}
`)
	got, err := checkWallFrameShow(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("tickShell 里调是合法的，不该报：%v", got)
	}
}

// 反例：对象没了（函数改名）要红，不能静默绿。
func TestWallFrameShowMissingRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/ui/home.go", "package ui\n\nfunc (a *App) tickShell(c *Context) {}\n")
	got, err := checkWallFrameShow(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 finding（对象没了）, got %d: %v", len(got), got)
	}
}

// 反例：视图直接读选择字段，信号不会跟着变。
