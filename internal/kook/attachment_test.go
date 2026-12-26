package kook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachmentRequests(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	calls := 0
	data := append([]byte("GIF89a"), make([]byte, 90000)...)
	name := filepath.Join(t.TempDir(), "测试.gif")
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	file, err := PickFile(name)
	if err != nil {
		t.Fatal(err)
	}
	transport = &http.Client{Transport: voiceFixture(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "POST" {
			t.Fatal(req.Method)
		}
		if calls == 1 {
			if req.URL.Path != "/api/v3/asset/create" {
				t.Fatal(req.URL.Path)
			}
			mr, err := req.MultipartReader()
			if err != nil {
				t.Fatal(err)
			}
			part, err := mr.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(part)
			if err != nil || part.FormName() != "file" || part.FileName() != "测试.gif" || !bytes.Equal(data, got) {
				t.Fatal("附件内容或字段不匹配", err)
			}
			if _, err = mr.NextPart(); err != io.EOF {
				t.Fatal("表单未结束", err)
			}
		} else {
			var b struct {
				Type                  int
				Target                ID `json:"target_id"`
				Content, Quote, Nonce string
			}
			if err := json.NewDecoder(req.Body).Decode(&b); err != nil {
				t.Fatal(err)
			}
			if b.Content != "https://img.kookapp.cn/test.gif" || b.Nonce == "" {
				t.Fatal("消息缺少附件或发送标识")
			}
			if calls == 2 && (req.URL.Path != "/api/v3/direct-message/create" || b.Type != 2 || b.Target != "user" || b.Quote != "original") {
				t.Fatal("私信目标或引用不匹配")
			}
			if calls == 3 && (req.URL.Path != "/api/v3/message/create" || b.Type != 4 || b.Target != "room" || b.Quote != "") {
				t.Fatal("频道文件投递错误")
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"url":"https://img.kookapp.cn/test.gif"}}`))}, nil
	})}
	c := new(Client)
	ctx := context.Background()
	last := 0
	asset, err := c.Upload(ctx, file, func(p int) {
		if p < last {
			t.Fatal("进度回退")
		}
		last = p
	})
	if err != nil || asset.Kind != 2 || last != 100 {
		t.Fatal(asset.Kind, last, err)
	}
	if err = c.SendAsset(ctx, Channel{ID: "code", Direct: "user"}, asset, "original", "first"); err != nil {
		t.Fatal(err)
	}
	asset.Kind = 4
	if err = c.SendAsset(ctx, Channel{ID: "room"}, asset, "", "second"); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Fatal("缺少请求")
	}
	transport = &http.Client{Transport: voiceFixture(func(req *http.Request) (*http.Response, error) { return nil, req.Context().Err() })}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = c.Upload(cancelled, file, func(int) {}); !errors.Is(err, context.Canceled) {
		t.Fatal("未取消", err)
	}
}
func TestAttachmentLimits(t *testing.T) {
	p := filepath.Join(t.TempDir(), "data")
	for _, size := range []int{0, UploadLimit, UploadLimit + 1} {
		if err := os.WriteFile(p, make([]byte, size), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := PickFile(p)
		if (err == nil) != (size == UploadLimit) {
			t.Fatalf("文件大小 %d 校验异常", size)
		}
	}
}
func TestAttachmentHistory(t *testing.T) {
	var ms []Message
	if err := json.Unmarshal([]byte(`[{"type":2,"attachments":{"url":"https://img.kookapp.cn/p.png"}},{"type":4,"attachments":[{"name":"a.zip","size":54,"url":"https://x.test/a"}]},{"type":4,"content":"[{\"type\":\"card\"}]"},{"type":3,"content":"https://x.test/v.mp4","attachments":[]}]`), &ms); err != nil {
		t.Fatal(err)
	}
	if ms[0].Content != "https://img.kookapp.cn/p.png" || ms[1].File.Name != "a.zip" || ms[1].File.Size != 54 || ms[2].Type != 10 || ms[3].File.URL != "https://x.test/v.mp4" {
		t.Fatal("历史附件解析失败")
	}
}
