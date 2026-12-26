package kook

import "testing"

func TestDesktopNotification(t *testing.T) {
	n, ok, err := parseNotification([]byte(`{"type":"desktop_notification","body":{"extra":{"msg_id":"x","author_id":234,"channel_id":"ch","mention":1,"gift_triggered":false}}}`))
	if err != nil || !ok || n.ID != "x" || n.Author != "234" || n.Channel != "ch" || !bool(n.Mention) || bool(n.Gift) {
		t.Fatalf("解析错误 %v %v", n, err)
	}
}
