package live

import "testing"

// base_url 与 extra 都有「带不带 ?」两种写法，四种组合都得接上分隔符。
// 漏掉「base 带 ?、extra 不带 ?」那一格，拼出来是 ...?expires=1expires=2，
// 签名参数整个作废——地址看着有，播不了。
func TestBiliJoinURLSeparatesQuery(t *testing.T) {
	cases := []struct {
		name  string
		base  string
		extra string
		want  string
	}{
		{"都不带问号", "/live/x.flv", "expires=1", "https://d1/live/x.flv?expires=1"},
		{"只 base 带问号", "/live/x.flv?expires=1", "len=2", "https://d1/live/x.flv?expires=1&len=2"},
		{"只 extra 带问号", "/live/x.flv", "?expires=1", "https://d1/live/x.flv?expires=1"},
		{"都带问号", "/live/x.flv?expires=1", "?len=2", "https://d1/live/x.flv?expires=1&len=2"},
		// 真实响应里 base_url 常常就停在 ? 上，这时不该再补一个分隔符。
		{"base 停在问号", "/live/x.flv?", "expires=1", "https://d1/live/x.flv?expires=1"},
	}
	for _, c := range cases {
		if got := biliJoinURL("https://d1", c.base, c.extra); got != c.want {
			t.Errorf("%s: biliJoinURL(%q, %q) = %q, want %q", c.name, c.base, c.extra, got, c.want)
		}
	}
}
