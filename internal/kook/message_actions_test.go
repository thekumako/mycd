package kook

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestMessageActions(t *testing.T) {
	var m Message
	if err := json.Unmarshal([]byte(`{"id":33,"rong_id":"room-msg","quote":{"rong_id":"earlier"},"reactions":[{"emoji":{"id":"a/b/c"},"me":true,"count":2}]}`), &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != "room-msg" || m.Quote.RongID != "earlier" || len(m.Reactions) != 1 || !m.Reactions[0].Me {
		t.Fatal("频道消息引用或回应解析错误")
	}
	var dm Message
	if err := json.Unmarshal([]byte(`{"msg_id":"direct-msg","msg_timestamp":42,"quote":{"msg_id":"older"}}`), &dm); err != nil {
		t.Fatal(err)
	}
	if dm.ID != "direct-msg" || dm.Quote.MsgID != "older" || dm.Time != 42 {
		t.Fatal("私信引用解析错误")
	}
	old := transport
	defer func() { transport = old }()
	for _, tc := range []struct {
		ch                               Channel
		id                               ID
		action, emoji, method, path, key string
	}{
		{Channel{}, m.ID, "delete-reaction", string(m.Reactions[0].Emoji.ID), "DELETE", "/api/v2/messages/reaction", "id"},
		{Channel{Direct: "peer"}, dm.ID, "add-reaction", "a/b/c", "POST", "/api/v2/user-chats/reaction", "id"},
		{Channel{}, m.ID, "delete-reaction", "👍", "POST", "/api/v3/message/delete-reaction", "msg_id"},
	} {
		called := false
		transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
			called = true
			var b map[string]string
			if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
				t.Fatal(err)
			}
			if r.Method != tc.method || r.URL.Path != tc.path || b[tc.key] != string(tc.id) || b["emoji"] != tc.emoji {
				t.Fatalf("回应请求错误 %s %s %v", r.Method, r.URL.Path, b)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{}}`))}, nil
		})}
		if err := new(Client).Modify(context.Background(), tc.ch, tc.id, tc.action, tc.emoji); err != nil {
			t.Fatal(err)
		}
		if !called {
			t.Fatal("未发送回应请求")
		}
	}
}
