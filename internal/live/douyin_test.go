package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dop251/goja"
)

// 超时定时器和 fn 的返回会撞在一起。旧实现只在「拿到的确实是 InterruptedError」
// 时才清标记，撞输的那一次会把标记留在共享的 VM 上，下一个房间的签名刚进去就被
// 打断。这里让定时器先响、fn 再正常返回，然后问同一个 VM 还能不能跑。
func TestDouyinRunGuardedClearsInterruptWhenTimerWins(t *testing.T) {
	old := douyinSignTimeout
	douyinSignTimeout = time.Millisecond
	t.Cleanup(func() { douyinSignTimeout = old })

	vm := douyinNewSignVM()
	if _, err := douyinRunGuarded(vm, func() (goja.Value, error) {
		// 定时器就在这段里响；fn 不看结果，正常返回。
		// 这里不是判据依赖时间，是要让「定时器先响、fn 后返回」这个顺序成立。
		<-time.After(50 * time.Millisecond)
		return vm.ToValue("ok"), nil
	}); err != nil {
		t.Fatalf("第一次调用不该失败: %v", err)
	}

	// 第二段是验证 VM 恢复，不是再测超时；1ms 的兜底会让慢 runner 上的
	// RunString 被自己的定时器打断，看起来像上一段残留了标记。
	douyinSignTimeout = old
	v, err := douyinRunGuarded(vm, func() (goja.Value, error) {
		return vm.RunString("1+1")
	})
	if err != nil {
		t.Fatalf("上一次的 interrupt 标记留在共享 VM 上了: %v", err)
	}
	if got := v.ToInteger(); got != 2 {
		t.Fatalf("VM 没能恢复: %v", v)
	}
}

// 抖音的「搜索」是「按房间号查房间」，所以「没搜到」和「这次请求失败了」必须
// 分得开：一次超时或取消被吞成空列表，界面只会说「没有结果」，用户就会对着
// 一句谎话反复重试。这里用已经取消的 ctx 触发真实失败路径，不打上游。
func TestDouyinSearchKeepsRealFailures(t *testing.T) {
	p := newDouyin()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	rooms, err := p.Search(ctx, "123456789")
	if err == nil {
		t.Fatalf("取消被吞成了空结果：%v", rooms)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("错误应原样上抛，实际 %T: %v", err, err)
	}
}

// 上游明确说「没有这个房间」才是空的命中列表；别的业务错误不能被它冒充。
func TestDouyinMissingRoomIsNotAFailure(t *testing.T) {
	_, err := douyinParseReflow(douyinReflowResponse{StatusCode: douyinReflowInvalidRoom})
	if !errors.Is(err, douyinNoRoom) {
		t.Fatalf("10011 应归为「没有这个房间」，实际 %v", err)
	}

	_, err = douyinParseReflow(douyinReflowResponse{StatusCode: 2483, StatusMsg: "请先登录"})
	if err == nil {
		t.Fatal("业务错误被吞了")
	}
	if errors.Is(err, douyinNoRoom) {
		t.Fatalf("业务错误被当成了查无此房：%v", err)
	}
}

// douyinStreamRoomForTest 用 JSON 搭一个房间对象：stream_data 藏在
// live_core_sdk_data.pull_data 的字符串里，手搓结构体比上游还难读。
func douyinStreamRoomForTest(t *testing.T, flv, hls map[string]string, streamData map[string]any) *douyinStreamRoom {
	t.Helper()
	su := map[string]any{}
	if flv != nil {
		su["flv_pull_url"] = flv
	}
	if hls != nil {
		su["hls_pull_url_map"] = hls
	}
	if streamData != nil {
		raw, err := json.Marshal(streamData)
		if err != nil {
			t.Fatalf("stream_data 夹具编码失败: %v", err)
		}
		su["live_core_sdk_data"] = map[string]any{
			"pull_data": map[string]any{"stream_data": string(raw)},
		}
	}

	raw, err := json.Marshal(map[string]any{"stream_url": su})
	if err != nil {
		t.Fatalf("房间夹具编码失败: %v", err)
	}
	var room douyinStreamRoom
	if err := json.Unmarshal(raw, &room); err != nil {
		t.Fatalf("房间夹具解析失败: %v", err)
	}
	return &room
}

// douyinQualityOf 取指定档位。
func douyinQualityOf(quals []douyinQuality, key string) (douyinQuality, bool) {
	for _, q := range quals {
		if q.Key == key {
			return q, true
		}
	}
	return douyinQuality{}, false
}

