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

// checkUINoProtocol：internal/ui 只消费 internal/live 的类型，不实现协议。
//
// 「协议代码进了 internal/ui」是 review 最容易漏的一类：请求、解析、签名、
// 重试一旦长进界面层，平台细节改动就会把界面一起拖下水。判据落在 import 上——
// 平台 SDK、HTTP 客户端、WebSocket 客户端都不许出现在 internal/ui 的非测试文件里。
func checkUINoProtocol(root string) ([]Finding, error) {
	dir := filepath.Join(root, "internal", "ui")
	if _, err := os.Stat(dir); err != nil {
		return nil, nil // 没有这个目录就没有这条判据的对象
	}
	forbidden := []string{
		"net/http",
		"github.com/rongyuio/bilibili",
		"github.com/Akegarasu/blivedm-go",
		"github.com/coder/websocket",
		"github.com/go-resty/resty",
		"github.com/egoist/mygo/plugins/fetch",
		"github.com/egoist/mygo/plugins/websocket",
	}
	var out []Finding
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			for _, bad := range forbidden {
				if path == bad || strings.HasPrefix(path, bad+"/") {
					out = append(out, Finding{"ui-no-protocol", rel, fset.Position(imp.Pos()).Line,
						"internal/ui 不实现协议（请求、解析、签名、重试）：把这段移进 internal/live 或它该在的域"})
					break
				}
			}
		}
		return nil
	})
	return out, err
}

// checkNoCGO：仓库自有代码里不许 import "C"。
//
// 「只有 Windows，没有 cgo」以前靠「没有 C 工具链」兜底，但 CI 为 -race
// 装了 mingw，gcc 在 PATH 上，cgo 现在编得过——规矩得由判据自己守。
func checkNoCGO(root string) ([]Finding, error) {
	var out []Finding
	fset := token.NewFileSet()
	err := walkGo(root, func(abs, rel string) error {
		f, perr := parser.ParseFile(fset, abs, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		for _, imp := range f.Imports {
			if strings.Trim(imp.Path.Value, `"`) == "C" {
				out = append(out, Finding{"no-cgo", rel, fset.Position(imp.Pos()).Line,
					"import \"C\"：只有 Windows，没有 cgo；跨平台调用走 purego"})
			}
		}
		return nil
	})
	return out, err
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

// inUIDir 判断一个仓库相对路径是不是 internal/ui 的生产代码（不是它的测试）。
// 结构约束型判据只对界面那个包负责，也只对它真的会执行的代码负责。
func inUIDir(rel string) bool {
	return strings.HasPrefix(rel, "internal/ui/") && !strings.HasSuffix(rel, "_test.go")
}

// engineAssertNeedle 是「取具体引擎」的那一句。它只许出现在 playbackEngineOf 里：
// 散落各处的断言换实现时一半静默降级、一半静默丢日志，两半行为不一致且都不报错。
//
// 这条原来是 internal/ui 里一个读源码的测试。它是「只写一处」的结构约束，不是
// 用户能看见的行为，所以归这里——测试里读源码会随文件挪动假红、随新文件假绿。
func checkEngineAssertSingle(root string) ([]Finding, error) {
	const needle = "Engine().(*playback.Engine)"
	var out []Finding
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) {
			return nil
		}
		src, rerr := os.ReadFile(abs)
		if rerr != nil {
			return rerr
		}
		if !strings.Contains(string(src), needle) {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name == "playbackEngineOf" {
				continue
			}
			start := fset.Position(fd.Pos()).Offset
			end := fset.Position(fd.End()).Offset
			if start < 0 || end > len(src) || start >= end {
				continue
			}
			if strings.Contains(string(src[start:end]), needle) {
				out = append(out, Finding{"engine-assert-single", rel, fset.Position(fd.Pos()).Line,
					"又写死了一处 " + needle + "：走 playbackEngineOf"})
			}
		}
		return nil
	})
	return out, err
}

