package applog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 轮转失败之后不能每写一行就重试一次。
//
// 改名失败（备份位置被别的东西占住——杀软、查看器，都是现实里发生过的）时
// 文件还是原来那份、大小也早过了上限。记账要是照实写回文件大小，下一行又满足
// 轮转条件，于是每一行都跑一次 Sync+Close+Rename。判据看的是「障碍挪开之后，
// 下一行有没有把文件轮出去」：轮出去就说明它又在重试。
func TestFailedRotationIsNotRetriedEveryWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "alive-run.log")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(strings.Repeat("x", 64)); err != nil {
		t.Fatal(err)
	}
	r := newRotator(f, path, 32)
	defer r.close()

	// 备份位置被一个目录占住，改名必然失败。
	backup := filepath.Join(dir, "alive-run.1.log")
	if err := os.Mkdir(backup, 0o755); err != nil {
		t.Fatal(err)
	}
	r.write([]byte("第一行\n"))
	if err := os.Remove(backup); err != nil {
		t.Fatal(err)
	}
	r.write([]byte("第二行\n"))

	if _, err := os.Stat(backup); err == nil {
		t.Fatal("轮转失败之后每一行都在重试轮转：第二行又把文件轮出去了")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// 失败不等于丢行：两行都得落在原来那份里。
	for _, want := range []string{"第一行", "第二行"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("%q 没落盘，轮转失败把行吞了: %q", want, data)
		}
	}
}
