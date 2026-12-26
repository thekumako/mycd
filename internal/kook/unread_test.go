package kook

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestUnreadAndReadReceipts(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	calls := 0
	transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `{"code":0,"data":{}}`
		if calls == 1 {
			if r.URL.Path != "/api/v2/messages/unread" || r.Method != "GET" {
				t.Fatal("未读请求错误")
			}
			body = `{"code":0,"data":{"guild":{"channels":{"c":{"message_count":2,"last_read_message_time":8},"d":{"mention_count":1},"e":{"message_count":0}}},"empty":{"channels":[]}}}`
		} else {
			var batch []struct {
				Channel ID     `json:"channel_or_code"`
				ID      ID     `json:"msg_id"`
				Kind    string `json:"clear_type"`
				Time    int64
				Type    string
			}
			if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
				t.Fatal(err)
			}
			if r.Method != "POST" || r.URL.Path != "/api/v3/message/batch-clear" || len(batch) != 1 {
				t.Fatal("已读请求错误")
			}
			b := batch[0]
			if b.Type != "message" || b.Time != 42 || b.ID != "m" || calls == 2 && (b.Kind != "channel" || b.Channel != "c") || calls == 3 && (b.Kind != "user_chat" || b.Channel != "code") {
				t.Fatalf("已读定位错误 %+v", b)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	c := new(Client)
	u, err := c.Unread(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(u) != 2 || u["c"].Count != 2 || u["c"].ReadAt != 8 || u["d"].Guild != "guild" || u["d"].Mentions != 1 {
		t.Fatal(u)
	}
	for _, ch := range []Channel{{ID: "c"}, {ID: "code", Direct: "user"}} {
		if err := c.MarkRead(context.Background(), ch, Message{ID: "m", Time: 42}); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 3 {
		t.Fatal("已读请求缺失")
	}
}