// 界面不给元素挂 Match 身份：页面之间一律硬切。
//
// 「元素 Match」要在两帧之间对齐几何，谁持有身份、谁在飞、落点是哪一块全靠状态
// 机串，最后表现为「从墙上放大」「模糊画面闪一下」「岛和墙一起飞」。这条也是从
// 读源码的测试搬过来的：挂没挂身份是代码结构，用户的判据是「第一帧就是最终版面」，
// 那条另有测试守着。
func checkNoMatchIdentity(root string) ([]Finding, error) {
	var out []Finding
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		ast.Inspect(f, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Match" {
				out = append(out, Finding{"no-match-identity", rel, fset.Position(kv.Pos()).Line,
					"给元素挂了 Match 身份：页面之间一律硬切"})
			}
			return true
		})
		return nil
	})
	return out, err
}

// exitArmNames 是「等第二拍」那台换路由机器的名字。它整条删掉了：
// 代价是第二次「离开播放页」被吞、还得自己 invalidateWindows 续帧。
var exitArmNames = map[string]bool{"tickExitArm": true, "exitArmAt": true, "exitAction": true}

// 那台两拍推迟的机器不许回来。
//
// 行为那一半另有测试（TestLeaveRequestsBothApply：收起紧接着关掉，两次都要生效）。
// 名字在不在，是代码结构，不是行为。
func checkNoExitArm(root string) ([]Finding, error) {
	var out []Finding
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && exitArmNames[id.Name] {
				out = append(out, Finding{"no-exit-arm", rel, fset.Position(id.Pos()).Line,
					"「等第二拍」的换路由机器又回来了：" + id.Name})
			}
			return true
		})
		return nil
	})
	return out, err
}

// 切分区页签必须经 OnClick 推迟到本帧构建之后。
//
// 内联写 a.FollowsSection（a.selectFollowsSection 就是写它）会让同一帧里的
// 滑块按旧值算位置、内容区却按新值建：点一下，滑块在新位置、列表还是旧的。
// 这是写法约束，不是用户能看见的行为（那一帧的错位在 Tester 里没有可读的
// 观察面），所以它在 rules 里，而不是在一个读源码的测试里。
func checkFollowsTabDeferred(root string) ([]Finding, error) {
	var out []Finding
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) || !strings.HasSuffix(rel, "follows_page.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != "followsSectionTab" {
				continue
			}
			var lits [][2]int
			ast.Inspect(fd, func(n ast.Node) bool {
				if fl, ok := n.(*ast.FuncLit); ok {
					lits = append(lits, [2]int{fset.Position(fl.Pos()).Offset, fset.Position(fl.End()).Offset})
				}
				return true
			})
			inLit := func(p token.Pos) bool {
				o := fset.Position(p).Offset
				for _, s := range lits {
					if o >= s[0] && o < s[1] {
						return true
					}
				}
				return false
			}
			ast.Inspect(fd, func(n ast.Node) bool {
				switch v := n.(type) {
				case *ast.CallExpr:
					if sel, ok := v.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "selectFollowsSection" && !inLit(v.Pos()) {
						out = append(out, Finding{"follows-tab-deferred", rel, fset.Position(v.Pos()).Line,
							"内联切了分区：用 tab.OnClick 推迟到本帧构建之后"})
					}
				case *ast.AssignStmt:
					for _, lhs := range v.Lhs {
						if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "FollowsSection" && !inLit(v.Pos()) {
							out = append(out, Finding{"follows-tab-deferred", rel, fset.Position(v.Pos()).Line,
								"内联写了 a.FollowsSection：用 tab.OnClick 推迟到本帧构建之后"})
						}
					}
				}
				return true
			})
		}
		return nil
	})
	return out, err
}

