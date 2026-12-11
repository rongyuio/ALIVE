package live

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 解不出 JSON 的响应要分类，不能一律算风控。
//
// 旧代码把每一个 json.Unmarshal 失败都盖上 ErrBlocked，上层 wrapUpstream
// 见到它就 block()：一张维护页、一段被 8MB LimitReader 截断的响应，都能让
// 整个平台冷却一分钟。判据只能看响应本身：空的 200 正文和验证页是上游拒了
// 我们（types.go:286「403/412/验证码/空响应」），截断是自家的 LimitReader
// 截的，其余都只是「不是我们要的 JSON」。
func TestGetJSONClassifiesParseFailureByBody(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		block bool
	}{
		{"验证页", `<!DOCTYPE html><html><head><title>验证中心</title></head></html>`, true},
		{"标题带 Captcha 的验证页", `<html><head><script src="/static/Captcha.js"></script></head></html>`, true},
		{"维护页", `<!DOCTYPE html><html><head><title>系统维护中</title></head></html>`, false},
		{"空响应", "", true},
		{"不是 JSON 的正文", "ok", false},
		{"只有空白的正文", " \r\n", true},
		{"被截断的响应", strings.Repeat(" ", httpMaxBody), false},
		// 能解成 JSON 就是 JSON：解不进结构体是上游换了字段，不是风控——哪怕
		// 正文里就有「验证」两个字（房间标题里常见）。
		{"形状不对的 JSON", `[{"title":"验证中心"}]`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(c.body))
			}))
			defer ts.Close()

			client := newAPIClient(Douyu, "https://www.douyu.com/")
			var out map[string]any
			err := client.getJSON(context.Background(), "房间列表", ts.URL, &out, nil)
			if err == nil {
				t.Fatal("响应解不出 JSON，应该报错")
			}
			if got := IsBlocked(err); got != c.block {
				t.Fatalf("blocked = %v，应为 %v：%v", got, c.block, err)
			}
		})
	}
}
