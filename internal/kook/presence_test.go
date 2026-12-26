package kook

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type voiceFixture func(*http.Request) (*http.Response, error)

func (f voiceFixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestShareProvider(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	room := Room{Guild: "1", Channel: "2", Me: "3"}
	c := new(Client)
	vendor := "agora"
	owned := false
	transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
		var data string
		switch r.URL.Path {
		case "/api/v3/product/golive-info":
			data = `{"items":[{"id":10015,"expire":1},{"id":42,"expire":4102444800}]}`
			if owned {
				data = `{"items":[{"id":10016,"expire":4102444800}]}`
			}
		case "/api/v3/gateway/check-join":
			q := r.URL.Query()
			if q.Get("live_user_id") != "3" || q.Get("support_agora") != "true" || q.Get("support_volc") != "true" {
				t.Fatal("未按账号查询双线路")
			}
			data = `{"live_vendor":"` + vendor + `"}`
		case "/api/v3/gateway/go-live":
			var req struct {
				Role  string
				Agora bool `json:"support_agora"`
				Volc  bool `json:"support_volc"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if req.Role != "live" || req.Agora != (vendor == "agora") || req.Volc != (vendor == "volc") {
				t.Fatal("发布线路与账号分配不一致", req)
			}
			data = `{"vendor":"` + vendor + `"}`
		default:
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":` + data + "}"))}, nil
	})}
	if ok, err := c.CanShare(t.Context()); ok || err != nil {
		t.Fatal("过期权益", err)
	}
	owned = true
	if ok, err := c.CanShare(t.Context()); !ok || err != nil {
		t.Fatal("有效权益", err)
	}
	for _, vendor = range []string{"agora", "volc"} {
		route, err := c.Vendor(t.Context(), room)
		if err != nil {
			t.Fatal(err)
		}
		s, err := c.Stream(t.Context(), room, room.Me, 1080, 60, route)
		if err != nil || s.Vendor != vendor {
			t.Fatal("发布失败", vendor, err)
		}
	}
}

func TestVoiceChatHistory(t *testing.T) {
	old := transport
	defer func() { transport = old }()
	status := http.StatusForbidden
	transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Path != "/api/v2/messages/12" {
			t.Fatal("意外请求", r.Method, r.URL.Path)
		}
		return &http.Response{StatusCode: status, Body: http.NoBody}, nil
	})}
	c := new(Client)
	ch := Channel{ID: "12", Type: 2}
	if _, err := c.History(t.Context(), ch, ""); err == nil {
		t.Fatal("未加入时 403 不能显示为空历史")
	}
	status = http.StatusNoContent
	page, err := c.History(t.Context(), ch, "")
	if err != nil || page == nil || len(page) != 0 {
		t.Fatal("入房后空历史读取失败", err)
	}
}

func TestVoiceDirectory(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
		if r.URL.RequestURI() != "/api/v2/guild/view?id=1" {
			t.Fatalf("意外请求 %s", r.URL.Path)
		}
		body := `{"code":0,"data":{"channels":[{"id":"10","type":0,"channels":[{"id":11,"type":2,"users":[{"id":21,"nickname":"A"},{"id":21,"nickname":"A"}]},{"id":"12","type":2,"users":[]}]}]}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	view, err := new(Client).GuildView(t.Context(), "1")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Channels) != 3 || view.Channels[1].Parent != "10" {
		t.Fatal("嵌套频道加载异常")
	}
	o := Occupancy(view.Channels)
	if len(o["11"]) != 1 || o["11"][0].Nickname != "A" {
		t.Fatal("预载成员异常")
	}
	apply := func(raw string) {
		e, ok := voiceEvent([]byte(raw))
		if !ok || !o.Apply(e) {
			t.Fatal(raw)
		}
	}
	apply(`{"type":"joined_channel","body":{"channel":{"id":12},"id":"21","nickname":"A"}}`)
	apply(`{"type":"exited_channel","body":{"channel":{"id":11},"id":"21"}}`)
	apply(`{"type":"live_status_changed","body":{"channel":{"id":12},"user":{"id":21,"live_info":{"in_live":true}}}}`)
	if len(o["11"]) != 0 || len(o["12"]) != 1 || !o["12"][0].Live.On {
		t.Fatal("移动或直播状态异常")
	}
	apply(`{"type":"exited_channel","body":{"channel":{"id":12},"id":"21"}}`)
	if len(o["12"]) != 0 {
		t.Fatal("成员离开后仍在列表中")
	}
}
