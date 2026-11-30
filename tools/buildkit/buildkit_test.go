package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// buildkitTestBin 在临时目录里编一个 buildkit 出来，并按子命令直接跑。
// 这是本工具的公开边界：Makefile 也只调这条命令行。
func buildkitTestBin(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "buildkit")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build buildkit: %v\n%s", err, out)
	}
	return bin
}

func runBuildkit(t *testing.T, bin string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String() + stderr.String(), err
}

// echoStub 造一个回显环境变量与参数的小程序，替 run 子命令接住 exec。
func echoStub(t *testing.T) string {
	t.Helper()
	src := `package main
import ("fmt"; "os"; "strings")
func main() {
	fmt.Println("ARGS=" + strings.Join(os.Args[1:], " "))
	fmt.Println("ALIVE_MOCK=" + os.Getenv("ALIVE_MOCK"))
}
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module stub\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "echo-stub")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build echo stub: %v\n%s", err, out)
	}
	return bin
}

// run 子命令要把环境变量交给子进程，并把参数原样透传。
func TestBuildkitRunSetsEnvAndForwardsArgs(t *testing.T) {
	bin := buildkitTestBin(t)
	stub := echoStub(t)
	got, err := runBuildkit(t, bin, "run", "-env", "ALIVE_MOCK=danmu", "-exec", stub, "--", "run", "-tags", "mock", ".")
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, got)
	}
	if !strings.Contains(got, "ALIVE_MOCK=danmu") {
		t.Fatalf("环境变量没有传进子进程：%s", got)
	}
	if !strings.Contains(got, "run -tags mock .") {
		t.Fatalf("参数没有原样透传：%s", got)
	}
}

// e2e 那条路：run 要先建好 socket 父目录，并打印那行 MYGO_AUTOMATION。
func TestBuildkitRunPreparesSocketDir(t *testing.T) {
	bin := buildkitTestBin(t)
	root := t.TempDir()
	sock := filepath.Join(root, "nested", "alive.sock")
	stub := echoStub(t)
	got, err := runBuildkit(t, bin, "run", "-socket-dir", filepath.Dir(sock), "-env", "MYGO_AUTOMATION="+sock, "-exec", stub, "--", "run", "-tags", "e2e", ".")
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, got)
	}
	if st, err := os.Stat(filepath.Dir(sock)); err != nil || !st.IsDir() {
		t.Fatalf("socket 父目录没建出来：%v", err)
	}
	if !strings.Contains(got, "MYGO_AUTOMATION="+sock) {
		t.Fatalf("没打印 MYGO_AUTOMATION 那一行：%s", got)
	}
}

// clean 只删字面量 build，不接受路径参数。
func TestBuildkitCleanRemovesLiteralBuild(t *testing.T) {
	bin := buildkitTestBin(t)
	wd := t.TempDir()
	build := filepath.Join(wd, "build")
	if err := os.MkdirAll(filepath.Join(build, "windows-amd64"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(build, "windows-amd64", "ALIVE.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "clean")
	cmd.Dir = wd
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("clean failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(build); !os.IsNotExist(err) {
		t.Fatalf("build 没删掉：%v", err)
	}
}

func TestBuildkitCleanRejectsPathArg(t *testing.T) {
	bin := buildkitTestBin(t)
	got, err := runBuildkit(t, bin, "clean", "somewhere-else")
	if err == nil {
		t.Fatalf("clean 不该接受路径参数：%s", got)
	}
	if !strings.Contains(got, "usage") && !strings.Contains(got, "argument") {
		t.Fatalf("错误信息没说清用法：%s", got)
	}
}

// preflight 缺工具时早退，并说清缺什么。
func TestBuildkitPreflightMissingTool(t *testing.T) {
	bin := buildkitTestBin(t)
	got, err := runBuildkit(t, bin, "preflight", "-tool", "gcc", "-path", filepath.Join(t.TempDir(), "bin"))
	if err == nil {
		t.Fatalf("缺 gcc 应当失败：%s", got)
	}
	if !strings.Contains(got, "gcc") || !strings.Contains(got, "cgo") {
		t.Fatalf("没说清缺什么：%s", got)
	}
}

// preflight 检查版本：版本不对要报出来。
func TestBuildkitPreflightVersionMismatch(t *testing.T) {
	bin := buildkitTestBin(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "golangci-lint")
	if runtime.GOOS == "windows" {
		script += ".bat"
	}
	body := "@echo off\necho golangci-lint version 1.0.0\n"
	if runtime.GOOS != "windows" {
		body = "#!/bin/sh\necho 'golangci-lint version 1.0.0'\n"
	}
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := runBuildkit(t, bin, "preflight", "-tool", "golangci-lint", "-want", "v2.15.0", "-path", dir)
	if err == nil {
		t.Fatalf("版本不符应当失败：%s", got)
	}
	if !strings.Contains(got, "version mismatch") {
		t.Fatalf("没报版本不符：%s", got)
	}
}

// 闸门：Makefile 里的每个目标都不能再写 PowerShell 语法，SHELL 也不能是 pwsh。
func TestMakefileHasNoPowerShell(t *testing.T) {
	body, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, needle := range []string{"pwsh.exe", "$env:", "New-Item", "Remove-Item", "Get-Command", "Write-Output", "Test-Path", "-File tools/deps/fetch-mpv.ps1"} {
		if strings.Contains(text, needle) {
			t.Errorf("Makefile 里还有 PowerShell 语法 %q", needle)
		}
	}
	for _, target := range []string{"mock:", "mock-offline:", "e2e:", "clean:", "lint:", "race:", "hooks:"} {
		if !strings.Contains(text, "go run ./tools/buildkit") && !strings.Contains(text, target) {
			t.Errorf("目标 %s 没接上 buildkit", target)
		}
	}
	// run 子命令默认 exec=go，`--` 后面只写 go 的子命令（run），不再重复写 go。
	if strings.Contains(text, "-- go run") {
		t.Error("Makefile 里出现了 `-- go run`：run 子命令会把它变成 `go go run`")
	}
}
