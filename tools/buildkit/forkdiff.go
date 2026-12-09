// fork-diff：本地 fork 与上游钉住版本的差异。事实由命令算，不手写进文档——
// 手抄的文件数与行数没有一次活到下一次补丁。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func forkDiffCmd(args []string) error {
	ver, err := output("go", "list", "-m", "-f", "{{.Version}}", "github.com/egoist/mygo")
	if err != nil {
		return fmt.Errorf("读不到钉住的版本：%w", err)
	}
	cache, err := output("go", "env", "GOMODCACHE")
	if err != nil {
		return err
	}
	up := filepath.Join(cache, "github.com", "egoist", "mygo@"+ver)
	if _, err := os.Stat(up); err != nil {
		return fmt.Errorf("模块缓存里没有 %s，先 go mod download：%w", up, err)
	}

	fmt.Printf("上游：%s\n\n", up)
	status := diffNoIndex(up, "--name-status")
	fmt.Print(status)

	count := map[byte]int{}
	for _, l := range strings.Split(status, "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] != "" {
			count[f[0][0]]++
		}
	}
	fmt.Printf("\n改动 %d、新增 %d、删除 %d\n\n", count['M'], count['A'], count['D'])
	fmt.Print(diffNoIndex(up, "--stat"))
	return nil
}

// diffNoIndex 的退出码 1 表示「有差异」，不是失败。
func diffNoIndex(up string, extra ...string) string {
	args := append([]string{"diff", "--no-index"}, extra...)
	args = append(args, "--", up, filepath.Join("third_party", "mygo"))
	b, _ := exec.Command("git", args...).CombinedOutput()
	return tidy(string(b), up)
}

// tidy 把 git 打出来的绝对路径和引号收掉：这一栏给人看的是仓库内的相对路径。
func tidy(out, up string) string {
	out = strings.ReplaceAll(out, `\\`, `\`)
	for _, sep := range []string{"/", `\`} {
		out = strings.ReplaceAll(out, `"`+up+sep, "")
		out = strings.ReplaceAll(out, up+sep, "")
	}
	out = strings.ReplaceAll(out, `"`, "")
	return strings.ReplaceAll(out, `\`, "/")
}

func output(name string, args ...string) (string, error) {
	b, err := exec.Command(name, args...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}
