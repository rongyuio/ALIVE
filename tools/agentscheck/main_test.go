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

func TestSplitList(t *testing.T) {
	got := splitList(" a.md, b.md ,, ")
	if len(got) != 2 || got[0] != "a.md" || got[1] != "b.md" {
		t.Fatalf("splitList 拆错了：%v", got)
	}
}
