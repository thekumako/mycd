package kook

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPrivateChannelCreation(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	for _, tc := range []struct {
		name    string
		status  int
		problem string
	}{
		{"仅指定角色", 0, ""}, {"授权失败", 204, "已撤销本次创建"}, {"回滚失败", 403, "频道 88 回滚失败"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deleted, granted, denied, added := false, false, false, false
			transport = &http.Client{Transport: voiceFixture(func(req *http.Request) (*http.Response, error) {
				status, body := 200, "{}"
				var input struct {
					Role        int `json:"role_id"`
					Allow, Deny int
				}
				if req.Method == "POST" || req.Method == "PATCH" {
					if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
						t.Fatal(err)
					}
				}
				switch req.Method + " " + req.URL.Path {
				case "POST /api/v2/channels":
					body = `{"id":"88","name":"训练","type":2}`
				case "GET /api/v2/channel-roles":
					if req.URL.Query().Get("channel_id") != "88" {
						t.Fatal("查询了错误频道")
					}
					if granted && denied {
						body = `{"permission_overwrites":[{"role_id":0,"deny":2048},{"role_id":7,"allow":2048}]}`
					}
				case "POST /api/v2/channel-roles":
					added = input.Role == 7
					if tc.status != 0 {
						status = 403
					}
				case "PATCH /api/v2/channel-roles/88":
					switch input.Role {
					case 0:
						denied = input.Deny == 2048 && input.Allow == 0
					case 7:
						granted = added && input.Allow == 2048 && input.Deny == 0
					default:
						t.Fatal("角色错误")
					}
				case "DELETE /api/v2/channels/88":
					deleted = true
					status = tc.status
				default:
					t.Fatalf("非预期请求 %s %s", req.Method, req.URL.Path)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			v := GuildView{Owner: "9", Roles: []Role{{ID: "7"}}}
			saved, err := new(Client).ConfigureChannel(t.Context(), "1", Channel{}, Channel{Name: "训练", Type: 2}, ChannelOptions{Private: true, Roles: []ID{"7"}}, v, "9")
			if tc.status == 0 {
				if err != nil || saved.ID != "88" || deleted || !denied || !granted {
					t.Fatalf("私密创建失败 %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.problem) || !deleted || !denied {
				t.Fatalf("错误回滚 %v", err)
			}
		})
	}
}

func TestChannelSettingsDelta(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	steps := []string{`{"name":"新名称"}`, `{"has_password":false,"password":"","voice_quality":"3"}`, `{"default_layout":2,"parent_id":"0","slow_mode":30000,"slow_mode_reply":5000,"sort_order":2}`}
	transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if r.Method != "PATCH" || r.URL.Path != "/api/v2/channels/8" || len(steps) == 0 || strings.TrimSpace(string(data)) != steps[0] {
			t.Fatal("更新了未改动的字段，或缺少修改")
		}
		steps = steps[1:]
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"8"}`))}, nil
	})}
	save := func(old, next Channel, opt ChannelOptions) {
		t.Helper()
		if _, err := new(Client).ConfigureChannel(t.Context(), "1", old, next, opt, GuildView{}, "9"); err != nil {
			t.Fatal(err)
		}
	}
	voice := Channel{ID: "8", Name: "原名称", Type: 2, Locked: true, Quality: "1", Limit: 12}
	renamed := voice
	renamed.Name = "新名称"
	save(voice, renamed, ChannelOptions{})
	next := renamed
	next.Quality = "3"
	clearPassword := ""
	save(renamed, next, ChannelOptions{Password: &clearPassword})
	post := Channel{ID: "8", Name: "帖子", Type: 4, Layout: 1, SortOrder: 1, Parent: "2"}
	next = post
	next.Layout, next.SortOrder, next.Parent, next.Slow, next.ReplySlow = 2, 2, "0", 30000, 5000
	save(post, next, ChannelOptions{})
	if len(steps) != 0 {
		t.Fatal("缺少更新")
	}
}
