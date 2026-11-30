package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// 颜色字面量：只在「颜色位置」上算违规——键名带 Color 的字段值、名字以
// Color 结尾的调用的第一个参数、color.RGBA/NRGBA 之类的复合字面量。
//
// 故意不扫两种东西：平台给的色号数据（弹幕粉丝牌的色表，那是数据不是令牌），
// 以及把平台色号和 "#ffffff" 做比较的表达式（那是比较，不是取色）。
var (
	hexColor  = regexp.MustCompile(`^"#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})"$`)
	skipColor = map[string]bool{"danmu_badge.go": true}
)

func checkColorLiteral(root string) ([]Finding, error) {
	dir := filepath.Join(root, "internal", "ui")
	if _, err := os.Stat(dir); err != nil {
		return nil, nil // 没有这个目录就没有这条判据的对象
	}
	var out []Finding
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || skipColor[name] {
			return nil
		}
		f, perr := parser.ParseFile(fset, p, nil, 0)
		if perr != nil {
			return perr
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		add := func(pos token.Pos, msg string) {
			out = append(out, Finding{"color-literal", rel, fset.Position(pos).Line, msg})
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.KeyValueExpr:
				key, ok := v.Key.(*ast.Ident)
				if !ok || !strings.Contains(strings.ToLower(key.Name), "olor") {
					return true
				}
				if lit, ok := v.Value.(*ast.BasicLit); ok && lit.Kind == token.STRING && hexColor.MatchString(lit.Value) {
					add(lit.Pos(), "颜色字面量 "+lit.Value+"：取 internal/theme 的令牌，别在界面上写死色值")
				}
			case *ast.CallExpr:
				if !strings.HasSuffix(calleeName(v.Fun), "Color") || len(v.Args) == 0 {
					return true
				}
				if lit, ok := v.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING && hexColor.MatchString(lit.Value) {
					add(lit.Pos(), "颜色字面量 "+lit.Value+"：取 internal/theme 的令牌，别在界面上写死色值")
				}
			case *ast.CompositeLit:
				sel, ok := v.Type.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "color" {
					add(v.Pos(), "color."+sel.Sel.Name+" 字面量：取 internal/theme 的令牌，别在界面上写死色值")
				}
			}
			return true
		})
		return nil
	})
	return out, err
}

// calleeName 取调用名：`ui.TextColor(` → "TextColor"，`TextColor(` → "TextColor"。
func calleeName(fun ast.Expr) string {
	switch v := fun.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return v.Sel.Name
	}
	return ""
}

var otherPlatforms = []string{"darwin", "linux", "freebsd", "openbsd", "netbsd", "solaris", "js", "android", "ios"}

// 只有 Windows 是目标平台：我们的代码里不留别的平台的分支。三种形态都算：
// //go:build 里点名别的平台、switch 里 case 别的平台、runtime.GOOS 和字符串比较。
// 单纯把 runtime.GOOS 当值打日志不算分支。
func checkPlatformBranch(root string) ([]Finding, error) {
	var out []Finding
	fset := token.NewFileSet()
	err := walkGo(root, func(abs, rel string) error {
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			return rerr
		}
		for i, line := range strings.Split(string(raw), "\n") {
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, "//go:build") && mentionsOtherPlatform(t) {
				out = append(out, Finding{"platform-branch", rel, i + 1, "构建约束点名了别的平台：" + t})
			}
		}
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.CaseClause:
				for _, e := range v.List {
					if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING && isOtherPlatform(lit.Value) {
						out = append(out, Finding{"platform-branch", rel, fset.Position(lit.Pos()).Line, "分支写给了别的平台：" + lit.Value})
					}
				}
			case *ast.BinaryExpr:
				if v.Op != token.EQL && v.Op != token.NEQ {
					return true
				}
				if !isGOOS(v.X) && !isGOOS(v.Y) {
					return true
				}
				for _, e := range []ast.Expr{v.X, v.Y} {
					if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING && isOtherPlatform(lit.Value) {
						out = append(out, Finding{"platform-branch", rel, fset.Position(lit.Pos()).Line, "按平台分叉了：" + lit.Value + "（只有 Windows 是目标平台）"})
					}
				}
			}
			return true
		})
		return nil
	})
	return out, err
}

func mentionsOtherPlatform(expr string) bool {
	for _, p := range otherPlatforms {
		if strings.Contains(expr, p) {
			return true
		}
	}
	return false
}

func isOtherPlatform(quoted string) bool {
	s := strings.Trim(quoted, `"`)
	for _, p := range otherPlatforms {
		if s == p {
			return true
		}
	}
	return false
}

func isGOOS(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "GOOS" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "runtime"
}

