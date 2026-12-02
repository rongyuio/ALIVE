package main

import "testing"

// firstLine 必须从每一段里都取得到 subject。
//
// git log --format=%B%x00 <范围> 的每段之间夹着一个换行，第二段起以 "\n" 开头；
// 按换行直接切会得到空串，于是除第一条以外的提交全被判成「缺 type」。单条
// （HEAD、钩子传的文件）碰不到这个形状，所以这组用例专门覆盖多段。
func TestFirstLineAcrossRangeChunks(t *testing.T) {
	cases := []struct{ name, msg, want string }{
		{"单条", "feat: 加一个分区\n\n正文", "feat: 加一个分区"},
		{"范围里的第二段", "\nfix: 修掉崩溃\n\n[skip ci]", "fix: 修掉崩溃"},
		{"CRLF", "\r\ndocs: 改文档\r\n", "docs: 改文档"},
		{"只有一行", "chore: 发版 0.2.6", "chore: 发版 0.2.6"},
	}
	for _, c := range cases {
		if got := firstLine(c.msg); got != c.want {
			t.Errorf("%s: firstLine(%q) = %q, want %q", c.name, c.msg, got, c.want)
		}
	}
}

// 自动生成的信息不归这里管，别把合并提交拦在 CI 上。
func TestCheckSkipsGeneratedMessages(t *testing.T) {
	for _, subject := range []string{"Merge branch 'main'", "Revert \"x\"", "fixup! feat: x", "squash! fix: y"} {
		if problems := check(subject, subject); len(problems) != 0 {
			t.Errorf("%q 被判成不合规矩：%v", subject, problems)
		}
	}
}
