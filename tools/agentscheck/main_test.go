package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAB(t *testing.T, root, rel, body string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newChecker(root string) *checker {
	return &checker{root: root, mygo: filepath.Join(root, "third_party", "mygo")}
}

// help 是自述：Makefile 里有、help 里没有的目标必须红，否则菜单迟早过期。
func TestMakeTargetNotInHelp(t *testing.T) {
	root := t.TempDir()
	writeAB(t, root, "Makefile", `define HELP_TEXT
用法：make <target>

alpha               列出来的目标
endef

alpha:
	@true

beta:
	@true
`)
	got := newChecker(root).checkMakeTargets()
	if len(got) != 1 || !strings.Contains(got[0], "没进 help") {
		t.Fatalf("want 1 处「没进 help」，got %v", got)
	}
}

// 反例：doc/ 下多了一份文档、导航没加——它不会被任何读者找到。
func TestDocCoverageRed(t *testing.T) {
	root := t.TempDir()
	writeAB(t, root, "AGENTS.md", "# AGENTS\n\n| 读 | `doc/a.md` |\n")
	writeAB(t, root, "doc/a.md", "a\n")
	writeAB(t, root, "doc/b.md", "b\n")
	got := newChecker(root).checkDocCoverage()
	if len(got) != 1 || !strings.Contains(got[0], "doc/b.md") {
		t.Fatalf("want 1 处（doc/b.md 没进导航）, got %v", got)
	}
}

// 正例：都进了导航，静默。
func TestDocCoverageGreen(t *testing.T) {
	root := t.TempDir()
	writeAB(t, root, "AGENTS.md", "# AGENTS\n\n| 读 | `doc/a.md` |\n| 读 | `doc/b.md` |\n")
	writeAB(t, root, "doc/a.md", "a\n")
	writeAB(t, root, "doc/b.md", "b\n")
	got := newChecker(root).checkDocCoverage()
	if len(got) != 0 {
		t.Fatalf("不该报：%v", got)
	}
}

// 反例：workflow 自己抄 step、不调 make check，判据必须红。
func TestCIRunsCheckRed(t *testing.T) {
	root := t.TempDir()
	writeAB(t, root, ".github/workflows/check.yml", "steps:\n  - run: go test ./...\n")
	got := newChecker(root).checkCIRunsCheck()
	if len(got) != 1 || !strings.Contains(got[0], "make check") {
		t.Fatalf("want 1 处，got %v", got)
	}
}

// 正例：workflow 调的是 make check。
func TestCIRunsCheckGreen(t *testing.T) {
	root := t.TempDir()
	writeAB(t, root, ".github/workflows/check.yml", "steps:\n  - run: make check\n")
	got := newChecker(root).checkCIRunsCheck()
	if len(got) != 0 {
		t.Fatalf("不该报：%v", got)
	}
}

func TestSplitList(t *testing.T) {
	got := splitList(" a.md, b.md ,, ")
	if len(got) != 2 || got[0] != "a.md" || got[1] != "b.md" {
		t.Fatalf("splitList 拆错了：%v", got)
	}
}
