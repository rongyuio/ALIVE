// Command rulescheck 检查那些「能被一条命令证伪」的规矩。
//
// 判据只写在这一处。Makefile、CI、git 钩子都调同一个程序——各写一份排除
// 列表就会分叉，分叉的表现是「本地过了，CI 红」。
//
// 用法（仓库根）：
//
//	go run ./tools/rulescheck          # 跑全部判据
//	go run ./tools/rulescheck -list    # 列出判据名与它管什么
//	go run ./tools/rulescheck -root .  # 指定仓库根（测试用）
package main

import (
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Finding 是一条判据的结论。File 用仓库相对路径、斜杠分隔。
type Finding struct {
	Rule string
	File string
	Line int
	Msg  string
}

func (f Finding) String() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d: [%s] %s", f.File, f.Line, f.Rule, f.Msg)
	}
	return fmt.Sprintf("%s: [%s] %s", f.File, f.Rule, f.Msg)
}

type rule struct {
	name string
	doc  string
	run  func(root string) ([]Finding, error)
}

var rules = []rule{
	{"reverse-dep", "internal/* 不得 import internal/ui", checkReverseDep},
	{"ui-no-protocol", "internal/ui 不实现协议：不 import 平台 SDK、HTTP 或 WebSocket 客户端", checkUINoProtocol},
	{"color-literal", "internal/ui 不在颜色位置上写字面量，令牌来自 internal/theme", checkColorLiteral},
	{"platform-branch", "只有 Windows：我们的代码不留别的平台的构建约束与分支", checkPlatformBranch},
	{"no-cgo", "仓库自有代码不许 import \"C\"（只有 Windows，跨平台走 purego）", checkNoCGO},
	{"appdir-only", "落盘路径只经 internal/appdir", checkAppDir},
	{"test-no-sleep", "测试里不许 time.Sleep，时间只走 tt.Advance", checkTestSleep},
	{"no-secret", "密钥形态（sk- / ghp_ / 私钥块 / Bearer）不进仓库", checkSecrets},
	{"build-dir-ignored", ".mygo/ 等工具工作目录在 .gitignore 里，且是指名道姓的那一条", checkIgnoredBuildDirs},
	{"no-powershell", "仓库自有代码里不再有 PowerShell 脚本或 recipe 语法", checkNoPowerShell},
	{"engine-assert-single", "internal/ui 里取具体引擎的类型断言只许在 playbackEngineOf", checkEngineAssertSingle},
	{"no-match-identity", "internal/ui 不给元素挂 Match 身份（页面之间硬切）", checkNoMatchIdentity},
	{"no-exit-arm", "「等第二拍」换路由的那台机器不许回到 internal/ui", checkNoExitArm},
	{"follows-tab-deferred", "切分区页签经 OnClick 推迟，不许在构建里内联写", checkFollowsTabDeferred},
	{"leave-player-edge", "leavePlayer 只在 tickLeavePlayer 的「刚离开那一帧」调一次", checkLeavePlayerEdge},
	{"island-projection", "岛的内容走 islandNow 投影，构建体里不许直接读 current/focus/路由", checkIslandProjection},
	{"follows-enter-edge", "进关注页的路由边沿只在 tickShell 里查，外壳构建体里查一次就冻住", checkFollowsEnterEdge},
	{"player-frame-ensures", "播放页的起播/连弹幕/弹幕推动器只在 tickShell 里每帧问", checkPlayerFrameEnsures},
	{"chrome-fade-per-page", "播放页浮层淡出值每页新建，只在 PlayerPage 里赋值", checkChromeFadePerPage},
	{"wall-frame-show", "观测墙可见时的每帧同步只在 tickShell 里问", checkWallFrameShow},
	{"changelog-version", "mygo.json 的版本号在 CHANGELOG.md 里有一节说明", checkChangelogVersion},
	{"changelog-install", "每一版说明都有安装段并点名这一版的安装器", checkChangelogInstall},
}

func main() {
	root := flag.String("root", ".", "仓库根")
	list := flag.Bool("list", false, "列出判据名与它管什么")
	only := flag.String("only", "", "只跑这几条判据，逗号分隔（发版 workflow 用）")
	flag.Parse()

	if *list {
		for _, r := range rules {
			fmt.Printf("%-14s %s\n", r.name, r.doc)
		}
		return
	}

	picked := rules
	if *only != "" {
		want := map[string]bool{}
		for n := range strings.SplitSeq(*only, ",") {
			if n = strings.TrimSpace(n); n != "" {
				want[n] = true
			}
		}
		picked = nil
		for _, r := range rules {
			if want[r.name] {
				picked = append(picked, r)
				delete(want, r.name)
			}
		}
		if len(want) > 0 {
			fmt.Printf("rulescheck: -only 里有不存在的判据：%s\n", strings.Join(sortedSet(want), ", "))
			os.Exit(2)
		}
	}

	var all []Finding
	for _, r := range picked {
		found, err := r.run(*root)
		if err != nil {
			fmt.Printf("rulescheck: %s: %v\n", r.name, err)
			os.Exit(2)
		}
		all = append(all, found...)
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].File != all[j].File {
			return all[i].File < all[j].File
		}
		if all[i].Line != all[j].Line {
			return all[i].Line < all[j].Line
		}
		return all[i].Rule < all[j].Rule
	})
	for _, f := range all {
		fmt.Println(f)
	}
	if len(all) > 0 {
		fmt.Printf("\n%d 处违规。判据在 tools/rulescheck——别在别处另写一份。\n", len(all))
		os.Exit(1)
	}
	fmt.Printf("rules-check ok：%d 条判据\n", len(picked))
}

// sortedSet 把集合按字面排好，报错信息每次一样。
func sortedSet(m map[string]bool) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// checkReverseDep：internal/* 只许被 main.go 与 internal/ui 依赖，反向的
// `internal/x` import `internal/ui` 一个都不许。依赖方向的规矩要能被一条
// 命令证伪，否则它只是一句好听话。
func checkReverseDep(root string) ([]Finding, error) {
	module, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	uiImport := module + "/internal/ui"

	var out []Finding
	err = walkGo(root, func(abs, rel string) error {
		if !strings.HasPrefix(rel, "internal/") || strings.HasPrefix(rel, "internal/ui/") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, abs, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if path != uiImport && !strings.HasSuffix(path, "/internal/ui") {
				continue
			}
			out = append(out, Finding{
				Rule: "reverse-dep",
				File: rel,
				Line: fset.Position(imp.Pos()).Line,
				Msg:  "internal/* 不得 import " + path + "（依赖只朝一个方向：main.go → internal/ui → 其余）",
			})
		}
		return nil
	})
	return out, err
}

// modulePath 读 go.mod 的 module 行。用它的前缀而不是硬编码 "alive"：
// 判据写在仓库里，就不该假设仓库叫什么。
func modulePath(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", fmt.Errorf("go.mod 里没有 module 行")
}

// skipDir：不归这些判据管的目录。只写在这一处。
var skipDir = map[string]bool{
	".git": true, ".tmp": true, ".mygo": true, "build": true, "third_party": true, "node_modules": true,
}

// walkGo 遍历 root 下所有 .go 文件，回调拿到绝对路径与斜杠分隔的相对路径。
func walkGo(root string, fn func(abs, rel string) error) error {
	base, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	return filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != base && skipDir[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		return fn(path, filepath.ToSlash(rel))
	})
}
