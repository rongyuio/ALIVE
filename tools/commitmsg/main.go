// Command commitmsg 判提交信息：`type: 中文描述`，且不带 [skip ci]。
//
// 判据只有这一份：`.githooks/commit-msg` 把待提交的那份文件交给它，CI 与
// `make check` 交给它一个版本范围。以前钩子是 sh、CI 是内联 pwsh，各写一套
// 正则与跳过规则——加一个 type 就能分叉，而两处注释都说「同一组格式判据」。
//
// 用法：
//
//	go run ./tools/commitmsg -msg <file>        # git 钩子传 $1
//	go run ./tools/commitmsg -range origin/main..HEAD
//	go run ./tools/commitmsg                   # 只看 HEAD
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// types 是允许的提交类型。加一个就加在这里，两边自动一致。
var types = []string{"feat", "fix", "docs", "refactor", "test", "chore"}

// autoPrefixes 是自动生成的信息：合并、回滚、fixup/squash 不归这里管。
var autoPrefixes = []string{"Merge ", "Revert ", "fixup! ", "squash! "}

func main() {
	msgFile := flag.String("msg", "", "单个提交信息文件（git 钩子传 $1）")
	rangeSpec := flag.String("range", "", "git 版本范围，如 origin/main..HEAD；省略则只看 HEAD")
	flag.Parse()

	msgs, err := messages(*msgFile, *rangeSpec)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bad := 0
	for _, m := range msgs {
		subject := firstLine(m)
		problems := check(m, subject)
		if len(problems) == 0 {
			continue
		}
		for _, p := range problems {
			fmt.Fprintf(os.Stderr, "%s\n  -> %s\n", subject, p)
			bad++
		}
	}
	if bad > 0 {
		fmt.Fprintf(os.Stderr, "提交信息不合规矩（%d 处）：格式是 `type: 中文描述`，type 是 %s 之一。\n",
			bad, strings.Join(types, " / "))
		os.Exit(1)
	}
}

// check 返回一条提交信息的全部问题。
//
// 中文只在 subject 上判：描述就在那一行，正文里写英文不该让一条「feat: add x」
// 过关。CI 一直这么判，钩子那边改成同一档。
func check(msg, subject string) []string {
	for _, p := range autoPrefixes {
		if strings.HasPrefix(subject, p) {
			return nil
		}
	}
	var out []string
	if strings.Contains(msg, "[skip ci]") {
		out = append(out, "不许写 [skip ci]：要跳过 CI 就先说清为什么，而不是把检查关掉")
	}
	ok := false
	for _, t := range types {
		if strings.HasPrefix(subject, t+": ") {
			ok = true
			break
		}
	}
	if !ok {
		out = append(out, "要写成 `type: 中文描述`，type 是 feat / fix / docs / refactor / test / chore 之一")
	}
	if !hasNonASCII(subject) {
		out = append(out, "描述要写中文，别只写英文")
	}
	return out
}

func hasNonASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return true
		}
	}
	return false
}

// firstLine 取一条提交信息的第一行。
//
// 先剥掉开头的空白：`git log --format=%B%x00 <范围>` 的每段之间还夹着一个换行，
// 第二段起是 "\n" 开头，直接按换行切会得到空串——第一条以外的提交都被判成「缺
// type」，而单条（HEAD 或钩子传的文件）永远碰不到这种形状。
func firstLine(msg string) string {
	msg = strings.TrimLeft(msg, " \t\r\n")
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		return strings.TrimSpace(msg[:i])
	}
	return strings.TrimSpace(msg)
}

// messages 取要判的提交信息：给了文件就读文件，给了范围就问 git，否则只看 HEAD。
func messages(msgFile, rangeSpec string) ([]string, error) {
	if msgFile != "" {
		raw, err := os.ReadFile(msgFile)
		if err != nil {
			return nil, err
		}
		return []string{string(raw)}, nil
	}
	args := []string{"log", "--format=%B%x00"}
	if rangeSpec != "" {
		args = append(args, rangeSpec)
	} else {
		args = append(args, "-1", "HEAD")
	}
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("commitmsg: git log 失败: %w", err)
	}
	var msgs []string
	for _, chunk := range strings.Split(string(out), "\x00") {
		if strings.TrimSpace(chunk) == "" {
			continue
		}
		msgs = append(msgs, chunk)
	}
	return msgs, nil
}
