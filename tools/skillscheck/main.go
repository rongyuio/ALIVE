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
// 也没有「再加一个技能根」的设置。每份 .agents/skills/<name> 必须在
// .claude/skills/<name>/SKILL.md 有一份只写 canonical 路径的指针；正文仍只有
// 一份，技能升级时不用改指针。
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

	stubProblems, stubs, err := checkClaudeStubs(*root)
	if err != nil {
		fail(err)
	}
	problems = append(problems, stubProblems...)

	if len(problems) > 0 {
		fmt.Printf("%d 处不通过：\n", len(problems))
		for _, p := range problems {
			fmt.Println("  -", p)
		}
		fmt.Println("\n技能与 CLI 不一致跑 `go tool mygo install-skills .`（make install-skills）；" +
			"缺 Claude 指针就补 `.claude/skills/<name>/SKILL.md`，正文只写 `.agents/skills/<name>/SKILL.md`。" +
			"判据在 tools/skillscheck——别在别处另写一份。")
		os.Exit(1)
	}
	fmt.Printf("skills-check ok：%d 个技能文件与钉住的 MyGo 逐字节一致，%d 份 Claude 指针齐备\n", files, stubs)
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

// checkClaudeStubs 保证 .agents/skills 下每份技能在 .claude/skills 都有指针。
//
// Claude Code 只从 .claude/skills 发现项目技能，读不到 .agents/skills；它也没有
// 「再加一个技能根」的设置。指针 stub 只写 canonical 路径，正文仍然只有一份，
// 所以技能升级时不用改这里。少了指针没有症状：技能还在，Claude 就是看不见。
func checkClaudeStubs(root string) ([]string, int, error) {
	agents := filepath.Join(root, ".agents", "skills")
	claude := filepath.Join(root, ".claude", "skills")
	entries, err := os.ReadDir(agents)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}

	var problems []string
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if _, err := os.Stat(filepath.Join(agents, name, "SKILL.md")); errors.Is(err, fs.ErrNotExist) {
			continue // 没有 SKILL.md 的目录不是技能
		} else if err != nil {
			return nil, 0, err
		}
		n++

		want := ".agents/skills/" + name + "/SKILL.md"
		stub := filepath.Join(claude, name, "SKILL.md")
		raw, err := os.ReadFile(stub)
		if errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, ".claude/skills/"+name+"/SKILL.md：缺 Claude 指针，Claude Code 读不到 .agents/skills")
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		if !strings.Contains(string(raw), want) {
			problems = append(problems, ".claude/skills/"+name+"/SKILL.md：没有指向 "+want)
		}
	}
	return problems, n, nil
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
