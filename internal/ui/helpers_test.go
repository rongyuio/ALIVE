package ui

import (
	"os"
	"strings"
	"testing"

	"alive/internal/theme"
)

// applyPalette 换配色，并在用例结束时**恢复到换之前那一份**。
//
// 原先三处测试写的是 `theme.Apply("tech-day")` + `t.Cleanup(func(){ theme.Apply("tech-day") })`：
// cleanup 把同一份配色又按了一遍，等于没恢复。默认是 inkwhite-night，这些用例
// 跑过之后后面的测试就活在那个配色里了——mygo AGENTS：「what one leaves behind
// fails it, not the tests after it」。theme.Apply("") 是回到默认，但那样会把
// 上一个用例挑的配色也抹掉，所以记下 ID 再放回去。
func applyPalette(t *testing.T, id string) {
	t.Helper()
	prev := theme.Current().ID
	theme.Apply(id)
	t.Cleanup(func() { theme.Apply(prev) })
}

// funcBody 取某个函数在源码里的正文（到下一个顶层 func 为止）。
func funcBody(t *testing.T, file, signature string) string {
	t.Helper()
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("读不到 %s：%v", file, err)
	}
	text := string(src)
	i := strings.Index(text, signature)
	if i < 0 {
		t.Fatalf("%s 里找不到 %q", file, signature)
	}
	body := text[i:]
	if j := strings.Index(body, "\nfunc "); j > 0 {
		body = body[:j]
	}
	return body
}
