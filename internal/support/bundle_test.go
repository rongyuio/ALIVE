package support

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// 支持包按主日志覆盖运行范围，其余产物按 run 归队。hang 和 cpu profile 的名字
// 在 run 后面还带一段 <stamp>，归队时要按已知的 run 摘出来——不摘的话它们各自
// 成组、永远配不上主日志，也就永远进不了包（面板上却写着"和诊断包在同一目录"）。
func TestCollectGroupsRunPrefixedArtifacts(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name string, at time.Time) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	// 两次运行，run 互为前缀：只留最近一次时，长的那次不能被短的那次抢走。
	older := "20261210-210947-2"
	newer := "20261210-210947-21"
	write("alive-"+newer+".log", now)
	write("cpu-"+newer+"-211500.pprof", now)
	write("hang-"+newer+"-211520.log", now)
	write("hang-"+newer+"-211520.dmp", now)
	write("trace-"+newer+".out", now)
	write("alive-"+older+".log", now.Add(-time.Hour))
	write("cpu-"+older+"-200000.pprof", now.Add(-time.Hour))
	// 旧命名：前缀与后缀之间只有时间戳，没有 run 段，认不出来就进不了包。
	write("cpu-20261210-200000.pprof", now.Add(-2*time.Hour))
	write("bundle-1.zip", now) // Local：不进包
	write("notes.txt", now)    // 不是我们的产物

	got, err := collect(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range got {
		names = append(names, filepath.Base(p))
	}
	want := []string{
		"alive-" + newer + ".log",
		"cpu-" + newer + "-211500.pprof",
		"hang-" + newer + "-211520.dmp",
		"hang-" + newer + "-211520.log",
		"trace-" + newer + ".out",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("进包的产物不对\n得到 %v\n想要 %v", names, want)
	}
}

// TestBundleWritesReadableArchive 盯着收尾：zip 的中央目录只在 zw.Close 里写，
// 漏掉它的时候文件头照样齐、面板照样列出一份产物，只有解压工具会报错。
func TestBundleWritesReadableArchive(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "alive-20261210-210947-2.log"), []byte("boot\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "bundle-out.zip")
	if _, err := Bundle(Options{Out: out, LogDir: dir}); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(out)
	if err != nil {
		t.Fatalf("打出来的包解不开: %v", err)
	}
	defer func() { _ = r.Close() }()
	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	want := []string{"alive-20261210-210947-2.log", "manifest.txt", "meta.json"}
	if !slices.Equal(names, want) {
		t.Fatalf("包里的条目不对\n得到 %v\n想要 %v", names, want)
	}
}