// 落盘根目录只有 internal/appdir 算得出来。别的地方直接摸系统目录，开发版和
// 正式版的数据就会串在一起。
func checkAppDir(root string) ([]Finding, error) {
	appdir := "internal/appdir"
	var out []Finding
	fset := token.NewFileSet()
	err := walkGo(root, func(abs, rel string) error {
		if rel == appdir || strings.HasPrefix(rel, appdir+"/") {
			return nil
		}
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "os" {
				return true
			}
			switch sel.Sel.Name {
			case "UserConfigDir", "UserCacheDir", "UserHomeDir":
				out = append(out, Finding{"appdir-only", rel, fset.Position(call.Pos()).Line, "落盘路径要走 internal/appdir，不要直接调 os." + sel.Sel.Name})
			case "Getenv":
				if len(call.Args) != 1 {
					return true
				}
				if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					v := strings.Trim(lit.Value, `"`)
					if v == "APPDATA" || v == "LOCALAPPDATA" {
						out = append(out, Finding{"appdir-only", rel, fset.Position(call.Pos()).Line, "落盘路径要走 internal/appdir，不要直接读 $" + v})
					}
				}
			}
			return true
		})
		return nil
	})
	return out, err
}

// 测试不靠挂钟：出现 time.Sleep 就是靠睡等，红。time.Now() 不在此列——用真实
// 时间戳搭 fixture 是正当的，靠它判断「过了多久」才是不正当的，那个靠人眼。
func checkTestSleep(root string) ([]Finding, error) {
	var out []Finding
	fset := token.NewFileSet()
	err := walkGo(root, func(abs, rel string) error {
		if !strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Sleep" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "time" {
				out = append(out, Finding{"test-no-sleep", rel, fset.Position(call.Pos()).Line, "测试里不许 time.Sleep：时间只走 tt.Advance"})
			}
			return true
		})
		return nil
	})
	return out, err
}

// 密钥形态。宁可误报也不放过：误报改一行，漏报是事故。
var secretPatterns = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`\bsk-[A-Za-z0-9]{20,}`), "像 OpenAI 的密钥"},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`), "像 GitHub 的令牌"},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`), "像 GitHub 的细粒度令牌"},
	{regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`), "私钥块"},
	{regexp.MustCompile(`\bBearer\s+[A-Za-z0-9._\-]{20,}`), "带 Bearer 的凭据"},
}

var scanExt = map[string]bool{
	".go": true, ".json": true, ".md": true, ".yml": true, ".yaml": true, ".ps1": true, ".sh": true,
}

func checkSecrets(root string) ([]Finding, error) {
	var out []Finding
	base, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	err = filepath.WalkDir(base, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if p != base && skipDir[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !scanExt[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		rel, rerr := filepath.Rel(base, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		for i, line := range strings.Split(string(raw), "\n") {
			for _, pat := range secretPatterns {
				if pat.re.MatchString(line) {
					out = append(out, Finding{"no-secret", rel, i + 1, "看起来是" + pat.why + "：密钥不进仓库、日志、截图、诊断包"})
				}
			}
		}
		return nil
	})
	return out, err
}

// powerShellSyntax 是 Makefile recipe 里不许出现的 PowerShell 形态。
// 每条都对应迁移前的真实写法：环境变量赋值、建目录、删目录、查命令、
// 输出、判存在、以及直接调 .ps1。
var powerShellSyntax = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`\$env:`), "PowerShell 环境变量赋值；用 buildkit run -env"},
	{regexp.MustCompile(`\bNew-Item\b`), "PowerShell 建目录；用 buildkit run -socket-dir"},
	{regexp.MustCompile(`\bRemove-Item\b`), "PowerShell 删目录；用 buildkit clean"},
	{regexp.MustCompile(`\bGet-Command\b`), "PowerShell 查命令；用 buildkit preflight"},
	{regexp.MustCompile(`\bWrite-Output\b`), "PowerShell 输出；用 echo"},
	{regexp.MustCompile(`\bTest-Path\b`), "PowerShell 判存在；逻辑进 Go 工具"},
	{regexp.MustCompile(`\bpwsh(\.exe)?\b`), "调用了 pwsh；SHELL 是 sh"},
	{regexp.MustCompile(`\.ps1\b`), "引用了 PowerShell 脚本；构建动作在 Go 工具里"},
}

// checkNoPowerShell：仓库自有代码里不再有 PowerShell 实现。
//
// 范围与 skipDir 一致：third_party 是上游、build 与 .tmp 是产物。注释行跳过——
// 讲历史与踩过的坑是有价值的教材，只有真的会执行的代码才算违规。
func checkNoPowerShell(root string) ([]Finding, error) {
	base, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	var out []Finding
	err = filepath.WalkDir(base, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if p != base && skipDir[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(base, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)

		// 脚本文件本身：出现即违规，不用看内容。
		if strings.EqualFold(filepath.Ext(d.Name()), ".ps1") {
			out = append(out, Finding{"no-powershell", rel, 1, "仓库自有代码里不再有 PowerShell 脚本；构建动作进 tools/buildkit"})
			return nil
		}

		// Makefile 只看 recipe 行（以 tab 开头）与变量定义，注释行不算。
		if d.Name() != "Makefile" {
			return nil
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		for i, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if !strings.HasPrefix(line, "\t") && !strings.Contains(line, ":=") && !strings.Contains(line, "?=") {
				continue
			}
			for _, pat := range powerShellSyntax {
				if pat.re.MatchString(line) {
					out = append(out, Finding{"no-powershell", rel, i + 1, pat.why})
				}
			}
		}
		return nil
	})
	return out, err
}
