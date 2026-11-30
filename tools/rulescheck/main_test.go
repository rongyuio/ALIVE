package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeFile 在 root 下造一个文件，父目录按需创建。
func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 反例：internal/live 反向 import internal/ui，判据必须真的红。
// 一条从不匹配的判据会静默绿，比没有判据更糟——所以每条判据都要有这一半。
func TestReverseDepRed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example/app\n\ngo 1.25\n")
	writeFile(t, root, "internal/ui/ui.go", "package ui\n")
	writeFile(t, root, "internal/live/live.go", `package live

import _ "example/app/internal/ui"
`)

	got, err := checkReverseDep(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 finding, got %d: %v", len(got), got)
	}
	if got[0].Rule != "reverse-dep" {
		t.Errorf("rule = %q, want reverse-dep", got[0].Rule)
	}
	if got[0].File != "internal/live/live.go" {
		t.Errorf("file = %q, want internal/live/live.go", got[0].File)
	}
	if got[0].Line != 3 {
		t.Errorf("line = %d, want 3（指向 import 那一行，不是文件头）", got[0].Line)
	}
}

// 正例：ui 依赖 live 是允许的方向（main.go → internal/ui → 其余），
// 一条把正向依赖也报出来的判据会把所有人都逼去加例外。
func TestReverseDepGreen(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example/app\n\ngo 1.25\n")
	writeFile(t, root, "internal/live/live.go", "package live\n")
	writeFile(t, root, "internal/ui/ui.go", `package ui

import _ "example/app/internal/live"
`)
	writeFile(t, root, "main.go", `package main

import _ "example/app/internal/ui"
`)

	got, err := checkReverseDep(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("want 0 findings, got %d: %v", len(got), got)
	}
}

// 判据名与它的说明必须对得上，否则 -list 会骗人。
func TestRulesHaveNameAndDoc(t *testing.T) {
	for _, r := range rules {
		if r.name == "" || r.doc == "" || r.run == nil {
			t.Errorf("rule 缺名字、说明或实现：%+v", r)
		}
	}
}
