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
// 也没有「再加一个技能根」的设置。.claude/skills/<name>/SKILL.md 是派生产物，
// 逐字节复制自 .agents；本工具重新生成再比对，`-write` 写出来（make install-skills）。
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

	skillProblems, skills, err := checkClaudeSkills(*root, *write)
	if err != nil {
		fail(err)
	}
	problems = append(problems, skillProblems...)

	if len(problems) > 0 {
		fmt.Printf("%d 处不通过：\n", len(problems))
		for _, p := range problems {
			fmt.Println("  -", p)
		}
		fmt.Println("\n技能与 CLI 不一致，或缺 .claude 副本：跑 `make install-skills`" +
			"（更新 .agents/skills，并按它重新生成 .claude/skills）。" +
			"判据在 tools/skillscheck——别在别处另写一份。")
		os.Exit(1)
	}
	if *write {
		fmt.Printf("已按 .agents/skills 生成 %d 份 .claude 副本\n", skills)
	}
	fmt.Printf("skills-check ok：%d 个技能文件与钉住的 MyGo 逐字节一致，%d 份 .claude 副本与 .agents 逐字节一致\n", files, skills)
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

// claudeSkills 读出 .agents/skills 下每份技能应有的 .claude 副本内容。
// source 只有 .agents 一份；.claude/skills 是生成目录，逐字节复制。
func claudeSkills(root string) (map[string][]byte, error) {
	agents := filepath.Join(root, ".agents", "skills")
	entries, err := os.ReadDir(agents)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string][]byte{}, nil
	}
	if err != nil {
		return nil, err
	}
	skills := map[string][]byte{}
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
		skills[name] = src
	}
	return skills, nil
}

// checkClaudeSkills 把 .claude/skills 当派生产物验：它是 .agents/skills 的逐字节
// 副本，缺一份、内容不一致、多出一份没有 source 的技能，都算红。write 为真时写出来。
//
// Claude Code 只从 .claude/skills 发现项目技能，读不到 .agents/skills；它也没有
// 「再加一个技能根」的设置。副本由 make install-skills 从 .agents 重新生成，
// 所以正文仍然只有那一份 source，漂了会被这里逐字节抓住。
func checkClaudeSkills(root string, write bool) ([]string, int, error) {
	skills, err := claudeSkills(root)
	if err != nil {
		return nil, 0, err
	}
	claude := filepath.Join(root, ".claude", "skills")

	var problems []string
	for name, want := range skills {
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
			problems = append(problems, ".claude/skills/"+name+"/SKILL.md：缺 .claude 副本，跑 make install-skills 生成")
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		if !bytes.Equal(got, want) {
			problems = append(problems, ".claude/skills/"+name+"/SKILL.md：与 .agents/skills/"+name+"/SKILL.md 不一致，跑 make install-skills 重新生成")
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
		if _, ok := skills[name]; !ok {
			problems = append(problems, ".claude/skills/"+name+"：没有对应的 .agents 技能；这个目录是生成的，不手写")
		}
	}

	sort.Strings(problems)
	return problems, len(skills), nil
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
