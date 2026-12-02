// Command skillscheck 保证 .agents/skills 与 go.mod 钉住的 MyGo CLI 会写出来的那份一致。
//
// 为什么要有它：技能跟着 CLI 版本走。升级 MyGo（0.x 的 minor bump 也算）时，
// 上游可能顺手改了技能正文——v0.11.1 就把 mygo-native-modules 里「native.View
// 只有 Swift 的 NSView」改成「Swift 的 NSView/UIView 或 Kotlin 的 View」。漏装
// 没有症状：构建不红、测试不响，只是 agent 从此读到一份过期的规矩，而且读得
// 越顺，错得越深。这件事要么有人记得，要么有工具守着；靠人是记不住的。
//
// 判据不复制 install-skills 的映射（.tmpl 渲染、gitignore → .gitignore）：让
// CLI 自己在一个临时目录里写一遍，再拿它当基准逐文件比。抄一份映射就是等它漂，
// 漂了的表现是「装完还是红」。
//
// 另一半：Claude Code 只从 .claude/skills 发现项目技能，读不到 .agents/skills，
// 也没有「再加一个技能根」的设置。.claude/skills/<name>/SKILL.md 是派生产物：
// frontmatter 原样搬自 .agents，正文只写 canonical 路径；本工具按 .agents 重新
// 生成再逐字节比，`-write` 写出来（make install-skills）。
//
// 用法（仓库根）：go run ./tools/skillscheck
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// skillPrefix 是「这份技能属于 MyGo，而不是本仓库自己写的」的判据。仓库自己
// 加的技能用别的名字，不归这条管；上游不再发的 mygo-* 技能则必须是红灯。
const skillPrefix = "mygo-"

// handAuthored 是 MyGo 文档要求项目自己放的 mygo-* 技能：automation 插件要求
// 用了它的项目在 .agents/skills/mygo-automation/ 留一份 discovery stub
// （third_party/mygo/docs/plugins/automation.md:422-443「A skill for agents」）。
// 它由项目手写，install-skills 不会发，所以不能按「上游已经不发」判红。
var handAuthored = map[string]bool{"mygo-automation": true}