// 播放页浮层淡出值必须每张播放页各建一条，不许缓在 App 上跨页面复用。
//
// ui.NewAnimated 把帧循环登记在创建它的作用域上：页面被丢弃（收起 /
// 关闭 / 换页），帧循环和 target 的 Watch 一起停。缓在 App 上（懒建
// ensure 之类）复用的话，再进播放页拿到的是停住的值——离开时刚好淡到
// 0，之后顶栏和控制条永远不显示。
func checkChromeFadePerPage(root string) ([]Finding, error) {
	var out []Finding
	sites := 0
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				as, ok := n.(*ast.AssignStmt)
				if !ok {
					return true
				}
				for _, lhs := range as.Lhs {
					sel, ok := lhs.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					id, ok := sel.X.(*ast.Ident)
					if !ok || id.Name != "a" || sel.Sel.Name != "chromeFadeAnim" {
						continue
					}
					sites++
					if fd.Name.Name != "PlayerPage" {
						out = append(out, Finding{"chrome-fade-per-page", rel, fset.Position(sel.Pos()).Line,
							"a.chromeFadeAnim 在 " + fd.Name.Name + " 里被赋值：淡出动画每张播放页各建一条，只在 PlayerPage 里建"})
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if sites == 0 {
		out = append(out, Finding{"chrome-fade-per-page", "internal/ui", 0,
			"找不到 a.chromeFadeAnim 的赋值：这条判据的对象没了，先确认它是不是改名了"})
	}
	return out, nil
}

// 那些 0.x 里每帧问、1.0 里必须继续每帧问的 ensure/sync 只许在 tickShell 里调：
// 播放页起播 / 连弹幕 / 弹幕推动器 / 各平台登录头像预取。
//
// 0.x 的 PlayerPage 每帧重建，这三件写在页面体里就等于每帧跑；1.0 的
// 播放页只建一次，同路由换台（Router.Replace）连重建都没有——留在页面
// 体里就只有进页面那一帧跑过一次：换台之后不再起播（没有媒体轮次，地址
// 不续、断流不重连），新房间不连弹幕，弹幕开关重新打开推动器也不回来。
func checkPlayerFrameEnsures(root string) ([]Finding, error) {
	want := map[string]bool{"ensureFocusMedia": true, "ensureDanmaku": true, "ensureDanmuLoop": true, "syncAuthAvatars": true}
	seen := map[string]int{}
	var out []Finding
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || !want[sel.Sel.Name] {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "a" {
					return true
				}
				seen[sel.Sel.Name]++
				if fd.Name.Name != "tickShell" {
					out = append(out, Finding{"player-frame-ensures", rel, fset.Position(sel.Pos()).Line,
						"a." + sel.Sel.Name + " 在 " + fd.Name.Name + " 里被调：播放页每帧要问的事只在 tickShell 里问"})
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for name := range want {
		if seen[name] == 0 {
			out = append(out, Finding{"player-frame-ensures", "internal/ui", 0,
				"找不到 a." + name + " 的调用：这条判据的对象没了，先确认它是不是改名了"})
		}
	}
	return out, nil
}

// 岛的内容不许在构建体里直接捕获普通字段。
//
// 岛挂在壳根上、不在路由视图里，视图只建一次：构建体里读 a.current() /
// a.routePath() 就是把「这一路是谁、在哪一页」写死在第一次展开那一刻，
// 换台、收起之后标题、头像、收藏星、热区文案全是旧的。这些每帧由
// publishIslandNow 投影进 islandNow，构建体只能绑它（见 playerIsland 的
// nowOf / roomOf）。这是读法的结构约束，不是行为——写错了画面上第一帧
// 完全正常。
func checkIslandProjection(root string) ([]Finding, error) {
	var out []Finding
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) || !strings.HasSuffix(rel, "island.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			switch fd.Name.Name {
			case "Island", "islandBody", "playerIsland":
			default:
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || id.Name != "a" {
					return true
				}
				switch sel.Sel.Name {
				case "current", "focus", "routePath", "wallActiveKey", "islandCloseLabel":
					out = append(out, Finding{"island-projection", rel, fset.Position(sel.Pos()).Line,
						"岛的构建体直接读了 a." + sel.Sel.Name + "：走 islandNow 投影，普通字段建一次就冻住了"})
				}
				return true
			})
		}
		return nil
	})
	return out, err
}

