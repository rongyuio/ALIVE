package live

import (
	"context"
	"testing"

	biblib "github.com/rongyuio/bilibili"
	bilibiliLive "github.com/rongyuio/bilibili/live"
)

// data 为 null 的响应让库返回 (nil, nil)。弹幕会话跑在调用方的 goroutine 上，
// 这里少一个 nil 判断就是整个进程被 nil 解引用带走，而表现只是「上游少给了一份
// 数据」。判据是它变成错误（会话按退避重连），不是 panic。
func TestBiliDanmuInfoNilEnvelopeIsError(t *testing.T) {
	p := &bilibiliProvider{api: biblib.New(), lim: newLimiter("bilibili", 1, 0)}
	old := biliDanmuInfoCall
	biliDanmuInfoCall = func(context.Context, *bilibiliLive.Client, int64) (*bilibiliLive.GetDanmuInfoResult, error) {
		return nil, nil
	}
	t.Cleanup(func() { biliDanmuInfoCall = old })

	if _, _, err := p.biliDanmuInfo(context.Background(), 6154037); err == nil {
		t.Fatal("data 为 null 的响应被当成成功返回")
	}
}