func main() {
	root := flag.String("root", ".", "仓库根")
	write := flag.Bool("write", false, "按 .agents/skills 重新生成 .claude/skills 指针")
	flag.Parse()

	tmp, err := os.MkdirTemp("", "skillscheck-")
	if err != nil {
		fail(err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	if out, err := generate(*root, tmp); err != nil {
		fail(fmt.Errorf("go tool mygo install-skills 跑不动：%v\n%s", err, out))
	}

	problems, files, err := compare(
		filepath.Join(tmp, ".agents", "skills"),
		filepath.Join(*root, ".agents", "skills"),
	)
	if err != nil {
		fail(err)
	}

	stubProblems, stubs, err := checkClaudeStubs(*root, *write)
	if err != nil {
		fail(err)
	}
	problems = append(problems, stubProblems...)

	if len(problems) > 0 {
		fmt.Printf("%d 处不通过：\n", len(problems))
		for _, p := range problems {
			fmt.Println("  -", p)
		}
		fmt.Println("\n技能与 CLI 不一致，或缺 Claude 指针：跑 `make install-skills`" +
			"（更新 .agents/skills，并按它重新生成 .claude/skills）。" +
			"判据在 tools/skillscheck——别在别处另写一份。")
		os.Exit(1)
	}
	if *write {
		fmt.Printf("已按 .agents/skills 生成 %d 份 Claude 指针\n", stubs)
	}
	fmt.Printf("skills-check ok：%d 个技能文件与钉住的 MyGo 逐字节一致，%d 份 Claude 指针与生成结果一致\n", files, stubs)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "skillscheck:", err)
	os.Exit(2)
}

// generate 让钉住的 CLI 自己把技能写到 dir：那是唯一一份映射规则。
func generate(root, dir string) ([]byte, error) {
	cmd := exec.Command("go", "tool", "mygo", "install-skills", dir)
	cmd.Dir = root
	return cmd.CombinedOutput()
}

// compare 拿 bundle（CLI 刚写出来的）当基准比 installed（仓库里提交的那份）：
//
//  1. bundle 里每个文件都得在 installed 里，且逐字节相同；
//  2. installed 里的 mygo-* 技能目录都得还在 bundle 里（handAuthored 除外）——
//     上游改名或删掉的技能不会被 install-skills 带走（它只覆盖自己发的文件），
//     留着就是一份没人管的旧规矩。
//
// installed 里那些不属于 bundle 的文件（本仓库自己加的技能）不归这条管。
func compare(bundle, installed string) ([]string, int, error) {
	var problems []string
	files := 0

	err := filepath.WalkDir(bundle, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(bundle, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		files++

		want, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		got, err := os.ReadFile(filepath.Join(installed, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, ".agents/skills/"+rel+"：缺这个文件")
			return nil
		}
		if err != nil {
			return err
		}
		if !bytes.Equal(want, got) {
			problems = append(problems, ".agents/skills/"+rel+"：内容与钉住的 CLI 写出来的不一样")
		}
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("读 bundle %s：%w", bundle, err)
	}

	bundled, err := skillDirs(bundle)
	if err != nil {
		return nil, 0, err
	}
	here, err := skillDirs(installed)
	if err != nil {
		return nil, 0, err
	}
	for name := range here {
		if !strings.HasPrefix(name, skillPrefix) || bundled[name] || handAuthored[name] {
			continue
		}
		problems = append(problems, ".agents/skills/"+name+"：钉住的 MyGo 已经不发这份技能了")
	}

	sort.Strings(problems)
	return problems, files, nil
}

// claudeStubMarker 认出一份 .claude 技能是不是本工具生成的指针。
const claudeStubMarker = "This is a pointer, not the skill. Read `.agents/skills/"

// renderClaudeStub 从 .agents 技能的正文生成 .claude 指针：frontmatter 原样
// 搬过来（description 决定 Claude 何时触发），正文只写 canonical 路径。
func renderClaudeStub(name string, src []byte) ([]byte, error) {
	lines := strings.SplitAfter(string(src), "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[0]) != "---" {
		return nil, fmt.Errorf("%s 没有 frontmatter", name)
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return nil, fmt.Errorf("%s 的 frontmatter 没有闭合", name)
	}
	var b strings.Builder
	b.WriteString(strings.Join(lines[:end+1], ""))
	b.WriteString("\n")
	b.WriteString(claudeStubMarker)
	b.WriteString(name)
	b.WriteString("/SKILL.md` in the project root before acting; that file is the source of truth.\n")
	return []byte(b.String()), nil
}

// claudeStubs 算出 .agents/skills 下每份技能应有的 .claude 指针内容。
func claudeStubs(root string) (map[string][]byte, error) {
	agents := filepath.Join(root, ".agents", "skills")
	entries, err := os.ReadDir(agents)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string][]byte{}, nil
	}
	if err != nil {
		return nil, err
	}
	stubs := map[string][]byte{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		src, err := os.ReadFile(filepath.Join(agents, name, "SKILL.md"))
		if errors.Is(err, fs.ErrNotExist) {
			continue // 没有 SKILL.md 的目录不是技能
		}
		if err != nil {
			return nil, err
		}
		stub, err := renderClaudeStub(name, src)
		if err != nil {
			return nil, err
		}
		stubs[name] = stub
	}
	return stubs, nil
}

// checkClaudeStubs 把 .claude/skills 当派生产物验：每份 .agents 技能都要有一份
// 逐字节等于生成结果的指针，指向已删技能的旧指针也算红。write 为真时直接写出来。
//
// Claude Code 只从 .claude/skills 发现项目技能，读不到 .agents/skills；它也没有
// 「再加一个技能根」的设置。少了指针没有症状：技能还在，Claude 就是看不见。
func checkClaudeStubs(root string, write bool) ([]string, int, error) {
	stubs, err := claudeStubs(root)
	if err != nil {
		return nil, 0, err
	}
	claude := filepath.Join(root, ".claude", "skills")

	var problems []string
	for name, want := range stubs {
		path := filepath.Join(claude, name, "SKILL.md")
		if write {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return nil, 0, err
			}
			if err := os.WriteFile(path, want, 0o644); err != nil {
				return nil, 0, err
			}
		}
		got, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, ".claude/skills/"+name+"/SKILL.md：缺 Claude 指针，跑 make install-skills 生成")
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		if !bytes.Equal(got, want) {
			problems = append(problems, ".claude/skills/"+name+"/SKILL.md：与 .agents 生成的结果不一致，跑 make install-skills 重新生成")
		}
	}

	entries, err := os.ReadDir(claude)
	if errors.Is(err, fs.ErrNotExist) {
		entries = nil
	} else if err != nil {
		return nil, 0, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if _, ok := stubs[name]; ok {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(claude, name, "SKILL.md"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		if strings.Contains(string(raw), claudeStubMarker) {
			problems = append(problems, ".claude/skills/"+name+"/SKILL.md：指向的 .agents 技能已经不存在")
		}
	}

	sort.Strings(problems)
	return problems, len(stubs), nil
}

// skillDirs 列一个技能根下的一级目录名。
func skillDirs(root string) (map[string]bool, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() {
			names[e.Name()] = true
		}
	}
	return names, nil
}
