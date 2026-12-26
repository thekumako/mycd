package kook

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestEmojiGroups(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
		var data string
		switch r.URL.Path {
		case "/api/v3/vip-expression/get-all-emojis":
			data = `[{"target_id":"6","name":"甲","emojis":[{"id":"6/a","name":"猫"},{"id":"7/a","name":"越界"},{"id":"6/a","name":"重复"},{"id":"6/..","name":"非法"}]},{"target_id":7,"name":"乙","emojis":[{"id":"7/e","name":"犬"}]}]`
		case "/api/v3/user-emoji/all":
			data = `{"items":[{"from":1,"all_emojis":[{"code":"1/u/a","name":"[动](图)"},{"code":"1/b/c","status":1}]},{"from":3,"all_emojis":[{"code":"2/b/c"}]}]}`
		case "/api/v3/vip-expression/join-list":
			data = `[{"target_id":7}]`
		default:
			return nil, fmt.Errorf("意外路径 %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":` + data + "}"))}, nil
	})}
	groups, err := new(Client).Emojis(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 3 || groups[1].Guild != "7" || groups[1].Unlisted || !groups[2].Unlisted {
		t.Fatalf("错误的分组 %v", groups)
	}
	for _, g := range groups {
		if len(g.Items) != 1 {
			t.Fatalf("错误的表情筛选 %v", g)
		}
	}
	if got := groups[0].Items[0].Markup(); got != "(emj)动图(emj)[1/u/a]" {
		t.Fatal(got)
	}
	if got := groups[2].Items[0].Markup(); got != "(emj)猫(emj)[6/a]" {
		t.Fatal(got)
	}
}
