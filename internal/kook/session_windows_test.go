package kook

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestProtectedSession(t *testing.T) {
	c := &Client{token: rand.Text()}
	data, err := c.ProtectedSession()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(c.token)) {
		t.Fatal("会话未加密")
	}
	got, err := OpenSession(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.token != c.token {
		t.Fatal("恢复的会话不匹配")
	}
	if _, err = OpenSession(nil); err == nil {
		t.Fatal("不应接受空登录信息")
	}
}
