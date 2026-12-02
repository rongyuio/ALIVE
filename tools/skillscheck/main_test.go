package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, root, rel, body string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 一份 bundle、一份装好的：逐字节相同就该绿。这条先立住，下面几条反例才有意义。
func TestCompareIdentical(t *testing.T) {
	bundle, installed := t.TempDir(), t.TempDir()
	for _, root := range []string{bundle, installed} {
		writeSkill(t, root, "mygo-maintenance/SKILL.md", "name: mygo-maintenance\n")
		writeSkill(t, root, "mygo-maintenance/agents/openai.yaml", "interface: {}\n")
	}
	problems, files, err := compare(bundle, installed)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 || files != 2 {
		t.Fatalf("want 0 处问题、2 个文件，got %v / %d", problems, files)
	}
}

// 升了一次 MyGo、忘了装技能：上游改一句正文，这里必须红。这就是这一票要挡的
// 那次真实事故（v0.11.1 改了 mygo-native-modules 的 Kotlin 一句）。
func TestCompareDriftedFile(t *testing.T) {
	bundle, installed := t.TempDir(), t.TempDir()
	writeSkill(t, bundle, "mygo-native-modules/SKILL.md", "an NSView, a UIView or an android.view.View\n")
	writeSkill(t, installed, "mygo-native-modules/SKILL.md", "an NSView (Swift only)\n")
	problems, _, err := compare(bundle, installed)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "内容与钉住的 CLI 写出来的不一样") {
		t.Fatalf("want 1 处「内容不一样」，got %v", problems)
	}
}

// 整份技能漏装也一样红：不是「内容不同」，是「根本没这个文件」。
func TestCompareMissingFile(t *testing.T) {
	bundle, installed := t.TempDir(), t.TempDir()
	writeSkill(t, bundle, "mygo-maintenance/SKILL.md", "x\n")
	writeSkill(t, installed, "mygo-maintenance/agents/openai.yaml", "interface: {}\n")
	problems, _, err := compare(bundle, installed)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "缺这个文件") {
		t.Fatalf("want 1 处「缺这个文件」，got %v", problems)
	}
}

// 上游改名或删掉的技能不会被 install-skills 带走（它只覆盖自己发的文件）：
// 留着就是一份没人管的旧规矩，也要红。
func TestCompareStaleSkill(t *testing.T) {
	bundle, installed := t.TempDir(), t.TempDir()
	writeSkill(t, bundle, "mygo-maintenance/SKILL.md", "x\n")
	writeSkill(t, installed, "mygo-maintenance/SKILL.md", "x\n")
	writeSkill(t, installed, "mygo-native-modules/SKILL.md", "旧名字\n")
	problems, _, err := compare(bundle, installed)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "已经不发这份技能了") {
		t.Fatalf("want 1 处「已经不发」，got %v", problems)
	}
}

// 本仓库自己写的技能不归这条管：install-skills 不碰它，判据也不许替它立规矩。
func TestCompareIgnoresOwnSkill(t *testing.T) {
	bundle, installed := t.TempDir(), t.TempDir()
	writeSkill(t, bundle, "mygo-maintenance/SKILL.md", "x\n")
	writeSkill(t, installed, "mygo-maintenance/SKILL.md", "x\n")
	writeSkill(t, installed, "alive-release/SKILL.md", "本仓库自己的\n")
	problems, _, err := compare(bundle, installed)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("自己写的技能不该被管：%v", problems)
	}
}

// MyGo 文档要求项目自己放的存根（mygo-automation）不是「上游已删」，不该红。
func TestCompareAllowsHandAuthoredStub(t *testing.T) {
	bundle, installed := t.TempDir(), t.TempDir()
	writeSkill(t, bundle, "mygo-maintenance/SKILL.md", "x\n")
	writeSkill(t, installed, "mygo-maintenance/SKILL.md", "x\n")
	writeSkill(t, installed, "mygo-automation/SKILL.md", "discovery stub\n")
	problems, _, err := compare(bundle, installed)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("mygo-automation 存根不该被管：%v", problems)
	}
}

// .claude 指针由 .agents 生成：缺、漂、指向已删技能，三种都红。
func TestCheckClaudeStubs(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, ".agents/skills/mygo-maintenance/SKILL.md",
		"---\nname: mygo-maintenance\ndescription: Keep MyGo UI sound.\n---\n\n# Rules\n")
	writeSkill(t, root, ".agents/skills/mygo-automation/SKILL.md",
		"---\nname: mygo-automation\ndescription: Drive the app.\n---\n\n# Guide\n")

	problems, n, err := checkClaudeStubs(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || len(problems) != 2 {
		t.Fatalf("want 2 份技能、2 处缺指针，got %d / %v", n, problems)
	}

	problems, n, err = checkClaudeStubs(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || len(problems) != 0 {
		t.Fatalf("生成后还红：%d / %v", n, problems)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".claude/skills/mygo-maintenance/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if !strings.Contains(got, "description: Keep MyGo UI sound.") ||
		!strings.Contains(got, ".agents/skills/mygo-maintenance/SKILL.md") {
		t.Fatalf("指针没搬 frontmatter 或没写路径：%q", got)
	}
	if strings.Contains(got, "# Rules") {
		t.Fatalf("正文被复制了：%q", got)
	}

	writeSkill(t, root, ".claude/skills/mygo-automation/SKILL.md", "stale\n")
	problems, n, err = checkClaudeStubs(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || len(problems) != 1 || !strings.Contains(problems[0], "不一致") {
		t.Fatalf("want 1 处不一致，got %d / %v", n, problems)
	}

	writeSkill(t, root, ".claude/skills/gone/SKILL.md", claudeStubMarker+"gone/SKILL.md`\n")
	problems, _, err = checkClaudeStubs(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 2 {
		t.Fatalf("want 1 处不一致 + 1 处指向已删技能，got %v", problems)
	}
}