// 进关注页的路由边沿只许留在 tickShell 里查。
//
// 0.x 的 Shell 每帧重建，这段写在构建体里等于每帧跑；1.0 的外壳只建一次，
// 留在构建体里就只在启动那一帧查过一次，之后进关注页再也不会自动刷新。
// lastRoute 是这条边沿的闸门：它只该在 tickShell 里写。
func checkFollowsEnterEdge(root string) ([]Finding, error) {
	var out []Finding
	sites := 0
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) || !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				as, ok := n.(*ast.AssignStmt)
				if !ok {
					return true
				}
				for _, lhs := range as.Lhs {
					sel, ok := lhs.(*ast.SelectorExpr)
					if !ok {
						continue
					}
					id, ok := sel.X.(*ast.Ident)
					if !ok || id.Name != "a" || sel.Sel.Name != "lastRoute" {
						continue
					}
					sites++
					if fd.Name.Name != "tickShell" {
						out = append(out, Finding{"follows-enter-edge", rel, fset.Position(sel.Pos()).Line,
							"a.lastRoute 在 " + fd.Name.Name + " 里被写：进关注页的边沿只在 tickShell 里查"})
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if sites == 0 {
		out = append(out, Finding{"follows-enter-edge", "internal/ui", 0,
			"找不到 a.lastRoute 的写入：这条判据的对象没了，先确认它是不是改名了"})
	}
	return out, nil
}

// leavePlayer 只许在「刚从播放页离开」那一帧调一次。
//
// 它里面有一次平台往返（windowFullScreen）。写成「只要不在播放页就每帧调」，
// 首页静置每秒白花六十次；写成别的路径也能调，就没人知道它到底跑了几次。
// 所以：全仓只许一处调用，而且在 tickLeavePlayer 里。这是调用点的结构约束，
// 不是行为——每帧调一次在画面上什么都看不出来。
func checkLeavePlayerEdge(root string) ([]Finding, error) {
	type site struct {
		rel  string
		line int
		fn   string
	}
	var sites []site
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "leavePlayer" {
					return true
				}
				sites = append(sites, site{rel, fset.Position(call.Pos()).Line, fd.Name.Name})
				return true
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, s := range sites {
		if s.fn != "tickLeavePlayer" {
			out = append(out, Finding{"leave-player-edge", s.rel, s.line,
				"leavePlayer 在 " + s.fn + " 里被调了：它只能在 tickLeavePlayer 的「刚离开那一帧」调一次"})
		}
	}
	if len(sites) == 0 {
		out = append(out, Finding{"leave-player-edge", "internal/ui", 0,
			"找不到 leavePlayer 的调用点：这条判据的对象没了，先确认它是不是改名了"})
	}
	if len(sites) > 1 {
		out = append(out, Finding{"leave-player-edge", "internal/ui", 0,
			"leavePlayer 有不止一处调用点：每多一处就多一次没人数的平台往返"})
	}
	return out, nil
}

// watchShow 是墙可见时的每帧同步，只许在 tickShell 里每帧调（视图建的
// 那一帧由 watchWall 带新 rects 调一次）。
//
// 0.x 的墙视图每帧重建，watchShow 写在墙体里就等于每帧跑；1.0 的墙只在
// 尺寸/房间表变化时重建，从播放页回墙时它不会再跑：hiddenSince 清不掉、
// 离线格不再重探、格子的会话不补齐，墙就停在那里。
func checkWallFrameShow(root string) ([]Finding, error) {
	var out []Finding
	seenTick := 0
	err := walkGo(root, func(abs, rel string) error {
		if !inUIDir(rel) {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, abs, nil, 0)
		if perr != nil {
			return perr
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "watchShow" {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "a" {
					return true
				}
				if fd.Name.Name == "tickShell" {
					seenTick++
					return true
				}
				if fd.Name.Name == "watchWall" {
					return true
				}
				out = append(out, Finding{"wall-frame-show", rel, fset.Position(sel.Pos()).Line,
					"a.watchShow 在 " + fd.Name.Name + " 里被调：墙可见时的每帧同步只在 tickShell 里每帧问"})
				return true
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if seenTick == 0 {
		out = append(out, Finding{"wall-frame-show", "internal/ui", 0,
			"找不到 tickShell 里 a.watchShow 的调用：这条判据的对象没了，先确认它是不是改名了"})
	}
	return out, nil
}
