package kook

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRoleEvents(t *testing.T) {
	e, ok := directoryEvent("g", []byte(`{"type":"user_role_change","body":{"guild_id":"g2","user_id":29}}`))
	if !ok || !e.Access || !e.Refresh || e.Guild != "g2" || e.RoleUser != "29" {
		t.Fatal("成员身份组变更未正确定位")
	}
	for _, kind := range []string{"added_role", "updated_role", "deleted_role", "updated_channel", "batch_updated_channel"} {
		e, ok = directoryEvent("g", []byte(`{"type":"`+kind+`","body":{}}`))
		if !ok || e.Guild != "g" || !e.Access || e.RoleUser != "" {
			t.Fatalf("%s 未刷新服务器权限", kind)
		}
	}
}

func TestMemberEvents(t *testing.T) {
	u := User{ID: "29", Username: "A", Nickname: "B", Online: true}
	for _, v := range []struct {
		raw, name, game string
		online          bool
	}{
		{`{"type":"updated_user_list","body":{"channel_id":"5","user_list_data":{"data":[{"id":29,"game":{"name":"Deadlock"}}]}}}`, "B", "Deadlock", true},
		{`{"type":"user_state_change","body":{"user_id":"29","nickname":""}}`, "A", "Deadlock", true},
		{`{"type":"user_state_change","body":{"user_id":29,"online":false}}`, "A", "", false},
	} {
		e, ok := directoryEvent("2", []byte(v.raw))
		if !ok || len(e.Changes) != 1 || e.Changes[0].ID != u.ID {
			t.Fatal("成员事件缺少用户")
		}
		if err := e.Changes[0].Apply(&u); err != nil {
			t.Fatal(err)
		}
		if u.Name() != v.name || u.Game.Name != v.game || bool(u.Online) != v.online {
			t.Fatal("成员状态异常", u)
		}
	}
}
func TestSessionSubscriptions(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	calls := 0
	transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("x-client-sessionid") != "fixture" {
			t.Fatal("缺少网关会话")
		}
		if calls == 1 {
			if r.URL.RequestURI() != "/api/v2/guild/view?id=2&active_id=2" {
				t.Fatal("激活服务器参数不完整")
			}
		} else {
			var body struct {
				ID    ID  `json:"channel_id"`
				Start int `json:"listen_start"`
				End   int `json:"listen_end"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if r.URL.Path != "/api/v3/guild/users-v4-subscribe" || body.ID != "5" {
				t.Fatal("成员订阅目标不匹配")
			}
			if calls == 2 && (body.Start != 0 || body.End != 49) || calls == 3 && (body.Start != -1 || body.End != -1) {
				t.Fatal("成员订阅范围错误", body)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{}}`))}, nil
	})}
	c := new(Client)
	if err := c.Activate(t.Context(), "2", "fixture"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{50, 0} {
		if err := c.SubscribeMembers(t.Context(), "5", n, "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 3 {
		t.Fatal("订阅或取消订阅缺失")
	}
}
