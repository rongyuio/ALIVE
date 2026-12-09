// 改动范围决定重门跑不跑：-race 要重编一遍，打包要真出安装器，两步都是几十秒。
// 只改 Markdown 时它们证明不了任何东西——没有 Go 代码动。
//
// 判据仍然只有一条 `make check`：省掉的不是判据，是与这次改动无关的那两步。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// changedPaths 收集这次交付相对 main 的改动：已提交的、未暂存的、还没进 git
// 的都算。工作区脏着跑 check 的人不该被当成「只改了文档」。
func changedPaths() ([]string, error) {
	base, err := mergeBase()
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, args := range [][]string{
		{"diff", "--name-only", base + "..HEAD"},
		{"diff", "--name-only", "HEAD"},
		{"ls-files", "--others", "--exclude-standard"},
	} {
		b, err := exec.Command("git", args...).Output()
		if err != nil {
			return nil, err
		}
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				out[l] = true
			}
		}
	}
	paths := make([]string, 0, len(out))
	for p := range out {
		paths = append(paths, p)
	}
	return paths, nil
}

// mergeBase 找与 main 的分叉点；origin/main 优先（本地分支通常比它新）。
func mergeBase() (string, error) {
	var firstErr error
	for _, ref := range []string{"origin/main", "main"} {
		b, err := exec.Command("git", "merge-base", "HEAD", ref).Output()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if s := strings.TrimSpace(string(b)); s != "" {
			return s, nil
		}
	}
	return "", fmt.Errorf("找不到与 main 的合并基点：%v", firstErr)
}

// allDocs：改动全是 Markdown。空集不算——判不出范围就按代码算。
func allDocs(paths []string) bool {
	if len(paths) == 0 {
		return false
	}
	for _, p := range paths {
		if !strings.HasSuffix(p, ".md") {
			return false
		}
	}
	return true
}

// whenCodeCmd 跑 `--` 后面的命令，除非这次交付只动了 Markdown。
// 判不出来（没有 git、没有 main）时照常跑：重门多跑一次，好过漏跑。
func whenCodeCmd(args []string) error {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return fmt.Errorf("when-code: 缺少要跑的命令")
	}
	paths, err := changedPaths()
	if err == nil && allDocs(paths) {
		fmt.Printf("只改了 %d 份 Markdown，跳过：%s\n", len(paths), strings.Join(args, " "))
		return nil
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
