package app

import (
	"cdapp-go/internal/kook"
	"testing"
)

// 对照 cdapp 的 channelSort.test.ts，KOOK 按同级频道计算从 1 开始的位置。
func TestChannelMoveLevels(t *testing.T) {
	list := []kook.Channel{
		{ID: "lt", Type: 1}, {ID: "lv", Type: 2, Parent: "0"},
		{ID: "a", Category: true},
		{ID: "t1", Type: 1, Parent: "a"}, {ID: "post", Type: 4, Parent: "a"}, {ID: "t2", Type: 1, Parent: "a"},
		{ID: "v1", Type: 2, Parent: "a"}, {ID: "v2", Type: 2, Parent: "a"},
		{ID: "b", Category: true}, {ID: "bt", Type: 1, Parent: "b"}, {ID: "bv", Type: 2, Parent: "b"},
		{ID: "c", Category: true},
	}
	byID := make(map[kook.ID]kook.Channel)
	for _, ch := range list {
		byID[ch.ID] = ch
	}
	for _, tc := range []struct {
		from, to kook.ID
		after    bool
		want     channelMove
	}{
		{"c", "a", false, channelMove{"c", "0", 3, false}},
		{"a", "c", true, channelMove{"a", "0", 5, false}},
		{"post", "t1", false, channelMove{"post", "a", 1, false}},
		{"v2", "v1", false, channelMove{"v2", "a", 4, false}},
		{"v1", "b", false, channelMove{"v1", "b", 3, true}},
		{"v1", "", false, channelMove{"v1", "0", 3, false}},
		{"t1", "c", false, channelMove{"t1", "c", 1, true}},
		{"a", "b", false, channelMove{}},
		{"t1", "v1", false, channelMove{}},
		{"v1", "v2", false, channelMove{}},
	} {
		got, ok := planChannelMove(list, byID[tc.from], byID[tc.to], tc.after)
		if got != tc.want || ok != (tc.want.id != "") {
			t.Errorf("%s -> %s: got %+v %t, want %+v", tc.from, tc.to, got, ok, tc.want)
		}
	}
}