// stream_data 给了某一档、flv_pull_url 给了同一档的直连地址时，那个地址不能
// 丢：FLV 边走边播，退回 HLS 要多等一层分片。编码仍以 stream_data 为准。
func TestDouyinPickQualitiesKeepsFlvForStreamDataTier(t *testing.T) {
	room := douyinStreamRoomForTest(t,
		map[string]string{"FULL_HD1": "https://cdn.test/stream-1_uhd.flv"},
		nil,
		map[string]any{"data": map[string]any{
			"uhd": map[string]any{"main": map[string]any{
				"hls":        "https://cdn.test/stream-1_uhd/index.m3u8",
				"sdk_params": `{"VCodec":"h265"}`,
			}},
		}},
	)

	quals := douyinPickQualities(room)
	q, ok := douyinQualityOf(quals, "uhd")
	if !ok {
		t.Fatalf("蓝光档丢了：%v", quals)
	}
	if q.Format != "flv" || !strings.HasSuffix(q.URL, "_uhd.flv") {
		t.Fatalf("同档的 FLV 地址被 stream_data 的 HLS 顶掉了：%s %s", q.Format, q.URL)
	}
	if !strings.Contains(q.Label, "H.265") {
		t.Fatalf("编码应以 stream_data 为准，实际标签 %q", q.Label)
	}
}

// HLS 只放在 hls_pull_url_map 里、地址里又判不出档位时，key 是唯一的线索：
// 只认地址的话，正在播的房间会被判成「取流失败」。
func TestDouyinPickQualitiesReadsHLSMapKeys(t *testing.T) {
	room := douyinStreamRoomForTest(t,
		nil,
		map[string]string{"FULL_HD1": "https://cdn.test/live/abc.m3u8"},
		nil,
	)

	quals := douyinPickQualities(room)
	q, ok := douyinQualityOf(quals, "uhd")
	if !ok {
		t.Fatalf("hls_pull_url_map 里的档位没进去：%v", quals)
	}
	if q.Format != "hls" || q.URL != "https://cdn.test/live/abc.m3u8" {
		t.Fatalf("HLS 档位内容不对：%s %s", q.Format, q.URL)
	}
}

// key 也不认识时退回原始 key：至少让房间能播出去，而不是报「没有可用清晰度」。
func TestDouyinPickQualitiesFallsBackToHLSKeys(t *testing.T) {
	room := douyinStreamRoomForTest(t,
		nil,
		map[string]string{"ORIGIN": "https://cdn.test/live/abc.m3u8"},
		nil,
	)

	quals := douyinPickQualities(room)
	if len(quals) != 1 {
		t.Fatalf("应退回原始 key，实际 %v", quals)
	}
	if quals[0].Key != "ORIGIN" || quals[0].Format != "hls" || quals[0].Label != "原画" {
		t.Fatalf("退回结果不对：%+v", quals[0])
	}
}

// ParseFloat 认 "NaN" / "Inf" 这些字面量而且不报错，转成 int64 就是
// math.MinInt64——卡片上会冒出个负九百多京的人气。烂值在解析处就该变 0。
func TestDouyinParseCountRejectsNonFinite(t *testing.T) {
	for _, raw := range []string{"NaN", "nan", "Inf", "+Inf", "-Infinity"} {
		if got := douyinParseCount(raw); got != 0 {
			t.Fatalf("%q 应换算成 0，实际 %d", raw, got)
		}
	}
	if got := douyinParseCount("1.2万"); got != 12000 {
		t.Fatalf("正常文案换算错了：%d", got)
	}
}

// 一条字段记录最少占 2 字节，表里每个元素却占 48 字节：密度顶到上限的帧能把
// 8 MiB 的载荷摊成两百多兆的切片。上界按载荷长度算，同时留足小载荷的余量。
func TestDouyinPBReadFieldsCapsFieldCount(t *testing.T) {
	// 一万条空 bytes 字段：标签 0x0a（字段 1，wire 2）+ 长度 0，共 2 字节。
	dense := bytes.Repeat([]byte{0x0a, 0x00}, 10000)
	if _, err := douyinPBReadFields(dense); err == nil {
		t.Fatalf("%d 条字段（%d 字节）没有被拦下", 10000, len(dense))
	}

	// 同样的密度、短载荷：合法的小消息不该被这条误杀。
	short := bytes.Repeat([]byte{0x0a, 0x00}, 8)
	fields, err := douyinPBReadFields(short)
	if err != nil || len(fields) != 8 {
		t.Fatalf("短载荷被误杀：%d 条，err=%v", len(fields), err)
	}
}
