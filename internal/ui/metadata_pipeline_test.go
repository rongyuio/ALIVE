package ui

import (
	"reflect"
	"slices"
	"testing"

	"alive/internal/live"
)

// displayFields 是房间展示元数据的字段表：平台回了什么，每一条读路径就要能
// 原样拿回什么。新增字段不进这张表，TestDisplayFieldsAreClassified 会点名；
// 进了表却没接上某条写入口，对应的行为测试会点名漏的那条路。
var displayFields = []string{
	"Name", "Title", "Category", "Viewers", "Live", "CoverURL", "AvatarURL", "BackdropURL",
}

// displayFixture 给每个展示字段一个互不相同的非零值。
func displayFixture() Streamer {
	return Streamer{
		Platform: "bilibili", RoomID: "42",
		Name: "主播", Title: "标题", Category: "分区", Viewers: 4321, Live: true,
		Hue: 0.25, CoverURL: "cover.jpg", AvatarURL: "avatar.jpg", BackdropURL: "backdrop.jpg",
	}
}

// 反例：Streamer 加了字段却没人归类——它不会被任何一条写入口搬走。
func TestDisplayFieldsAreClassified(t *testing.T) {
	typ := reflect.TypeFor[Streamer]()
	for i := range typ.NumField() {
		name := typ.Field(i).Name
		if slices.Contains(displayFields, name) || name == "Platform" || name == "RoomID" || name == "Hue" {
			continue
		}
		t.Errorf("Streamer.%s 没归类：展示字段就进 displayFields 并接上所有写入口，不是就说明为什么", name)
	}
}

func TestDisplayFieldsSurviveWatchRecord(t *testing.T) {
	s := displayFixture()
	if got := (&App{}).watchRecordOf(s).streamer(); got != s {
		t.Fatalf("观测墙落盘丢了字段：\nwant %+v\n got %+v", s, got)
	}
}

func TestDisplayFieldsSurviveFoldRoom(t *testing.T) {
	s := displayFixture()
	got := foldRoom(Streamer{}, s, roomOverwrite)
	for _, name := range displayFields {
		if have, want := displayValue(got, name), displayValue(s, name); have != want {
			t.Errorf("foldRoom 丢了 %s：want %v, got %v", name, want, have)
		}
	}
}

func TestDisplayFieldsSurviveFollowPatch(t *testing.T) {
	s := displayFixture()
	var f FollowRecord
	patchFollowFrom(&f, s)
	for _, name := range displayFields {
		if name == "Live" {
			continue // Live 是「这一轮查到的状态」，调用方各自决定，不归 patch
		}
		if have, want := displayValue(f, name), displayValue(s, name); have != want {
			t.Errorf("FollowRecord 丢了 %s：want %v, got %v", name, want, have)
		}
	}
}

func TestDisplayFieldsSurviveRoomInfo(t *testing.T) {
	got := streamerFromRoomInfo(live.Room{
		Platform: live.Platform("bilibili"), RoomID: "42",
		Nickname: "主播", Title: "标题", Area: "分区", Viewers: 4321, Live: true,
		Cover: "cover.jpg", Avatar: "avatar.jpg", Background: "backdrop.jpg",
	})
	want := map[string]any{
		"Name": "主播", "Title": "标题", "Category": "分区", "Viewers": 4321, "Live": true,
		"CoverURL": "cover.jpg", "AvatarURL": "avatar.jpg", "BackdropURL": "backdrop.jpg",
	}
	for name, w := range want {
		if have := displayValue(got, name); have != w {
			t.Errorf("RoomInfo 丢了 %s：want %v, got %v", name, w, have)
		}
	}
}

func TestDisplayFieldsSurviveStream(t *testing.T) {
	got := streamerFromStream("", live.Stream{
		RoomID: "42", Platform: live.Platform("bilibili"),
		Nickname: "主播", Title: "标题", Avatar: "avatar.jpg", Live: true, Background: "backdrop.jpg",
	})
	want := map[string]any{
		"Name": "主播", "Title": "标题", "Live": true,
		"AvatarURL": "avatar.jpg", "BackdropURL": "backdrop.jpg",
	}
	for name, w := range want {
		if have := displayValue(got, name); have != w {
			t.Errorf("Stream 丢了 %s：want %v, got %v", name, w, have)
		}
	}
}

func displayValue(v any, name string) any {
	return reflect.ValueOf(v).FieldByName(name).Interface()
}
