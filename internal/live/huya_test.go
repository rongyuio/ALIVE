package live

import (
	"strconv"
	"testing"
)

// 逻辑页必须覆盖每一个全局下标，且只覆盖一次。
//
// 上游固定 120 条/页。曾经的换算是「offset%120 起切 size 条，超出本页就截断」：
// size=50 时 page=3 只回 20 条，page=4 又从下一页第 30 条开始，全局 120..149
// 这 30 间永远取不到；短页还会把 hasMore 翻成 false，列表直接停在半路。
func TestHuyaListPageCoversEveryRoom(t *testing.T) {
	const upstreamPages, size = 3, 50
	total := upstreamPages * huyaUpstreamPageSize

	fetch := func(pageNo int) (huyaListBatch, error) {
		batch := huyaListBatch{total: float64(total), totalPage: upstreamPages}
		if pageNo < 1 || pageNo > upstreamPages {
			return batch, nil
		}
		rooms := make([]Room, huyaUpstreamPageSize)
		for i := range rooms {
			rooms[i] = Room{Platform: Huya, RoomID: strconv.Itoa((pageNo-1)*huyaUpstreamPageSize + i)}
		}
		batch.rooms = rooms
		return batch, nil
	}

	var got []string
	for page := 1; page <= total/size+1; page++ {
		result, err := huyaListPage(page, size, fetch)
		if err != nil {
			t.Fatalf("第 %d 页: %v", page, err)
		}
		for _, room := range result.Rooms {
			got = append(got, room.RoomID)
		}
		if page*size < total && !result.HasMore {
			t.Fatalf("第 %d 页之后还有房间，HasMore 却是 false", page)
		}
		if page*size >= total && result.HasMore {
			t.Fatalf("第 %d 页已经取到末尾，HasMore 仍是 true", page)
		}
	}

	if len(got) != total {
		t.Fatalf("逐页取了 %d 间，应为 %d", len(got), total)
	}
	for i, id := range got {
		if id != strconv.Itoa(i) {
			t.Fatalf("第 %d 个下标是房间 %s，应为 %d：逐页拼接出现了空洞或重复", i, id, i)
		}
	}
}

// find 遇到结构体结束符必须停：用户字段缺一个时，不能越界去外层找同号字段。
//
// 旧实现跳过 StructEnd 继续找，tag3（性别）缺失时会把后面正文的 tag3 当成
// 性别读掉，正文于是永远是空串——一条弹幕就这么静默消失。
func TestHuyaChatKeepsTextWhenUserFieldMissing(t *testing.T) {
	cases := map[string]func(w *huyaTarsWriter){
		"缺 uid":  func(w *huyaTarsWriter) { w.writeInt64(1, 9527); w.writeString(2, "观众甲"); w.writeInt32(3, 1) },
		"缺 imid": func(w *huyaTarsWriter) { w.writeInt64(0, 9527); w.writeString(2, "观众甲"); w.writeInt32(3, 1) },
		"缺性别": func(w *huyaTarsWriter) {
			w.writeInt64(0, 9527)
			w.writeInt64(1, 0)
			w.writeString(2, "观众甲")
		},
	}
	for name, user := range cases {
		w := newHuyaTarsWriter()
		w.writeStructBegin(0)
		user(w)
		w.writeStructEnd()
		w.writeString(3, "晚上好")

		var got []Danmu
		s := &huyaDanmaku{roomID: "518518", onMessage: func(d Danmu) { got = append(got, d) }}
		s.handleChat(w.bytes())

		if len(got) != 1 {
			t.Fatalf("%s: 派生了 %d 条弹幕，应为 1", name, len(got))
		}
		if got[0].Nickname != "观众甲" || got[0].Content != "晚上好" {
			t.Fatalf("%s: 解析成 %q / %q，应为 观众甲 / 晚上好", name, got[0].Nickname, got[0].Content)
		}
	}
}

// costPay 是分、Price 是元：199 分要显示成 2 元，50 分不能变成 0 元被丢掉。
func TestHuyaHeadlinePriceFromCents(t *testing.T) {
	for _, tc := range []struct {
		cents int32
		want  int
	}{
		{199, 2},
		{100, 1},
		{50, 1},
		{1000, 10},
	} {
		items := huyaParseHeadlines(huyaHeadlineFrame(tc.cents))
		if len(items) != 1 {
			t.Fatalf("%d 分: 解出 %d 条留言，应为 1", tc.cents, len(items))
		}
		if items[0].Price != tc.want {
			t.Fatalf("%d 分显示成 %d 元，应为 %d 元", tc.cents, items[0].Price, tc.want)
		}
	}
}

// huyaHeadlineFrame 拼一个只带一条留言的 getHeadLineMessageBoard 响应体。
func huyaHeadlineFrame(costPay int32) []byte {
	w := newHuyaTarsWriter()
	w.writeStructBegin(0) // 服务端把 Rsp 又包了一层
	w.writeStructBegin(1) // 面板
	w.putHead(1, huyaTarsList)
	w.writeInt32(0, 1) // 一条留言
	w.writeStructBegin(0)
	w.writeStructBegin(0) // MessageUser
	w.writeString(1, "观众甲")
	w.writeStructEnd()
	w.writeString(1, "点歌")
	w.writeInt32(5, 60)            // 剩余秒数
	w.writeInt64(9, 1234567890123) // 留言 id
	w.writeInt32(12, costPay)      // 实付，单位分
	w.writeStructEnd()
	w.writeStructEnd()
	w.writeStructEnd()
	return w.bytes()
}
