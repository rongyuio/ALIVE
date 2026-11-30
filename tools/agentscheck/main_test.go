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

// 出处表拆到另一份文件里之后，判据必须仍然成立——这就是集合化这一票的
// 全部要求：以前只认 AGENTS.md，拆完文档就验不到了。
func TestAppendixSplitAcrossFiles(t *testing.T) {
	root := t.TempDir()
	writeAB(t, root, "third_party/mygo/docs/ui/views.md",
		"# Views\n\nEach ui.Element value belongs to one build pass.\n")
	writeAB(t, root, "internal/theme/theme.go",
		"// Package theme 是全部视觉令牌的唯一来源\npackage theme\n")

	agents := `# AGENTS.md

构建值是临时的，不许进结构体字段。

## 出处

| 正文里的规矩 | 一手出处 |
|---|---|
| 构建值是临时的 | ` + "`third_party/mygo/docs/ui/views.md:3「Each ui.Element value belongs to one build pass.」`" + ` |
`
	rules := `# UI 规矩

视觉令牌只有一个来源。

## 出处

| 规矩 | 一手出处 |
|---|---|
| 视觉令牌只有一个来源 | ` + "`internal/theme/theme.go:1「Package theme 是全部视觉令牌的唯一来源」`" + ` |
`

	got := newChecker(root).checkAppendixSet([]doc{{"AGENTS.md", agents}, {"docs/conventions/ui.md", rules}})
	if len(got) != 0 {
		t.Fatalf("拆开后不该报：%v", got)
	}
}

// 反例：把一条左栏文字从正文里删掉，判据必须红。一条永不红的表检查
// 就是一份没人维护的旧菜单。
func TestAppendixLeftColumnGone(t *testing.T) {
	root := t.TempDir()
	writeAB(t, root, "third_party/mygo/docs/ui/views.md",
		"# Views\n\nEach ui.Element value belongs to one build pass.\n")

	agents := `# AGENTS.md

正文里没有那句话了。

## 出处

| 正文里的规矩 | 一手出处 |
|---|---|
| 构建值是临时的 | ` + "`third_party/mygo/docs/ui/views.md:3「Each ui.Element value belongs to one build pass.」`" + ` |
`
	got := newChecker(root).checkAppendixSet([]doc{{"AGENTS.md", agents}})
	if len(got) != 1 || !strings.Contains(got[0], "出处表的左栏在正文里找不到") {
		t.Fatalf("want 1 处「左栏找不到」，got %v", got)
	}
}

// 引用对不上也必须红：出处那一栏不是装饰，它要真的指到那几行。
func TestAppendixQuoteMismatch(t *testing.T) {
	root := t.TempDir()
	writeAB(t, root, "internal/theme/theme.go",
		"// Package theme 是全部视觉令牌的唯一来源\npackage theme\n")

	agents := `# AGENTS.md

视觉令牌只有一个来源。

## 出处

| 正文里的规矩 | 一手出处 |
|---|---|
| 视觉令牌只有一个来源 | ` + "`internal/theme/theme.go:1「这句话根本不在文件里」`" + ` |
`
	got := newChecker(root).checkAppendixSet([]doc{{"AGENTS.md", agents}})
	if len(got) != 1 || !strings.Contains(got[0], "出处对不上") {
		t.Fatalf("want 1 处「出处对不上」，got %v", got)
	}
}

// 集合里一份带表的文件都没有，是错——AGENTS.md 至少要有一份自己的表。
func TestAppendixMissingEverywhere(t *testing.T) {
	root := t.TempDir()
	got := newChecker(root).checkAppendixSet([]doc{{"a.md", "# 没有表\n"}})
	if len(got) != 1 || !strings.Contains(got[0], "找不到") {
		t.Fatalf("want 1 处「找不到」，got %v", got)
	}
}

func TestSplitList(t *testing.T) {
	got := splitList(" a.md, b.md ,, ")
	if len(got) != 2 || got[0] != "a.md" || got[1] != "b.md" {
		t.Fatalf("splitList 拆错了：%v", got)
	}
}
