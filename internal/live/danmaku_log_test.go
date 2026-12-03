package live

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"alive/internal/diag"
)

// 这条判据守的是「弹幕断开能不能被看见」本身。
//
// 四个平台的断开原本是 debug 级，而 applog 默认 info：日志里永远没有它，
// 于是「偶发断开连不上」只能靠猜。字段形状也一起锁住——lived_ms 是分诊的
// 第一刀（连上几秒就断 vs 挂了两小时才断），丢了它这条日志只说明「断过」。
func TestDanmakuDropIsVisibleWithDiagnosisFields(t *testing.T) {
	var buf bytes.Buffer
	logger := zerolog.New(&buf)
	prev := diag.L()
	diag.SetLogger(&logger)
	t.Cleanup(func() { diag.SetLogger(prev) })

	danmakuDrop("bilibili|6154037", 3*time.Second, 2, 4*time.Second, errors.New("读取帧: EOF"))

	line := buf.Bytes()
	if i := bytes.LastIndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	var got map[string]any
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatalf("弹幕断开不是一行合法 JSON：%v\n%s", err, line)
	}

	want := map[string]any{
		diag.Event:   diag.EvDanmakuDrop,
		"level":      "info",
		diag.Room:    "bilibili|6154037",
		diag.Attempt: float64(2),
		diag.LivedMS: float64(3000),
		diag.RetryMS: float64(4000),
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v，期望 %v", k, got[k], v)
		}
	}
	errDict, ok := got[diag.ErrField].(map[string]any)
	if !ok {
		t.Fatalf("没有带上结构化错误：%v", got[diag.ErrField])
	}
	if text, _ := errDict[diag.ErrTextField].(string); text == "" {
		t.Error("错误原文丢了，下次再犯还是只能猜")
	}
}
