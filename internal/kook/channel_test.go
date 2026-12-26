package kook

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestChannelManagement(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	steps := [][4]string{
		{"GET", "/api/v2/guild/view", "", `{"my_roles":[9],"roles":[{"role_id":9,"permissions":"32"}],"channels":[{"id":"7","type":0,"channels":[{"id":"8","type":2,"permission_users":[{"user_id":"2","deny":32}]}]}]}`},
		{"POST", "/api/v2/channels", `{"guild_id":"1","is_category":0,"limit_amount":6,"name":"训练","parent_id":"7","type":2}`, `{"id":"10","type":2,"name":"训练","limit_amount":6}`},
		{"PATCH", "/api/v2/channels/10", `{"name":"休息"}`, `{"id":"10","type":2,"name":"休息","limit_amount":6}`},
		{"DELETE", "/api/v2/channels/10", "", ""},
	}
	transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
		if len(steps) == 0 {
			t.Fatal("多余请求")
		}
		step := steps[0]
		steps = steps[1:]
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if r.Method != step[0] || r.URL.Path != step[1] || strings.TrimSpace(string(body)) != step[2] {
			t.Fatalf("错误的频道请求 %s %s %s", r.Method, r.URL.Path, body)
		}
		status := 200
		if r.Method == "DELETE" {
			status = 204
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(step[3]))}, nil
	})}
	c, ctx := new(Client), t.Context()
	view, err := c.GuildView(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	if !view.CanManage("2", Channel{}) || view.CanManage("2", view.Channels[1]) || !view.CanManage("3", view.Channels[1]) {
		t.Fatal("频道管理权限覆盖错误")
	}
	ch := Channel{Name: " 训练 ", Type: 2, Limit: 6, Parent: "7"}
	old, err := c.SaveChannel(ctx, "1", Channel{}, ch)
	if err != nil {
		t.Fatal(err)
	}
	next := old
	next.Name = "休息"
	if _, err := c.SaveChannel(ctx, "1", old, next); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteChannel(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	if len(steps) != 0 {
		t.Fatal("缺少请求")
	}
}
