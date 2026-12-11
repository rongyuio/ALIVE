package applog

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 正在写的这一次运行，它名下的文件一个都不能进删除集。
//
// hang-<run>-<stamp>.log 里夹着 run 的那一段还多带一段 stamp，照着 ArtifactOf
// 返回的原文去比 run 永远不相等，本次运行的 hang 文件就自成一组、按旧证据清掉
// ——而它正是「卡住了」这件事唯一留下的现场，prune 存在的理由就是保住它。
func TestPruneKeepsCurrentRunArtifacts(t *testing.T) {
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
	current := "20261212-101010-2222-1"
	older := "20261212-090000-2223-1"
	oldest := "20261212-080000-2224-1"
	currentPath := filepath.Join(dir, "alive-"+current+".log")

	write("alive-"+oldest+".log", now.Add(-3*time.Hour))
	write("alive-"+older+".log", now.Add(-time.Hour))
	// 本次运行的文件，时间故意做成最旧的一份：活下来只能因为「这是当前这次」。
	write("alive-"+current+".log", now.Add(-3*time.Hour))
	write("hang-"+current+"-103000.log", now.Add(-4*time.Hour))
	// 上一次运行的卡死现场，比上面那份新——按次数封顶时先出局的是谁由这里定。
	write("hang-"+older+"-091500.log", now.Add(-30*time.Minute))

	prune(dir, 0, 1, currentPath)

	for _, name := range []string{
		"alive-" + current + ".log",
		"hang-" + current + "-103000.log",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s 是这次运行正在写的现场，被清掉了: %v", name, err)
		}
	}
	// 旧的那份必须真被清掉，否则这条判据什么都没验到。
	if _, err := os.Stat(filepath.Join(dir, "alive-"+oldest+".log")); err == nil {
		t.Fatal("旧日志没被清理，prune 根本没跑")
	}
}
